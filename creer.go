package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Créateur de missions : un fichier .miz de DCS à partir des paramètres choisis
// dans la page /mission. Rien n'est lu dans le dossier de DCS.

//go:embed assets/OgmaTraffic.lua
var trafficLua string

//go:embed assets/creer.html
var createHTML []byte

// Numéros de DCS (terrains, parkings, avions, nuages), relevés avec pydcs.
//
//go:embed assets/missions.json.gz
var mizData []byte

type mizSpot struct {
	Idx     int    // unit.parking
	Name    string // unit.parking_id
	X, Y    float64
	W, L, H float64
	Kind    int // 1 avions, 2 hélicoptères, 4 abri
}

func (s *mizSpot) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &[]any{&s.Idx, &s.Name, &s.X, &s.Y, &s.W, &s.L, &s.H, &s.Kind})
}

type mizField struct {
	ID   int       `json:"id"`
	X, Y float64   // x vers le nord, y vers l'est, en mètres
	P    []mizSpot `json:"p"`
}

type mizMap struct {
	Theatre string               `json:"theatre"`
	Proj    [4]float64           `json:"proj"`
	Air     map[string]*mizField `json:"air"`
	IDs     []int                `json:"ids"`
}

type mizPlane struct {
	ID           string `json:"id"`
	Helo         bool   `json:"h"`
	Fly          bool   `json:"fly"`
	Fuel         float64
	Flare, Chaff int
	W, L, Z, V   float64
	Mhz          float64
	Radio        map[string][]float64
	Prop         map[string]any
	Eplrs        bool
}

type mizTables struct {
	Maps   map[string]*mizMap
	Planes []*mizPlane
	Clouds [][5]any
}

var mizAll = sync.OnceValue(func() *mizTables {
	z, err := gzip.NewReader(bytes.NewReader(mizData))
	if err != nil {
		panic(err)
	}
	t := &mizTables{}
	if err := json.NewDecoder(z).Decode(t); err != nil {
		panic(err)
	}
	return t
})

func (p *mizPlane) uhf() bool {
	for _, r := range p.Radio {
		if slices.ContainsFunc(r, func(f float64) bool { return band(f) == 3 }) {
			return true
		}
	}
	return false
}

// reDeck : avions et hélicoptères qui partent d'un pont.
var reDeck = regexp.MustCompile(`^(?:FA-18|F-14|Su-33|AV8|UH-|Mi-|SA342|AH-|OH-?58|Ka-|CH-|SH-|T-45|A-4E)`)

