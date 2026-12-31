// Package mission writes DCS mission files.
package mission

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ogma/assets"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

type mizField struct {
	ID   int       `json:"id"`
	X, Y float64   // x north, y east, in metres
	P    []mizSpot `json:"p"`
}

var MizAll = sync.OnceValue(func() *mizTables {
	z, err := gzip.NewReader(bytes.NewReader(assets.Missions))
	if err != nil {
		panic(err)
	}
	t := &mizTables{}
	if err := json.NewDecoder(z).Decode(t); err != nil {
		panic(err)
	}
	return t
})

// reDeck: airplanes and helicopters that launch from a deck.
var reDeck = regexp.MustCompile(`^(?:FA-18|F-14|Su-33|AV8|UH-|Mi-|SA342|AH-|OH-?58|Ka-|CH-|SH-|T-45|A-4E)`)

// ---- Settings --------------------------------------------------------------

type MizWind struct{ Dir, Kt float64 } // where the wind comes from, true heading

// Strike: where to look for the column, then where it was placed.
type Strike struct {
	Az       float64
	Lat, Lon float64
	Done     bool
}

func Make(q Ask, tr func(string) string) (file []byte, brief string, notes []string, err error) {
	k := &mizMaker{q: q, t: MizAll(), tr: tr, air: map[string]tl{}, copter: map[string]tl{}, ships: map[string]tl{}, cars: map[string]tl{}, used: map[int]map[int]bool{}}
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
		k.tankMhz = 253 // every player has a UHF radio
	}
	seats := map[string]string{"froid": "Parking, moteurs éteints", "chaud": "Parking, moteurs en marche", "piste": "Aligné sur la piste", "vol": "Déjà en vol", "bateau": "Pont du porte-avions"}
	if q0.Host {
		k.say("Joueurs", strconv.Itoa(q0.Seats))
	} else {
		k.say("Avion", fmt.Sprintf("%s, %s %d-1", traffic.PlaneName(q0.Plane), mizCalls[q0.Call-1], q0.CallN))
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
	// Players choose their parking spot before the AI traffic.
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

func File(name string) string {
	s := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return -1
		}
		return r
	}, name)
	return "Ogma - " + strings.Trim(strings.Join(strings.Fields(s), " "), ". ")
}

type Made struct {
	Name string
	B    []byte
}

// Dedicated recognises a dedicated server's profile.
func Dedicated(profile string) bool {
	return strings.Contains(strings.ToLower(filepath.Base(profile)), "server")
}

// WriteMission stores the mission in a DCS profile, under a name still free.
func WriteMission(profile, base string, b []byte) (string, error) {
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

// Used: the most recently used DCS profile gets the mission.
func Used(dir string) time.Time {
	for _, n := range []string{"Logs/dcs.log", "Config/options.lua"} {
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil {
			return st.ModTime()
		}
	}
	return time.Time{}
}

// CreateLists gives the page everything that can be chosen.
func CreateLists() map[string]any {
	t := MizAll()
	maps := map[string]any{}
	for n, m := range t.Maps {
		type row struct {
			N       string  `json:"n"`
			P       int     `json:"p"`
			W       float64 `json:"w"` // largest airplane spot
			La, Lo  float64
			Country string `json:"z"`
		}
		var l []row
		for _, f := range geo.Fields {
			if g := m.Air[f.Name]; f.Map == n && g != nil {
				r := row{N: f.Name, P: len(g.P), La: f.Lat, Lo: f.Lon}
				if z := geo.ZoneOf[f]; z != nil {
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
			planes = append(planes, map[string]any{"id": p.ID, "h": p.Helo, "n": traffic.PlaneName(p.ID)})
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