func (t *mizTables) plane(id string) *mizPlane {
	for _, p := range t.Planes {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// project passe de la latitude et la longitude aux coordonnées de DCS, une
// projection de Mercator transverse propre à chaque carte.
func (m *mizMap) project(lat, lon float64) (x, y float64) {
	const a, e2 = 6378137.0, 0.0066943799901413165
	const ep = e2 / (1 - e2)
	k0, f := m.Proj[3], lat*rad
	s, c, t := math.Sin(f), math.Cos(f), math.Tan(f)
	n := a / math.Sqrt(1-e2*s*s)
	T, C, A := t*t, ep*c*c, (lon-m.Proj[0])*rad*c
	M := a * ((1-e2/4-3*e2*e2/64-5*e2*e2*e2/256)*f - (3*e2/8+3*e2*e2/32+45*e2*e2*e2/1024)*math.Sin(2*f) +
		(15*e2*e2/256+45*e2*e2*e2/1024)*math.Sin(4*f) - 35*e2*e2*e2/3072*math.Sin(6*f))
	y = m.Proj[1] + k0*n*(A+(1-T+C)*A*A*A/6+(5-18*T+T*T+72*C-58*ep)*math.Pow(A, 5)/120)
	x = m.Proj[2] + k0*(M+n*t*(A*A/2+(5-T+9*C+4*C*C)*math.Pow(A, 4)/24+(61-58*T+T*T+600*C-330*ep)*math.Pow(A, 6)/720))
	return
}

// ---- Paramètres ------------------------------------------------------------

type mizWind struct{ Dir, Kt float64 } // d'où vient le vent, cap vrai

type mizAsk struct {
	Name, Map, From, To, Plane, Side string
	Seats                            int
	Mates                            []string // avion des joueurs 2 à 8, vide : le même
	Host                             bool     // mission à héberger : toutes les places sont multijoueur
	Start                            string   // froid, chaud, piste, vol, bateau
	Az, Dist, Alt                    float64
	Fuel                             float64
	Call, CallN                      int

	Date, Time string
	Cloud      string
	Base       float64 // pieds
	Temp       float64
	QNH        float64 // hPa
	Wind       [3]mizWind
	Turb       float64
	Vis        float64 // km
	Fog        bool
	FogVis     float64 // m
	FogTop     float64 // pieds

	Arr, Dep, Loc int
	Every         float64 // minutes
	Flow          bool    // trafic continu : départs et arrivées sans fin
	Most          int     // avions du trafic continu en même temps, au plus
	Kind          string  // mixte, transport, chasse, helico, ancien

	Foes             int
	Foe, Skill       string
	FoeAz, FoeDist   float64
	FoeAlt           float64
	FoeArmed, FoeCum bool // FoeCum : ils viennent vers le terrain

	Awacs     bool
	AwacsCall int
	Tanker    string // "", KC-135…
	TankAlt   float64
	TankKt    float64
	TankCh    int

	Boat             string
	BoatCh, BoatIcls int

	Range     bool
	RangeDist float64
	NoFly     bool
	NfAz      float64
	NfDist    float64
	NfRad     float64
	NfTop     float64
	Dyn       bool

	tag    string     // campagne : ajouté aux noms, pour reconnaître la mission en vol
	strike *mizStrike // colonne ennemie à la place du champ de tir
}

// mizStrike : où chercher la colonne, puis où elle a été posée.
type mizStrike struct {
	Az       float64
	Lat, Lon float64
	Done     bool
}

var mizStarts = []string{"froid", "chaud", "piste", "vol", "bateau"}

// Avions IA du trafic : aucun ne demande un module payant.
var mizKinds = map[string][]string{
	"mixte":     {"C-130", "F-16C_50", "Yak-40", "Tornado GR4", "An-26B", "F-15C", "C-17A", "Su-27"},
	"transport": {"C-130", "Yak-40", "An-26B", "C-17A", "IL-76MD"},
	"chasse":    {"F-16C_50", "F-15C", "Tornado GR4", "Mirage 2000-5", "Su-27", "MiG-29S"},
	"helico":    {"UH-1H", "Mi-8MT", "Mi-24P"},
	"ancien":    {"P-51D", "TF-51D", "SpitfireLFMkIX", "FW-190D9"},
}

const (
	r73, r27 = "{FBC29BFE-3D24-4C64-B81D-941239D12249}", "{9B25D316-0434-4954-868F-D51DB1A38DF0}"
	r60l     = "{B0DBC591-0F52-4F7D-AD7B-51E67725FB81}"
	r60r     = "{275A2855-4A79-4B2D-B082-91EA2ADF4691}"
	r24, r33 = "{CCF898C9-5BC7-49A4-9D1E-C3ED3D5166A1}", "{F1243568-8EF0-49D4-9CB5-4DA90D92BC1D}"
	r40r     = "{4EDBA993-2E34-444C-95FB-549300BF7CAF}"
	r40t     = "{5F26DBC2-FB43-4153-92DE-6BBCE26CB0FF}"
	aim9m    = "{6CEB49FC-DED8-4DED-B053-E1F033FF72D3}"
	aim9mx2  = "{9DDF5297-94B9-42FC-A45E-6E316121CD85}"
	aim7m    = "{8D399DDA-FF81-4F14-904D-099B34FE7918}"
	aim120c  = "{40EF17B7-F508-45de-8566-6FFECC0C1AB8}"
	mica     = "{6D778860-7BB8-4ACB-9E95-BA772C6BBC2C}"
	magic2   = "{FC23864E-3B80-48E3-9C03-4DA8B1D7497B}"
)

// Adversaires et leurs missiles, par point d'emport.
var mizFoes = map[string]map[int]string{
	"MiG-21Bis":     {1: "{R-13M1}", 2: "{R-3R}", 4: "{R-3R}", 5: "{R-13M1}"},
	"MiG-23MLD":     {2: r24, 3: r60l, 5: r60r, 6: r24},
	"MiG-25PD":      {1: r40t, 2: r40r, 3: r40r, 4: r40t},
	"MiG-29S":       {1: r73, 2: r73, 3: r27, 5: r27, 6: r73, 7: r73},
	"MiG-31":        {1: r60l, 2: r33, 3: r33, 4: r33, 5: r33, 6: r60r},
	"Su-27":         {1: r73, 2: r73, 4: r27, 7: r27, 9: r73, 10: r73},
	"F-4E":          {2: aim9mx2, 3: aim7m, 4: aim7m, 6: aim7m, 7: aim7m, 8: aim9mx2},
	"F-5E-3":        {1: "{AIM-9P5}", 7: "{AIM-9P5}"},
	"F-15C":         {1: aim9m, 3: aim9m, 4: aim120c, 5: aim120c, 7: aim120c, 8: aim120c, 9: aim9m, 11: aim9m},
	"F-16C_50":      {1: aim9m, 2: aim9m, 8: aim9m, 9: aim9m},
	"Mirage 2000-5": {1: magic2, 3: mica, 4: mica, 6: mica, 7: mica, 9: magic2},
	"Bf-109K-4":     {},
	"P-51D":         {},
}

type mizShip struct{ ID, Name, Kind string } // Kind : cat, vstol, ski

var mizBoats = []mizShip{
	{"Stennis", "CVN-74 John C. Stennis", ""}, {"CVN_71", "CVN-71 Theodore Roosevelt", "Supercarrier"}, {"CVN_72", "CVN-72 Abraham Lincoln", "Supercarrier"},
	{"CVN_73", "CVN-73 George Washington", "Supercarrier"}, {"CVN_75", "CVN-75 Harry S. Truman", "Supercarrier"}, {"LHA_Tarawa", "LHA-1 Tarawa", ""}, {"KUZNECOW", "Admiral Kuznetsov", ""},
}

var (
	mizCalls  = []string{"Enfield", "Springfield", "Uzi", "Colt", "Dodge", "Ford", "Chevy", "Pontiac"}
	mizAwacs  = []string{"Overlord", "Magic", "Wizard", "Focus", "Darkstar"}
	mizTanks  = []string{"KC-135", "KC135MPRS", "KC130", "S-3B Tanker", "IL-78M"}
	mizTCall  = []string{"Texaco", "Arco", "Shell"}
	mizSkills = []string{"Average", "Good", "High", "Excellent"}
)

// ---- Écriture en Lua -------------------------------------------------------

type tb = map[string]any
type tl = []any // liste Lua, numérotée à partir de 1

func luaDump(w *strings.Builder, v any, ind string) {
	switch x := v.(type) {
	case string:
		w.WriteString(`"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "\\\n").Replace(x) + `"`)
	case bool:
		w.WriteString(strconv.FormatBool(x))
	case int:
		w.WriteString(strconv.Itoa(x))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			x = 0
		}
		w.WriteString(strconv.FormatFloat(x, 'f', -1, 64))
	case tb:
		k := make([]string, 0, len(x))
		for n := range x {
			k = append(k, n)
		}
		sort.Strings(k)
		w.WriteString("\n" + ind + "{\n")
		for _, n := range k {
			w.WriteString(ind + "\t[\"" + n + "\"] = ")
			luaDump(w, x[n], ind+"\t")
			w.WriteString(",\n")
		}
		w.WriteString(ind + "}")
	case map[int]any:
		k := make([]int, 0, len(x))
		for n := range x {
			k = append(k, n)
		}
		sort.Ints(k)
		w.WriteString("\n" + ind + "{\n")
		for _, n := range k {
			w.WriteString(ind + "\t[" + strconv.Itoa(n) + "] = ")
			luaDump(w, x[n], ind+"\t")
			w.WriteString(",\n")
		}
		w.WriteString(ind + "}")
	case mixed:
		m := tb{}
		for a, b := range x.s {
			m[a] = b
		}
		var in strings.Builder
		luaDump(&in, x.n, ind)
		var out strings.Builder
		luaDump(&out, m, ind)
		a, b := strings.TrimSuffix(in.String(), ind+"}"), strings.TrimPrefix(out.String(), "\n"+ind+"{\n")
		w.WriteString(a + b)
	case tl:
		m := map[int]any{}
		for i, e := range x {
			m[i+1] = e
		}
		luaDump(w, m, ind)
	default:
		panic(fmt.Sprintf("lua : %T", v))
	}
}

func luaFile(name string, v any) string {
	var w strings.Builder
	w.WriteString(name + " = ")
	luaDump(&w, v, "")
	w.WriteString("\n")
	return w.String()
}

// ---- Fabrication -----------------------------------------------------------

type mizMaker struct {
	q            mizAsk
	t            *mizTables
	m            *mizMap
	f, to        *Airfield
	g, gto       *mizField
	pl           *mizPlane
	seats        []*mizPlane // avion de chaque joueur
	script       string      // trafic continu
	pads         int         // places prises sur le pont
	who          []string    // indicatif et avion de chaque place, pour le briefing
	rel          *reliefMap
	unit, group  int
	air, copter  map[string]tl // par camp
	ships, cars  map[string]tl
	zones        tl
	used         map[int]map[int]bool
	notes        []string
	brief        [][2]string
	tr           func(string) string
	boat         int // unitId
	bx, by, bhdg float64
	blat, blon   float64
	wps          []mizWp // points à survoler, avant l'arrivée
	tankMhz      float64
}

type mizWp struct {
	name     string
	lat, lon float64
	alt      float64 // mètres, 0 : altitude de croisière
}

func inRange[T int | float64](v, a, b, def T) T {
	if v == 0 {
		return def
	}
	return max(a, min(b, v))
}

// offset donne le point à dist milles dans la direction vraie az.
func offset(lat, lon, az, dist float64) (float64, float64) {
	d := dist / 60
	la := lat + d*math.Cos(az*rad)
	return la, lon + d*math.Sin(az*rad)/math.Cos((lat+la)/2*rad)
}

// top est le relief le plus haut sur une ligne, en mètres. in : dans la carte.
func (k *mizMaker) top(lat, lon, az, dist float64) (h float64, in bool) {
	if k.rel == nil {
		return 0, true
	}
	for d := 0.0; d <= dist; d += 2.5 {
		a, o := offset(lat, lon, az, d)
		v, ok := k.rel.at(a, o)
		if !ok {
			return h, false
		}
		h = max(h, v*ft)
	}
	return h, true
}

// open cherche la direction la plus dégagée autour d'un point, loin de avoid.
func (k *mizMaker) open(lat, lon, dist float64, avoid ...float64) float64 {
	best, score := 0.0, math.Inf(1)
	for az := 0.0; az < 360; az += 15 {
		h, in := k.top(lat, lon, az, dist)
		if !in {
			h += 1e5
		}
		for _, x := range avoid {
			h += 2000 * math.Max(0, 1-math.Abs(angDiff(az, x))/70)
		}
		if h < score {
			best, score = az, h
		}
	}
	return best
}

func (k *mizMaker) ids() (g, u int) { k.group++; k.unit++; return k.group, k.unit }

func (k *mizMaker) note(s string, a ...any) { k.notes = append(k.notes, fmt.Sprintf(k.tr(s), a...)) }

func other(side string) string {
	if side == "red" {
		return "blue"
	}
	return "red"
}

// spots prend n places libres, assez grandes, groupées.
func (k *mizMaker) spots(g *mizField, p *mizPlane, n int) []mizSpot {
	busy := k.used[g.ID]
	if busy == nil {
		busy = map[int]bool{}
		k.used[g.ID] = busy
	}
	var l []mizSpot
	for _, s := range g.P {
		want := 1
		if p.Helo {
			want = 2
		}
		if busy[s.Idx] || s.Kind&want == 0 {
			continue
		}
		if s.W == 0 || s.L == 0 {
			if p.W > 16 {
				continue // taille inconnue : petits avions seulement
			}
		} else if s.W < p.W || s.L < p.L || s.H > 0 && s.H < p.Z {
			continue
		}
		l = append(l, s)
	}
	// Les places découvertes et les plus justes d'abord, pour garder les grandes.
	rank := func(s mizSpot) float64 { return float64(s.Kind&4)*100 + math.Floor(s.W/10) }
	sort.SliceStable(l, func(i, j int) bool { return rank(l[i]) < rank(l[j]) })
	if len(l) > n {
		o := l[0]
		sort.SliceStable(l, func(i, j int) bool {
			a, b := l[i], l[j]
			return math.Hypot(a.X-o.X, a.Y-o.Y)+rank(a)*30 < math.Hypot(b.X-o.X, b.Y-o.Y)+rank(b)*30
		})
		l = l[:n]
	}
	if len(l) < n {
		return nil
	}
	for _, s := range l {
		busy[s.Idx] = true
	}
	return l
}

func wrapped(n int, id string, p tb) tb {
	return tb{"number": n, "auto": false, "id": "WrappedAction", "enabled": true, "params": tb{"action": tb{"id": id, "params": p}}}
}

// point écrit une étape de route.
func mizPoint(typ, action string, x, y, alt, speed float64, tasks tl) tb {
	if tasks == nil {
		tasks = tl{}
	}
	return tb{"alt": alt, "alt_type": "BARO", "type": typ, "action": action, "x": x, "y": y, "speed": speed, "speed_locked": true, "ETA": 0, "ETA_locked": false,
		"formation_template": "", "properties": tb{"addopt": tb{}}, "task": tb{"id": "ComboTask", "params": tb{"tasks": tasks}}}
}

func landing(g *mizField, elev float64) tb {
	p := mizPoint("Land", "Landing", g.X, g.Y, elev, 138.88888888889, nil)
	p["airdromeId"] = g.ID
	return p
}

type mizFlight struct {
	name, side, task, skill string
	p                       *mizPlane
	call, num               int
	calls                   []string
	n                       int
	pts                     tl
	at                      [][3]float64 // x, y, altitude de chaque avion
	hdg                     float64      // radians
	park                    []mizSpot
	ship                    int
	fuel                    float64
	arms                    map[int]string
	gun                     int
	mhz                     float64
	delay                   float64
	radio                   tb
	first                   int // premier unitId réservé, sinon 0
	gid                     int
}

func (k *mizMaker) fly(f mizFlight) {
	if f.gid == 0 {
		k.group++
		f.gid = k.group
	}
	p0 := f.pts[0].(tb)
	p0["ETA"], p0["ETA_locked"] = f.delay, true
	var units tl
	for i := range f.n {
		id := f.first
		if id == 0 || i > 0 {
			k.unit++
			id = k.unit
		}
		at := f.at[min(i, len(f.at)-1)]
		pyl := map[int]any{}
		for n, c := range f.arms {
			pyl[n] = tb{"CLSID": c}
		}
		u := tb{"alt": at[2], "alt_type": "BARO", "livery_id": "default", "skill": f.skill, "speed": p0["speed"], "type": f.p.ID, "unitId": id,
			"psi": -f.hdg, "heading": f.hdg, "onboard_num": fmt.Sprintf("%03d", id%1000), "x": at[0], "y": at[1], "name": fmt.Sprintf("%s-%d", f.name, i+1),
			"payload":  tb{"pylons": pyl, "fuel": math.Round(f.p.Fuel * f.fuel / 100), "flare": f.p.Flare, "chaff": f.p.Chaff, "gun": f.gun},
			"callsign": mixed{tb{"name": fmt.Sprintf("%s%d%d", f.calls[f.call-1], f.num, i+1)}, map[int]any{1: f.call, 2: f.num, 3: i + 1}}}
		if len(f.p.Prop) > 0 {
			o := tb{}
			for a, b := range f.p.Prop {
				o[a] = b
			}
			u["AddPropAircraft"] = o
		}
		if f.radio != nil {
			u["Radio"] = f.radio["r"]
		}
		if f.park != nil {
			u["parking"], u["parking_id"] = strconv.Itoa(f.park[i].Idx), f.park[i].Name
		} else if f.ship != 0 {
			k.pads++
			u["parking"], u["parking_id"] = strconv.Itoa(k.pads), strconv.Itoa(k.pads)
		}
		units = append(units, u)
	}
	at := f.at[0]
	g := tb{"modulation": 0, "tasks": tb{}, "task": f.task, "uncontrolled": false, "uncontrollable": false, "dynSpawnTemplate": false, "radioSet": f.radio == nil,
		"groupId": f.gid, "hidden": false, "x": at[0], "y": at[1], "name": f.name, "communication": true, "start_time": f.delay, "frequency": f.mhz,
		"route": tb{"points": f.pts}, "units": units}
	if f.p.Helo {
		k.copter[f.side] = append(k.copter[f.side], g)
	} else {
		k.air[f.side] = append(k.air[f.side], g)
	}
}

// mixed est une table Lua à clés entières et nommées, comme les indicatifs.
type mixed struct {
	s tb
	n map[int]any
}

// ---- Radios ----------------------------------------------------------------

func band(f float64) int {
	switch {
	case f >= 30 && f < 88:
		return 1
	case f >= 100 && f < 156:
		return 2
	case f >= 225 && f < 400:
		return 3
	}
	return 0
}

type mizChan struct {
	name string // en anglais, montré dans l'éditeur et le briefing
	f    []float64
}

// channels liste les stations d'Ogma, dans l'ordre des canaux.
func (k *mizMaker) channels() []mizChan {
	n := k.f.Name
	l := []mizChan{{n + " Ground", k.f.Freqs(svcGround)}, {n + " Tower", k.f.Freqs(svcTower)}, {n + " Approach", k.f.Freqs(svcApproach)}}
	z := zoneOf[k.f]
	if z != nil && !z.Old {
		l = append(l, mizChan{z.Civ, z.FreqC})
		if z.Mil != "" {
			l = append(l, mizChan{z.Mil, z.FreqM})
		}
	}
	s := sideFreqs[k.q.Map]
	add := func(ok bool, name, svc string) {
		if ok && len(s[svc]) > 0 {
			l = append(l, mizChan{name, s[svc]})
		}
	}
	add(k.q.Awacs, mizAwacs[k.q.AwacsCall-1], svcAwacs)
	if k.q.Tanker != "" {
		l = append(l, mizChan{"Tanker (DCS)", []float64{k.tankMhz}})
	}
	add(k.boat != 0, "Marshal", svcMarshal)
	add(k.boat != 0, "Carrier Tower", svcBoat)
	add(k.boat != 0, "Carrier Approach", svcBoatApp)
	add(k.q.Range, "Range Control", svcRange)
	if k.to != k.f {
		n = k.to.Name
		l = append(l, mizChan{n + " Approach", k.to.Freqs(svcApproach)}, mizChan{n + " Tower", k.to.Freqs(svcTower)}, mizChan{n + " Ground", k.to.Freqs(svcGround)})
	}
	return l
}

// radios remplit les canaux préréglés de l'avion, chaque radio dans ses bandes.
// Sans cela, il garde ceux de DCS.
func (k *mizMaker) radios(pl *mizPlane, l []mizChan) (tb, map[string]string) {
	where := map[string]string{}
	out := map[int]any{}
	for i := 1; i <= 4; i++ {
		def := pl.Radio[strconv.Itoa(i)]
		if len(def) == 0 {
			continue
		}
		var bands [4]bool
		for _, f := range def {
			bands[band(f)] = true
		}
		ch, mod, names := map[int]any{}, map[int]any{}, map[int]any{}
		for j, f := range def {
			ch[j+1], mod[j+1], names[j+1] = f, 0, ""
			if band(f) == 1 {
				mod[j+1] = 1
			}
		}
		j := 0
		for _, c := range l {
			pick := 0.0
			for _, b := range []int{3, 2, 1} {
				for _, f := range c.f {
					if pick == 0 && bands[b] && band(f) == b && (b != 2 || f >= 118 && f < 150) {
						pick = f
					}
				}
			}
			if pick == 0 || j >= len(def) {
				continue
			}
			j++
			ch[j], names[j], mod[j] = pick, c.name, 0
			if band(pick) == 1 {
				mod[j] = 1
			}
			if where[c.name] == "" {
				where[c.name] = fmt.Sprintf("radio %d, %s %d", i, k.tr("canal"), j)
			}
		}
		out[i] = tb{"channels": ch, "modulations": mod, "channelsNames": names}
	}
	if len(out) == 0 {
		return nil, where
	}
	return tb{"r": out}, where
}

// ---- Contenu ---------------------------------------------------------------

func (k *mizMaker) check() error {
	q := &k.q
	bad := func(s string, a ...any) error { return errors.New(fmt.Sprintf(k.tr(s), a...)) }
	if q.Map == "Irak" {
		return bad("Irak : les numéros de parking de cette carte ne sont publiés nulle part, la mission serait fausse.")
	}
	if k.m = k.t.Maps[q.Map]; k.m == nil {
		return bad("Carte inconnue.")
	}
	k.rel = reliefs[q.Map]
	if q.To == "" {
		q.To = q.From
	}
	k.f, k.to = fieldNamed(q.Map, q.From), fieldNamed(q.Map, q.To)
	k.g, k.gto = k.m.Air[q.From], k.m.Air[q.To]
	if k.f == nil || k.to == nil || k.g == nil || k.gto == nil {
		return bad("Terrain inconnu.")
	}
	if k.pl = k.t.plane(q.Plane); k.pl == nil || !k.pl.Fly {
		return bad("Avion inconnu.")
	}
	if q.Side != "red" {
		q.Side = "blue"
	}
	if !slices.Contains(mizStarts, q.Start) {
		q.Start = "froid"
	}
	q.Seats = inRange(q.Seats, 1, 8, 1)
	q.Host = q.Host || q.Seats > 1
	k.seats = []*mizPlane{k.pl}
	for i := 1; i < q.Seats; i++ {
		p := k.pl
		if i <= len(q.Mates) && q.Mates[i-1] != "" {
			if p = k.t.plane(q.Mates[i-1]); p == nil || !p.Fly {
				return bad("Avion inconnu.")
			}
		}
		k.seats = append(k.seats, p)
	}
	q.Fuel = inRange(q.Fuel, 10, 100, 100)
	q.Alt = inRange(q.Alt, 500, 45000, 10000)
	q.Dist = inRange(q.Dist, 5, 80, 20)
	q.Call, q.CallN = inRange(q.Call, 1, 8, 4), inRange(q.CallN, 1, 9, 1)
	q.AwacsCall = inRange(q.AwacsCall, 1, 5, 2)
	q.Arr, q.Dep, q.Loc = max(0, min(q.Arr, 12)), max(0, min(q.Dep, 12)), max(0, min(q.Loc, 6))
	q.Every, q.Most = inRange(q.Every, 1, 60, 5), inRange(q.Most, 2, 20, 8)
	if mizKinds[q.Kind] == nil {
		q.Kind = "mixte"
	}
	q.Foes = max(0, min(q.Foes, 8))
	if mizFoes[q.Foe] == nil {
		q.Foe = "MiG-29S"
	}
	if !slices.Contains(mizSkills, q.Skill) {
		q.Skill = "Good"
	}
	q.FoeDist, q.FoeAlt = inRange(q.FoeDist, 15, 150, 60), inRange(q.FoeAlt, 1000, 45000, 20000)
	if q.Tanker != "" && !slices.Contains(mizTanks, q.Tanker) {
		q.Tanker = "KC-135"
	}
	q.TankAlt, q.TankKt = inRange(q.TankAlt, 3000, 32000, 20000), inRange(q.TankKt, 180, 330, 280)
	q.TankCh, q.BoatCh, q.BoatIcls = inRange(q.TankCh, 1, 126, 25), inRange(q.BoatCh, 1, 126, 74), inRange(q.BoatIcls, 1, 20, 11)
	if q.Boat != "" && !slices.ContainsFunc(mizBoats, func(b mizShip) bool { return b.ID == q.Boat }) {
		q.Boat = "Stennis"
	}
	if q.Start == "bateau" && q.Boat == "" {
		return bad("Choisis un porte-avions pour en décoller.")
	}
	q.RangeDist = inRange(q.RangeDist, 8, 60, 20)
	q.NfDist, q.NfRad, q.NfTop = inRange(q.NfDist, 5, 80, 20), inRange(q.NfRad, 1, 15, 4), max(0, min(q.NfTop, 60000))
	q.Vis, q.FogVis, q.FogTop = inRange(q.Vis, 1, 80, 80), inRange(q.FogVis, 100, 6000, 1500), inRange(q.FogTop, 100, 3000, 600)
	q.QNH = inRange(q.QNH, 950, 1050, 1013.25)
	q.Temp = max(-40, min(q.Temp, 50))
	q.Turb = max(0, min(q.Turb, 60))
	for i := range q.Wind {
		q.Wind[i].Kt, q.Wind[i].Dir = max(0, min(q.Wind[i].Kt, 100)), norm360(q.Wind[i].Dir)
	}
	q.Base = max(0, min(q.Base, 18000))
	if len([]rune(q.Name)) > 40 {
		q.Name = string([]rune(q.Name)[:40])
	}
	for _, v := range []*float64{&q.Az, &q.FoeAz, &q.NfAz} {
		if *v < 0 || *v > 360 {
			*v = -1 // au choix d'Ogma
		}
	}
	return nil
}

func (k *mizMaker) put(lat, lon float64) (float64, float64) { return k.m.project(lat, lon) }

func hdgTo(x1, y1, x2, y2 float64) float64 {
	return math.Mod(math.Atan2(y2-y1, x2-x1)+2*math.Pi, 2*math.Pi)
}

// carrier place le navire dans l'eau libre la plus proche, face au vent.
func (k *mizMaker) carrier() error {
	if k.q.Boat == "" {
		return nil
	}
	const step = 0.1
	best := math.Inf(1)
	free := func(lat, lon, r float64) bool {
		for az := 0.0; az < 360; az += 30 {
			for _, d := range []float64{r / 3, r * 2 / 3, r} {
				a, o := offset(lat, lon, az, d)
				if h, in := k.rel.at(a, o); !in || h > 0 {
					return false
				}
			}
		}
		h, in := k.rel.at(lat, lon)
		return in && h == 0
	}
	if k.rel != nil {
		for i := -45; i <= 45; i++ {
			for j := -70; j <= 70; j++ {
				lat, lon := k.f.Lat+float64(i)*step, k.f.Lon+float64(j)*step
				d := k.f.Local(lat, lon).Len() / nm
				if d < best && d < 260 && free(lat, lon, 18) {
					best, k.blat, k.blon = d, lat, lon
				}
			}
		}
	}
	if math.IsInf(best, 1) {
		return errors.New(k.tr("Pas de mer assez proche de ce terrain pour un porte-avions. Choisis un autre terrain de départ ou retire le navire."))
	}
	w := k.q.Wind[0]
	hdg, run := w.Dir, 0.0
	for _, d := range []float64{0, 30, -30, 60, -60, 90, -90, 120, -120, 150, -150, 180} {
		h, r := norm360(w.Dir+d), 0.0
		for ; r < 40; r += 2 {
			a, o := offset(k.blat, k.blon, h, r+4)
			if v, in := k.rel.at(a, o); !in || v > 0 {
				break
			}
		}
		if r > run+8 {
			hdg, run = h, r
		}
	}
	speed := max(5, min(30, 27-w.Kt)) * kt
	k.group++
	k.unit++
	k.boat = k.unit
	k.bx, k.by = k.put(k.blat, k.blon)
	ea, eo := offset(k.blat, k.blon, hdg, run)
	ex, ey := k.put(ea, eo)
	k.bhdg = hdgTo(k.bx, k.by, ex, ey)
	call, ch := "CVN", k.q.BoatCh
	mhzT := 962 + float64(ch) - 1
	if ch > 63 {
		mhzT = 1151 + float64(ch) - 64
	}
	tasks := tl{wrapped(1, "ActivateBeacon", tb{"type": 4, "AA": false, "callsign": call, "modeChannel": "X", "channel": ch, "system": 3, "unitId": k.boat, "bearing": true, "frequency": mhzT * 1e6})}
	us := k.q.Boat != "KUZNECOW"
	if us {
		tasks = append(tasks, wrapped(2, "ActivateICLS", tb{"type": 131584, "channel": k.q.BoatIcls, "unitId": k.boat}))
	}
	if us && k.q.Boat != "LHA_Tarawa" {
		tasks = append(tasks, wrapped(3, "ActivateLink4", tb{"frequency": 336000000, "name": call, "unitId": k.boat}), wrapped(4, "ActivateACLS", tb{"name": call, "unitId": k.boat}))
	}
	pts := tl{mizPoint("Turning Point", "Turning Point", k.bx, k.by, 0, speed, tasks), mizPoint("Turning Point", "Turning Point", ex, ey, 0, speed, nil),
		mizPoint("Turning Point", "Turning Point", k.bx, k.by, 0, 15*kt, nil), mizPoint("Turning Point", "Turning Point", ex, ey, 0, speed, nil)}
	pts[0].(tb)["ETA_locked"] = true
	i := slices.IndexFunc(mizBoats, func(b mizShip) bool { return b.ID == k.q.Boat })
	name := mizBoats[i].Name
	k.ships[k.q.Side] = append(k.ships[k.q.Side], tb{"visible": false, "tasks": tb{}, "uncontrollable": false, "route": tb{"points": pts}, "groupId": k.group, "hidden": false, "x": k.bx, "y": k.by,
		"name": name, "start_time": 0, "units": tl{tb{"type": k.q.Boat, "transportable": tb{"randomTransportable": false}, "unitId": k.boat, "skill": "High", "x": k.bx, "y": k.by, "name": name,
			"heading": k.bhdg, "modulation": 0, "frequency": 127500000}}})
	if mizBoats[i].Kind != "" {
		k.note("%s : le module Supercarrier est nécessaire pour décoller du pont ou y apponter.", name)
	}
	t := fmt.Sprintf("%s, %.0f NM / %03.0f°, TACAN %dX", name, best, norm360(math.Round(k.f.Local(k.blat, k.blon).Hdg())), ch)
	if us {
		t += fmt.Sprintf(", ICLS %d", k.q.BoatIcls)
	}
	t += fmt.Sprintf(", BRC %03.0f°", norm360(math.Round(hdg-k.f.MagVar)))
	k.say("Porte-avions", t)
	k.say("Face au vent", fmt.Sprintf(k.tr("%.0f minutes, puis demi-tour"), run*nm/speed/60))
	if k.q.Start != "bateau" {
		k.wps = append(k.wps, mizWp{"CARRIER", k.blat, k.blon, 0})
	}
	return nil
}

func (k *mizMaker) say(label, text string) { k.brief = append(k.brief, [2]string{k.tr(label), text}) }

func (k *mizMaker) support() {
	q := &k.q
	avoid := []float64{}
	if q.Foes > 0 {
		avoid = append(avoid, q.FoeAz)
	}
	if q.Awacs {
		az := k.open(k.f.Lat, k.f.Lon, 50, avoid...)
		typ, p := "E-3A", (*mizPlane)(nil)
		if q.Side == "red" {
			typ = "A-50"
		}
		p = k.t.plane(typ)
		x, y := k.put(offset(k.f.Lat, k.f.Lon, az, 50))
		x2, y2 := k.put(offset(k.f.Lat, k.f.Lon, az+40, 50))
		k.group++
		tasks := tl{tb{"number": 1, "auto": true, "id": "AWACS", "enabled": true, "params": tb{}}}
		if p.Eplrs {
			tasks = append(tasks, wrapped(2, "EPLRS", tb{"value": true, "groupId": k.group}))
		}
		if q.Flow {
			tasks = append(tasks, wrapped(len(tasks)+1, "SetUnlimitedFuel", tb{"value": true}))
		}
		tasks = append(tasks, k.orbit(len(tasks)+1, 9144, 200))
		k.fly(mizFlight{name: q.named(mizAwacs[q.AwacsCall-1]), side: q.Side, task: "AWACS", skill: "High", p: p, call: q.AwacsCall, num: 1, calls: mizAwacs, n: 1, fuel: 100, mhz: 251, gid: k.group,
			at: [][3]float64{{x, y, 9144}}, hdg: hdgTo(x, y, x2, y2),
			pts: tl{mizPoint("Turning Point", "Turning Point", x, y, 9144, 200, tasks), mizPoint("Turning Point", "Turning Point", x2, y2, 9144, 200, nil)}})
		k.say("AWACS", mizAwacs[q.AwacsCall-1]+" ("+typ+")")
		avoid = append(avoid, az)
	}
	if q.Tanker != "" {
		p := k.t.plane(q.Tanker)
		dist, lat, lon := 35.0, k.f.Lat, k.f.Lon
		if q.Start == "bateau" {
			lat, lon = k.blat, k.blon
		}
		az := k.open(lat, lon, dist+25, avoid...)
		h, _ := k.top(lat, lon, az, dist+25)
		alt := max(q.TankAlt*ft, h+600)
		a1, o1 := offset(lat, lon, az, dist-10)
		a2, o2 := offset(lat, lon, az, dist+20)
		x, y := k.put(a1, o1)
		x2, y2 := k.put(a2, o2)
		v := q.TankKt * kt * math.Sqrt(1.225/(1.225*math.Exp(-alt/9000))) // vitesse vraie
		k.group++
		k.unit++
		f := 1088 + float64(q.TankCh) - 1
		if q.TankCh > 63 {
			f = 1025 + float64(q.TankCh) - 64
		}
		tasks := tl{tb{"number": 1, "auto": true, "id": "Tanker", "enabled": true, "params": tb{}},
			wrapped(2, "ActivateBeacon", tb{"type": 4, "AA": false, "callsign": "TKR", "modeChannel": "Y", "channel": q.TankCh, "system": 5, "unitId": k.unit, "bearing": true, "frequency": f * 1e6})}
		if q.Flow { // la partie dure : il reste en l'air
			tasks = append(tasks, wrapped(3, "SetUnlimitedFuel", tb{"value": true}))
		}
		o := k.orbit(1, alt, v)
		call := 1 + slices.Index(mizTanks, q.Tanker)%3
		k.fly(mizFlight{name: mizTCall[call-1], side: q.Side, task: "Refueling", skill: "High", p: p, call: call, num: 1, calls: mizTCall, n: 1, fuel: 100, mhz: k.tankMhz, first: k.unit, gid: k.group,
			at: [][3]float64{{x, y, alt}}, hdg: hdgTo(x, y, x2, y2),
			pts: tl{mizPoint("Turning Point", "Turning Point", x, y, alt, v, append(tasks, renum(o, len(tasks)+1))), mizPoint("Turning Point", "Turning Point", x2, y2, alt, v, nil)}})
		k.say("Ravitailleur", fmt.Sprintf("%s 1-1 (%s), TACAN %dY, %.3f MHz, %.0f ft, %.0f kt, %.0f NM / %03.0f°", mizTCall[call-1], q.Tanker, q.TankCh, k.tankMhz, math.Round(alt/ft/100)*100, q.TankKt, dist, norm360(math.Round(az-k.f.MagVar))))
		k.wps = append(k.wps, mizWp{"TANKER", a1, o1, max(alt-300, 300)})
	}
}

// named ajoute la marque de la campagne à un nom de groupe.
func (q *mizAsk) named(s string) string {
	if q.tag == "" {
		return s
	}
	return s + " " + q.tag
}

func renum(t tb, n int) tb { t["number"] = n; return t }

func (k *mizMaker) orbit(n int, alt, v float64) tb {
	return tb{"number": n, "auto": false, "id": "Orbit", "enabled": true, "params": tb{"altitude": alt, "pattern": "Race-Track", "speed": v, "speedEdited": true}}
}

func (k *mizMaker) foes() {
	q := &k.q
	if q.Foes == 0 {
		return
	}
	p := k.t.plane(q.Foe)
	side := other(q.Side)
	arms, gun, task := mizFoes[q.Foe], 100, "CAP"
	if !q.FoeArmed {
		arms, gun, task = nil, 0, "Nothing"
	}
	for i, left := 0, q.Foes; left > 0; i++ {
		n := min(left, 2)
		left -= n
		az := q.FoeAz + float64((i+1)/2*12)*float64(1-i%2*2)
		h, _ := k.top(k.f.Lat, k.f.Lon, az, q.FoeDist)
		alt := max(q.FoeAlt*ft, h+600)
		v := min(p.V/3.6*0.5, 240)
		la, lo := offset(k.f.Lat, k.f.Lon, az, q.FoeDist)
		x, y := k.put(la, lo)
		la2, lo2 := offset(la, lo, az+90, 15)
		if q.FoeCum {
			la2, lo2 = offset(k.f.Lat, k.f.Lon, az, 10)
		}
		x2, y2 := k.put(la2, lo2)
		var t1, t2 tl
		if q.FoeArmed {
			t1 = tl{tb{"number": 1, "auto": true, "key": "CAP", "id": "EngageTargets", "enabled": true, "params": tb{"targetTypes": tl{"Air"}, "priority": 0}}}
		} else {
			t1 = tl{wrapped(1, "Option", tb{"name": 0, "value": 4})} // ne tire pas
		}
		if q.FoeCum {
			t2 = tl{k.orbit(1, alt, v)}
			t2[0].(tb)["params"].(tb)["pattern"] = "Circle"
		} else {
			t1 = append(t1, k.orbit(2, alt, v))
		}
		var at [][3]float64
		for j := range n {
			at = append(at, [3]float64{x - float64(j)*600, y + float64(j)*600, alt})
		}
		k.fly(mizFlight{name: q.named(fmt.Sprintf("Hostile %d", i+1)), side: side, task: task, skill: q.Skill, p: p, call: 1 + i%8, num: 9, calls: mizCalls, n: n, fuel: 100, arms: arms, gun: gun, mhz: p.Mhz,
			at: at, hdg: hdgTo(x, y, x2, y2), pts: tl{mizPoint("Turning Point", "Turning Point", x, y, alt, v, t1), mizPoint("Turning Point", "Turning Point", x2, y2, alt, v, t2)}})
	}
	how := "attendent dans leur secteur"
	if q.FoeCum {
		how = "volent vers le terrain"
	}
	arm := "armés"
	if !q.FoeArmed {
		arm = "sans armes, ne tirent pas"
	}
	k.say("Adversaires", fmt.Sprintf("%d × %s, %.0f NM / %03.0f°, %s, %s", q.Foes, q.Foe, q.FoeDist, norm360(math.Round(q.FoeAz-k.f.MagVar)), k.tr(arm), k.tr(how)))
}

func (k *mizMaker) zone(name string, lat, lon, r float64, c tl) {
	x, y := k.put(lat, lon)
	k.zones = append(k.zones, tb{"radius": r * nm, "zoneId": len(k.zones) + 1, "color": c, "properties": tb{}, "hidden": false, "x": x, "y": y, "name": name, "type": 0, "heading": 0})
}

func (k *mizMaker) areas() {
	q := &k.q
	if q.Range {
		// Le terrain le plus plat, à terre, autour de la distance voulue.
		best, bl, bo, bd := math.Inf(1), 0.0, 0.0, 0.0
		for az := 0.0; az < 360; az += 10 {
			if q.strike != nil && math.Abs(angDiff(az, q.strike.Az)) > 60 {
				continue
			}
			for _, d := range []float64{q.RangeDist - 3, q.RangeDist, q.RangeDist + 3} {
				la, lo := offset(k.f.Lat, k.f.Lon, az, d)
				lo1, hi1 := math.Inf(1), 0.0
				for i := -1; i <= 1; i++ {
					for j := -1; j <= 1; j++ {
						if h, in := k.rel.at(la+float64(i)*reliefStep, lo+float64(j)*reliefStep); in {
							lo1, hi1 = min(lo1, h), max(hi1, h)
						} else {
							lo1 = 0
						}
					}
				}
				near := slices.ContainsFunc(fields, func(f *Airfield) bool { return f.Map == q.Map && f.Local(la, lo).Len() < 5*nm })
				if lo1 > 0 && !near && hi1-lo1+math.Abs(d-q.RangeDist)*20 < best {
					best, bl, bo, bd = hi1-lo1+math.Abs(d-q.RangeDist)*20, la, lo, az
				}
			}
		}
		if math.IsInf(best, 1) {
			q.Range = false
			k.note("Pas de terre assez plate à cette distance : champ de tir retiré.")
		} else {
			if q.strike != nil {
				q.strike.Lat, q.strike.Lon, q.strike.Done = bl, bo, true
			} else {
				k.zone("Range", bl, bo, 3, tl{1, 0.6, 0, 0.15})
			}
			side := other(q.Side)
			for i, typ := range []string{"Ural-375", "KAMAZ Truck", "GAZ-66", "Ural-375", "T-55", "T-55"} {
				la, lo := offset(bl, bo, float64(i)*60, 0.25)
				x, y := k.put(la, lo)
				g, u := k.ids()
				pt := mizPoint("Turning Point", "Off Road", x, y, 0, 0, tl{wrapped(1, "Option", tb{"name": 0, "value": 4})})
				pt["ETA_locked"] = true
				k.cars[side] = append(k.cars[side], tb{"visible": true, "tasks": tb{}, "uncontrollable": false, "task": "Ground Nothing", "taskSelected": true, "route": tb{"spans": tb{}, "points": tl{pt}},
					"groupId": g, "hidden": false, "x": x, "y": y, "name": q.named(fmt.Sprintf("Target %d", i+1)), "start_time": 0,
					"units": tl{tb{"skill": "Average", "coldAtStart": false, "type": typ, "unitId": u, "x": x, "y": y, "name": q.named(fmt.Sprintf("Target %d", i+1)) + "-1", "heading": 0, "playerCanDrive": false}}})
			}
			label, wp := "Champ de tir", "RANGE"
			if q.strike != nil {
				label, wp = "Colonne ennemie", "TARGET"
			}
			k.say(label, fmt.Sprintf(k.tr("%.0f NM au %03.0f°, 6 cibles, rayon 3 NM"), k.f.Local(bl, bo).Len()/nm, norm360(math.Round(bd-k.f.MagVar))))
			k.wps = append(k.wps, mizWp{wp, bl, bo, 0})
		}
	}
	if q.NoFly {
		if q.NfAz < 0 {
			q.NfAz = norm360(k.f.Course + 90)
		}
		la, lo := offset(k.f.Lat, k.f.Lon, q.NfAz, q.NfDist)
		n := "No fly Alpha"
		if q.NfTop > 0 {
			n += fmt.Sprintf(" below %.0f ft", q.NfTop)
		}
		k.zone(n, la, lo, q.NfRad, tl{1, 0, 0, 0.15})
		t := fmt.Sprintf("Alpha, %.0f NM / %03.0f°, %.0f NM", q.NfDist, norm360(math.Round(q.NfAz-k.f.MagVar)), q.NfRad)
		if q.NfTop > 0 {
			t += fmt.Sprintf(", < %.0f ft", q.NfTop)
		}
		k.say("Zone interdite", t)
	}
}

// traffic ajoute les avions IA.
func (k *mizMaker) traffic() {
	q := &k.q
	types := mizKinds[q.Kind]
	seq := 0
	next := func() (*mizPlane, int, int) {
		p := k.t.plane(types[seq%len(types)])
		c := 1 + seq%8
		if c == q.Call {
			seq++
			c = 1 + seq%8
		}
		n := 2 + seq/8
		seq++
		return p, c, n
	}
	cruise := func(p *mizPlane, h float64) (alt, v float64) {
		alt, v = 3000, min(p.V/3.6*0.65, 220)
		if p.Helo || p.V < 750 && q.Kind == "ancien" {
			alt = 1000
		}
		return max(alt, h+500), v
	}
	// Où mènent les départs : les trois terrains les plus proches au-delà de 25 NM.
	type goal struct {
		g *mizField
		f *Airfield
		d float64
	}
	var goals []goal
	for n, g := range k.m.Air {
		f := fieldNamed(q.Map, n)
		if d := math.Hypot(g.X-k.g.X, g.Y-k.g.Y); f != nil && d > 25*nm && len(g.P) >= 6 {
			goals = append(goals, goal{g, f, d})
		}
	}
	sort.Slice(goals, func(i, j int) bool { return goals[i].d < goals[j].d })
	if goals = goals[:min(3, len(goals))]; !q.Flow {
		goals = goals[:min(1, len(goals))]
	}
	full, taken := false, []int(nil)
	for i := range q.Arr {
		p, c, n := next()
		az := k.open(k.f.Lat, k.f.Lon, 35) + []float64{0, 35, -35, 70, -70}[i%5]
		h, _ := k.top(k.f.Lat, k.f.Lon, az, 35)
		alt, v := cruise(p, h)
		la, lo := offset(k.f.Lat, k.f.Lon, az, 35)
		x, y := k.put(la, lo)
		k.fly(mizFlight{name: fmt.Sprintf("Arrival %d", i+1), side: q.Side, task: "Nothing", skill: "High", p: p, call: c, num: n, calls: mizCalls, n: 1, fuel: 60, mhz: p.Mhz, delay: float64(i) * q.Every * 60,
			at: [][3]float64{{x, y, alt}}, hdg: hdgTo(x, y, k.g.X, k.g.Y), pts: tl{mizPoint("Turning Point", "Turning Point", x, y, alt, v, nil), landing(k.g, k.f.ElevFt*ft)}})
	}
	for i := range q.Dep + q.Loc {
		p, c, n := next()
		s := k.spots(k.g, p, 1)
		for try := 1; s == nil && try < len(types); try++ { // trop grand pour ce terrain
			p, c, n = next()
			s = k.spots(k.g, p, 1)
		}
		if s == nil && len(taken) > 0 { // trafic continu : les places resservent, une fois libres
			for _, n := range taken {
				delete(k.used[k.g.ID], n)
			}
			taken = nil
			s = k.spots(k.g, p, 1)
		}
		if s == nil {
			full = true
			break
		}
		if q.Flow {
			taken = append(taken, s[0].Idx)
		}
		name, el := fmt.Sprintf("Departure %d", i+1), k.f.ElevFt*ft
		start := mizPoint("TakeOffParkingHot", "From Parking Area Hot", s[0].X, s[0].Y, el, 138.88888888889, nil)
		start["airdromeId"] = k.g.ID
		pts := tl{start}
		if i < q.Dep && len(goals) > 0 {
			to := goals[i%len(goals)]
			dest, destF, bd := to.g, to.f, to.d
			h, _ := k.top(k.f.Lat, k.f.Lon, k.f.Local(destF.Lat, destF.Lon).Hdg(), bd/nm)
			alt, v := cruise(p, h)
			la, lo := (k.f.Lat+destF.Lat)/2, (k.f.Lon+destF.Lon)/2
			x, y := k.put(la, lo)
			pts = append(pts, mizPoint("Turning Point", "Turning Point", x, y, alt, v, nil), landing(dest, destF.ElevFt*ft))
		} else {
			name = fmt.Sprintf("Local %d", i+1-q.Dep)
			az := k.open(k.f.Lat, k.f.Lon, 12)
			h, _ := k.top(k.f.Lat, k.f.Lon, az, 12)
			alt, v := cruise(p, h)
			alt = max(h+500, min(alt, 1500))
			for _, d := range []float64{-25, 25} {
				la, lo := offset(k.f.Lat, k.f.Lon, az+d, 12)
				x, y := k.put(la, lo)
				pts = append(pts, mizPoint("Turning Point", "Turning Point", x, y, alt, v*0.8, nil))
			}
			pts = append(pts, landing(k.g, el))
		}
		k.fly(mizFlight{name: name, side: q.Side, task: "Nothing", skill: "High", p: p, call: c, num: n, calls: mizCalls, n: 1, fuel: 60, mhz: p.Mhz, delay: (float64(i) + 0.5) * q.Every * 60,
			at: [][3]float64{{s[0].X, s[0].Y, el}}, park: s, pts: pts})
	}
	if full {
		k.note("Plus de place de parking à %s : une partie des départs IA est retirée.", k.f.Name)
	}
	if q.Arr+q.Dep+q.Loc > 0 && !q.Flow {
		k.say("Trafic", fmt.Sprintf(k.tr("arrivées %d, départs %d, vols locaux %d, un toutes les %.0f minutes"), q.Arr, q.Dep, q.Loc, q.Every))
	}
}

// flow prépare le trafic continu : une réserve de vols dans un script de la
// mission, qui les fait partir et arriver sans fin.
func (k *mizMaker) flow() {
	q := &k.q
	q.Arr, q.Dep, q.Loc = 10, 8, 2
	air, copter := k.air, k.copter
	k.air, k.copter = map[string]tl{}, map[string]tl{}
	k.traffic()
	pool := tb{"arr": tl{}, "dep": tl{}, "loc": tl{}}
	for cat, l := range map[string]tl{"AIRPLANE": k.air[q.Side], "HELICOPTER": k.copter[q.Side]} {
		for _, x := range l {
			g := x.(tb)
			kind := map[byte]string{'A': "arr", 'D': "dep", 'L': "loc"}[g["name"].(string)[0]]
			g["route"].(tb)["points"].(tl)[0].(tb)["ETA"] = 0
			g["name"] = map[string]string{"arr": "Arrival", "dep": "Departure", "loc": "Local"}[kind]
			pool[kind] = append(pool[kind].(tl), tb{"cat": cat, "country": map[string]int{"blue": 80, "red": 81}[q.Side], "data": g})
		}
	}
	k.air, k.copter = air, copter
	k.script = fmt.Sprintf("local every, most = %d, %d\n%s%s", int(q.Every*60), q.Most, "local "+luaFile("pool", pool), trafficLua)
	k.say("Trafic", fmt.Sprintf(k.tr("continu, un mouvement toutes les %.0f minutes, %d avions au plus"), q.Every, q.Most))
}

// players place les avions des joueurs.
func (k *mizMaker) players() error {
	q := &k.q
	skill := "Client"
	if !q.Host {
		skill = "Player"
	}
	ch := k.channels()
	el := k.f.ElevFt * ft
	var where map[string]string
	for g, i := 0, 0; i < len(k.seats); g++ {
		// Un vol : jusqu'à quatre avions du même type.
		pl, n := k.seats[i], 1
		for n < 4 && i+n < len(k.seats) && k.seats[i+n] == pl {
			n++
		}
		start := q.Start
		if start == "bateau" && i > 0 && !reDeck.MatchString(pl.ID) {
			start = "froid"
			k.note("%s ne se pose pas sur un porte-avions : il part du parking de %s.", planeName(pl.ID), k.f.Name)
		}
		i += n
		radio, w := k.radios(pl, ch)
		if where == nil {
			where = w
		}
		v := min(pl.V/3.6*0.6, 230)
		lat0, lon0 := k.f.Lat, k.f.Lon
		if start == "bateau" {
			lat0, lon0 = k.blat, k.blon
		}
		f := mizFlight{side: q.Side, task: "Nothing", skill: skill, p: pl, call: q.Call, num: 1 + (q.CallN-1+g)%9, calls: mizCalls,
			n: n, fuel: q.Fuel, gun: 100, mhz: pl.Mhz, radio: radio}
		f.name = fmt.Sprintf("%s %d", mizCalls[q.Call-1], f.num)
		if n == 1 {
			k.who = append(k.who, fmt.Sprintf("%s-1 (%s)", f.name, planeName(pl.ID)))
		} else {
			k.who = append(k.who, fmt.Sprintf("%s-1 … %d (%s)", f.name, n, planeName(pl.ID)))
		}
		var p0 tb
		switch start {
		case "froid", "chaud":
			if f.park = k.spots(k.g, pl, n); f.park == nil {
				return fmt.Errorf(k.tr("%s n'a pas assez de places pour cet avion : demande moins de joueurs, un départ sur la piste ou un autre terrain."), k.f.Name)
			}
			t := [2]string{"TakeOffParking", "From Parking Area"}
			if start == "chaud" {
				t = [2]string{"TakeOffParkingHot", "From Parking Area Hot"}
			}
			for _, s := range f.park {
				f.at = append(f.at, [3]float64{s.X, s.Y, el})
			}
			p0 = mizPoint(t[0], t[1], f.at[0][0], f.at[0][1], el, 138.88888888889, nil)
			p0["airdromeId"] = k.g.ID
		case "piste":
			f.at = [][3]float64{{k.g.X, k.g.Y, el}}
			p0 = mizPoint("TakeOff", "From Runway", k.g.X, k.g.Y, el, 138.88888888889, nil)
			p0["airdromeId"] = k.g.ID
		case "bateau":
			f.at, f.ship, f.hdg = [][3]float64{{k.bx, k.by, 0}}, k.boat, k.bhdg
			p0 = mizPoint("TakeOffParking", "From Parking Area", k.bx, k.by, 0, 138.88888888889, nil)
			p0["linkUnit"], p0["helipadId"] = k.boat, k.boat
		case "vol":
			az := q.Az
			if az < 0 {
				az = k.open(k.f.Lat, k.f.Lon, q.Dist)
			}
			h, _ := k.top(k.f.Lat, k.f.Lon, az, q.Dist)
			alt := max(q.Alt*ft, h+300)
			lat0, lon0 = offset(k.f.Lat, k.f.Lon, az+float64(g)*6, q.Dist)
			x, y := k.put(lat0, lon0)
			f.hdg = hdgTo(x, y, k.g.X, k.g.Y)
			for i := range n {
				f.at = append(f.at, [3]float64{x - float64(i)*150, y + float64(i)*150, alt})
			}
			p0 = mizPoint("Turning Point", "Turning Point", x, y, alt, v, nil)
			if g == 0 {
				k.say("Départ en vol", fmt.Sprintf("%.0f NM / %03.0f°, %.0f ft", q.Dist, norm360(math.Round(az-k.f.MagVar)), math.Round(alt/ft/100)*100))
			}
		}
		f.pts = tl{p0}
		la, lo := lat0, lon0
		leg := func(w mizWp) {
			d := k.f.Local(w.lat, w.lon).Sub(k.f.Local(la, lo))
			h, _ := k.top(la, lo, d.Hdg(), d.Len()/nm)
			alt := w.alt
			if alt == 0 {
				alt = max(q.Alt*ft, h+300)
			}
			x, y := k.put(w.lat, w.lon)
			p := mizPoint("Turning Point", "Turning Point", x, y, alt, v, nil)
			p["name"] = w.name
			f.pts = append(f.pts, p)
			la, lo = w.lat, w.lon
		}
		for _, w := range k.wps {
			leg(w)
		}
		if k.to != k.f && len(k.wps) == 0 {
			leg(mizWp{"MID", (la + k.to.Lat) / 2, (lo + k.to.Lon) / 2, 0})
		}
		f.pts = append(f.pts, landing(k.gto, k.to.ElevFt*ft))
		k.fly(f)
	}
	if q.Host {
		k.brief = append(k.brief, [2]string{"", ""})
		k.say("Places", strings.Join(k.who, ", "))
	}
	k.brief = append(k.brief, [2]string{"", ""})
	for _, c := range ch {
		var l []string
		for _, f := range c.f {
			l = append(l, fmt.Sprintf("%.3f", f))
		}
		t := strings.Join(l, " / ")
		if w := where[c.name]; w != "" {
			t += " (" + w + ")"
		}
		k.brief = append(k.brief, [2]string{c.name, t})
	}
	return nil
}

func (k *mizMaker) weather() (tb, error) {
	q := &k.q
	wind := tb{}
	for i, n := range []string{"atGround", "at2000", "at8000"} {
		wind[n] = tb{"speed": math.Round(q.Wind[i].Kt*kt*100) / 100, "dir": norm360(q.Wind[i].Dir + 180)}
	}
	clouds := tb{"thickness": 200, "density": 0, "base": 300, "iprecptns": 0}
	sky := k.tr("Ciel clair")
	if q.Cloud != "" {
		i := slices.IndexFunc(k.t.Clouds, func(c [5]any) bool { return c[0] == q.Cloud })
		if i < 0 {
			return nil, errors.New(k.tr("Nuages inconnus."))
		}
		c := k.t.Clouds[i]
		b := max(c[3].(float64), min(c[4].(float64), q.Base*ft))
		clouds["preset"], clouds["base"] = q.Cloud, math.Round(b)
		sky = fmt.Sprintf("%s, base %.0f ft", c[1], math.Round(b/ft/100)*100)
	}
	w := tb{"atmosphere_type": 0, "type_weather": 0, "modifiedTime": false, "name": "Ogma", "wind": wind, "clouds": clouds, "season": tb{"temperature": q.Temp}, "qnh": math.Round(q.QNH*0.750062*1000) / 1000,
		"cyclones": tb{}, "enable_dust": false, "dust_density": 0, "enable_fog": q.Fog, "fog": tb{"visibility": 0, "thickness": 0}, "visibility": tb{"distance": q.Vis * 1000},
		"groundTurbulence": q.Turb, "halo": tb{"preset": "auto"}}
	vis := fmt.Sprintf("%.0f km", q.Vis)
	if q.Fog {
		w["fog"] = tb{"visibility": q.FogVis, "thickness": math.Round(q.FogTop * ft)}
		vis = fmt.Sprintf(k.tr("%.0f m dans le brouillard, jusqu'à %.0f ft"), q.FogVis, q.FogTop)
	}
	k.say("Météo", sky)
	k.say("Visibilité", vis)
	// Vent en cap magnétique, comme à la radio.
	d := norm360(math.Round((q.Wind[0].Dir-k.f.MagVar)/10) * 10)
	if d == 0 {
		d = 360
	}
	k.say("Vent", fmt.Sprintf("%03.0f° / %.0f kt", d, q.Wind[0].Kt))
	k.say("Température et QNH", fmt.Sprintf("%.0f °C, %.0f hPa / %.2f inHg", q.Temp, q.QNH, q.QNH*0.02953))
	return w, nil
}

// Camps de DCS, tels que l'éditeur les écrit.
var mizSides = map[string][]int{
	"blue": {21, 11, 8, 80, 28, 26, 13, 5, 16, 6, 15, 20, 12, 40, 45, 9, 46, 10, 3, 4, 1, 2},
	"red":  {18, 24, 27, 81, 34, 37, 19, 38, 0, 43, 47, 68},
}

func makeMiz(q mizAsk, tr func(string) string) (file []byte, brief string, notes []string, err error) {
	k := &mizMaker{q: q, t: mizAll(), tr: tr, air: map[string]tl{}, copter: map[string]tl{}, ships: map[string]tl{}, cars: map[string]tl{}, used: map[int]map[int]bool{}}
	if err = k.check(); err != nil {
		return
	}
	q0 := &k.q
	day, e1 := time.Parse("2006-01-02", q0.Date)
	clock, e2 := time.Parse("15:04", q0.Time)
	if e1 != nil || e2 != nil || day.Year() < 1930 || day.Year() > 2060 {
		err = errors.New(tr("Date ou heure illisible."))
		return
	}
	if q0.Foes > 0 && q0.FoeAz < 0 {
		q0.FoeAz = k.open(k.f.Lat, k.f.Lon, q0.FoeDist)
	}
	k.tankMhz = 133
	if !slices.ContainsFunc(k.seats, func(p *mizPlane) bool { return !p.uhf() }) {
		k.tankMhz = 253 // chaque joueur a une radio UHF
	}
	seats := map[string]string{"froid": "Parking, moteurs éteints", "chaud": "Parking, moteurs en marche", "piste": "Aligné sur la piste", "vol": "Déjà en vol", "bateau": "Pont du porte-avions"}
	if q0.Host {
		k.say("Joueurs", strconv.Itoa(q0.Seats))
	} else {
		k.say("Avion", fmt.Sprintf("%s, %s %d-1", planeName(q0.Plane), mizCalls[q0.Call-1], q0.CallN))
	}
	k.say("Aérodrome de départ", q0.From)
	k.say("Aérodrome d'arrivée", q0.To)
	k.say("Position de départ", tr(seats[q0.Start]))
	k.brief = append(k.brief, [2]string{"", ""})
	w, err := k.weather()
	if err != nil {
		return nil, "", nil, err
	}
	k.brief = append(k.brief, [2]string{"", ""})
	if err = k.carrier(); err != nil {
		return
	}
	k.support()
	k.foes()
	k.areas()
	// Les joueurs choisissent leur parking avant le trafic IA.
	held := k.brief
	k.brief = nil
	if err = k.players(); err != nil {
		return
	}
	last := k.brief
	k.brief = held
	if q0.Flow {
		k.flow()
	} else {
		k.traffic()
	}
	k.brief = append(k.brief, last...)

	nm0 := q0.Name
	if strings.TrimSpace(nm0) == "" {
		nm0 = q0.From + " " + q0.Plane
	}
	var b strings.Builder
	b.WriteString(tr("Mission créée par Ogma.") + "\n\n")
	for _, l := range k.brief {
		switch {
		case l[0] == "" && l[1] == "":
			b.WriteString("\n")
		default:
			b.WriteString(l[0] + " : " + l[1] + "\n")
		}
	}
	b.WriteString("\n" + tr("L'avion part sans armement : demande-le à l'équipe au sol."))
	brief = b.String()

	coal, all := tb{}, map[int]bool{}
	for s, l := range mizSides {
		var v tl
		for _, c := range l {
			v, all[c] = append(v, c), true
		}
		coal[s] = v
	}
	var neu tl
	for c := range 93 {
		if !all[c] && c != 14 {
			neu = append(neu, c)
		}
	}
	coal["neutrals"] = neu
	sides := tb{}
	for _, s := range []string{"blue", "red", "neutrals"} {
		o := tb{"bullseye": tb{"x": k.g.X, "y": k.g.Y}, "nav_points": tb{}, "name": s, "country": tb{}}
		if s != "neutrals" {
			c := tb{"id": map[string]int{"blue": 80, "red": 81}[s], "name": map[string]string{"blue": "CJTF Blue", "red": "CJTF Red"}[s]}
			for n, l := range map[string]map[string]tl{"plane": k.air, "helicopter": k.copter, "ship": k.ships, "vehicle": k.cars} {
				if len(l[s]) > 0 {
					c[n] = tb{"group": l[s]}
				}
			}
			o["country"] = tl{c}
		}
		sides[s] = o
	}
	if k.zones == nil {
		k.zones = tl{}
	}
	empty := func() tb { return tb{"conditions": tb{}, "actions": tb{}, "func": tb{}} }
	roles, pass := tb{}, tb{}
	for _, r := range []string{"artillery_commander", "instructor", "observer", "forward_observer"} {
		roles[r], pass[r] = tb{"neutrals": 0, "blue": 0, "red": 0}, tb{}
	}
	mis := tb{"version": 23, "theatre": k.m.Theatre, "currentKey": k.unit + 100, "maxDictId": 5, "requiredModules": tb{}, "goals": tb{}, "failures": tb{}, "forcedOptions": tb{},
		"date":          tb{"Year": day.Year(), "Month": int(day.Month()), "Day": day.Day()},
		"start_time":    clock.Hour()*3600 + clock.Minute()*60,
		"groundControl": tb{"isPilotControlVehicles": false, "roles": roles, "passwords": pass},
		"trig":          tb{"actions": tb{}, "events": tb{}, "custom": tb{}, "func": tb{}, "flag": tb{}, "conditions": tb{}, "customStartup": tb{}, "funcStartup": tb{}},
		"trigrules":     tb{}, "result": tb{"total": 0, "offline": empty(), "blue": empty(), "red": empty()},
		"pictureFileNameN": tb{}, "pictureFileNameR": tb{}, "pictureFileNameB": tb{}, "pictureFileNameServer": tb{},
		"descriptionText": "DictKey_descriptionText_1", "descriptionBlueTask": "DictKey_descriptionBlueTask_3", "descriptionRedTask": "DictKey_descriptionRedTask_2",
		"descriptionNeutralsTask": "DictKey_descriptionNeutralsTask_4", "sortie": "DictKey_sortie_5",
		"weather": w, "triggers": tb{"zones": k.zones}, "map": tb{"centerX": k.g.X, "centerY": k.g.Y, "zoom": 200000}, "coalitions": coal, "coalition": sides}
	dict := tb{"DictKey_descriptionText_1": brief, "DictKey_descriptionBlueTask_3": "", "DictKey_descriptionRedTask_2": "", "DictKey_descriptionNeutralsTask_4": "", "DictKey_sortie_5": nm0}
	if k.script != "" {
		const key = "DictKey_ActionText_6"
		dict[key], mis["maxDictId"] = k.script, 6
		mis["trig"].(tb)["actions"] = tl{`a_do_script(getValueDictByKey("` + key + `"));`}
		mis["trig"].(tb)["conditions"] = tl{"return(true)"}
		mis["trig"].(tb)["flag"] = tl{true}
		mis["trig"].(tb)["funcStartup"] = tl{"if mission.trig.conditions[1]() then mission.trig.actions[1]() end"}
		mis["trigrules"] = tl{tb{"actions": tl{tb{"KeyDict_text": key, "text": key, "predicate": "a_do_script"}}, "comment": "Ogma", "eventlist": "", "predicate": "triggerStart", "rules": tb{}, "colorItem": "0xffffffff"}}
	}

	stock := func() tb {
		full := func() tb { return tb{"InitFuel": 100} }
		c := map[string]string{"blue": "BLUE", "red": "RED"}[q0.Side]
		return tb{"allowHotStart": true, "unlimitedMunitions": true, "unlimitedAircrafts": true, "unlimitedFuel": true, "methanol_mixture": full(), "diesel": full(), "jet_fuel": full(), "gasoline": full(),
			"OperatingLevel_Air": 10, "OperatingLevel_Eqp": 10, "OperatingLevel_Fuel": 10, "speed": 16.666666, "periodicity": 30, "dynamicSpawn": q0.Dyn, "dynamicCargo": true,
			"suppliers": tb{}, "aircrafts": tb{}, "weapons": tb{}, "coalition": c, "size": 100}
	}
	ports, ware := map[int]any{}, map[int]any{}
	for _, id := range k.m.IDs {
		ports[id] = stock()
	}
	if k.boat != 0 {
		ware[k.boat] = stock()
	}
	opt := tb{"playerName": "Player", "miscellaneous": tb{}, "difficulty": tb{"geffect": "realistic", "padlock": false, "easyCommunication": false, "map": true, "miniHUD": false, "birds": 0,
		"optionsView": "optview_all", "permitCrash": false, "immortal": false, "easyFlight": false, "radio": false, "userMarks": true, "externalViews": true, "fuel": false, "weapons": false,
		"setGlobal": true, "labels": 0, "units": "imperial", "iconsTheme": "nato", "avionicsLanguage": "native", "wakeTurbulence": true}}

	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	for _, f := range [][2]string{{"mission", luaFile("mission", mis)}, {"options", luaFile("options", opt)}, {"warehouses", luaFile("warehouses", tb{"airports": ports, "warehouses": ware})},
		{"theatre", k.m.Theatre}, {"l10n/DEFAULT/dictionary", luaFile("dictionary", dict)}, {"l10n/DEFAULT/mapResource", luaFile("mapResource", tb{})}} {
		h, e := zw.Create(f[0])
		if e == nil {
			_, e = io.WriteString(h, f[1])
		}
		if e != nil {
			return nil, "", nil, e
		}
	}
	if err = zw.Close(); err != nil {
		return
	}
	return z.Bytes(), brief, k.notes, nil
}

// ---- Page ------------------------------------------------------------------

func mizFile(name string) string {
	s := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return -1
		}
		return r
	}, name)
	return "Ogma - " + strings.Trim(strings.Join(strings.Fields(s), " "), ". ")
}

type mizMade struct {
	name string
	b    []byte
}

// createMission fabrique la mission et la range dans Parties enregistrées, sans
// jamais remplacer un fichier.
func (a *App) createMission(q mizAsk) (map[string]any, error) {
	a.mu.Lock()
	lang := a.uiLang()
	a.mu.Unlock()
	b, brief, notes, err := makeMiz(q, func(s string) string { return trText(lang, s) })
	if err != nil {
		return nil, err
	}
	n := q.Name
	if strings.TrimSpace(n) == "" {
		n = q.From + " " + q.Plane
	}
	base := mizFile(n)
	v := map[string]any{"brief": brief, "notes": notes, "file": base + ".miz"}
	l := dcsProfiles()
	sort.SliceStable(l, func(i, j int) bool {
		if a, b := dedicated(l[i]), dedicated(l[j]); a != b {
			return b // le DCS où l'on vole d'abord
		}
		return mizUsed(l[i]).After(mizUsed(l[j]))
	})
	if len(l) > 0 {
		path, err := writeMission(l[0], base, b)
		if err != nil {
			return nil, err
		}
		v["path"], v["file"] = path, filepath.Base(path)
		// Serveur dédié sur ce PC : il lit son propre dossier de missions.
		if q.Host || q.Seats > 1 {
			for _, d := range l[1:] {
				if dedicated(d) {
					if p, err := writeMission(d, base, b); err == nil {
						v["server"] = p
					}
				}
			}
		}
	}
	a.mu.Lock()
	a.miz = mizMade{v["file"].(string), b}
	a.mu.Unlock()
	return v, nil
}

// dedicated reconnaît le profil d'un serveur dédié.
func dedicated(profile string) bool {
	return strings.Contains(strings.ToLower(filepath.Base(profile)), "server")
}

// writeMission range la mission dans un profil DCS, sous un nom encore libre.
func writeMission(profile, base string, b []byte) (string, error) {
	dir := filepath.Join(profile, "Missions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for i := 1; ; i++ {
		name := base + ".miz"
		if i > 1 {
			name = fmt.Sprintf("%s (%d).miz", base, i)
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) && i < 1000 {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(b)
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			os.Remove(f.Name())
			return "", err
		}
		return f.Name(), nil
	}
}

// mizUsed : le profil DCS le plus récemment utilisé reçoit la mission.
func mizUsed(dir string) time.Time {
	for _, n := range []string{"Logs/dcs.log", "Config/options.lua"} {
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil {
			return st.ModTime()
		}
	}
	return time.Time{}
}

// createLists donne à la page tout ce qui se choisit.
func createLists() map[string]any {
	t := mizAll()
	maps := map[string]any{}
	for n, m := range t.Maps {
		type row struct {
			N       string  `json:"n"`
			P       int     `json:"p"`
			W       float64 `json:"w"` // plus grande place d'avion
			La, Lo  float64
			Country string `json:"z"`
		}
		var l []row
		for _, f := range fields {
			if g := m.Air[f.Name]; f.Map == n && g != nil {
				r := row{N: f.Name, P: len(g.P), La: f.Lat, Lo: f.Lon}
				if z := zoneOf[f]; z != nil {
					r.Country = z.Name
				}
				l = append(l, r)
			}
		}
		sort.Slice(l, func(i, j int) bool { return l[i].N < l[j].N })
		maps[n] = l
	}
	var planes []map[string]any
	for _, p := range t.Planes {
		if p.Fly {
			planes = append(planes, map[string]any{"id": p.ID, "h": p.Helo, "n": planeName(p.ID)})
		}
	}
	sort.Slice(planes, func(i, j int) bool { return planes[i]["id"].(string) < planes[j]["id"].(string) })
	foes := []string{}
	for n := range mizFoes {
		foes = append(foes, n)
	}
	sort.Strings(foes)
	boats := [][3]string{}
	for _, b := range mizBoats {
		boats = append(boats, [3]string{b.ID, b.Name, b.Kind})
	}
	return map[string]any{"maps": maps, "planes": planes, "clouds": t.Clouds, "foes": foes, "boats": boats, "calls": mizCalls, "awacs": mizAwacs, "tankers": mizTanks}
}
