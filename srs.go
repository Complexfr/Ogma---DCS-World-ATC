package main

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Ogma lit les touches radio de SRS dans ses fichiers de réglages, sans jamais
// les modifier. SRS n'a pas besoin d'être lancé.

// srsBtn est une touche décrite par SRS.
type srsBtn struct {
	Dev, Model string // nom du contrôleur, et VID/PID si Windows le connaît
	Btn        int    // numéro à partir de 1
	VK         int    // touche du clavier ou de la souris
	Hat        bool   // chapeau : pas lu par Ogma
}

// srsBind relie une touche à une radio de l'avion. Radio 0 : émission sur la
// dernière radio choisie.
type srsBind struct {
	Radio int
	Main  srsBtn
	Mod   *srsBtn
}

type srsProfile struct {
	Name      string
	SwitchPTT bool // choisir une radio fait aussi émettre
	Binds     []srsBind
}

const (
	guidKeyboard = "6f1d2b61-d5a0-11cf-bfc7-444553540000"
	guidMouse    = "6f1d2b60-d5a0-11cf-bfc7-444553540000"
)

func (b srsBtn) label() string {
	switch {
	case b.Hat:
		return b.Dev + ", chapeau (non lu)"
	case b.Dev == "":
		return keyName(PTT{Key: b.VK})
	}
	return b.Dev + ", bouton " + strconv.Itoa(b.Btn)
}

func (b srsBind) label() string {
	if b.Mod != nil {
		return b.Mod.label() + " + " + b.Main.label()
	}
	return b.Main.label()
}

// sections lit un fichier de réglages SRS.
func sections(b []byte) map[string]map[string]string {
	m, cur := map[string]map[string]string{}, map[string]string{}
	for _, l := range strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			cur = map[string]string{}
			m[l[1:len(l)-1]] = cur
		} else if k, v, ok := strings.Cut(l, "="); ok && !strings.HasPrefix(l, "#") && !strings.HasPrefix(l, ";") {
			cur[strings.ToLower(strings.TrimSpace(k))] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return m
}

func srsButton(s map[string]string) *srsBtn {
	n, err := strconv.Atoi(s["button"])
	if err != nil || n < 0 {
		return nil
	}
	switch g := strings.ToLower(strings.Trim(s["guid"], "{}")); g {
	case guidKeyboard:
		if k := dikToVK(srsScan(n)); k > 0 {
			return &srsBtn{VK: k}
		}
		return nil
	case guidMouse:
		if n > 4 {
			return nil
		}
		return &srsBtn{VK: []int{1, 2, 4, 5, 6}[n]}
	default:
		return &srsBtn{Dev: s["name"], Model: controllerModel(g), Btn: n + 1, Hat: n >= 128}
	}
}

func parseSRS(name string, b []byte) srsProfile {
	m := sections(b)
	set := m["Client Settings"]
	yes := func(k string) bool { return strings.EqualFold(set[k], "true") }
	p := srsProfile{Name: name, SwitchPTT: yes("radioswitchisptt") || yes("radioswitchispttonlywhenvalid")}
	for i := 0; i <= 10; i++ {
		k := "Switch" + strconv.Itoa(i)
		if i == 0 {
			k = "Ptt"
		}
		if x := srsButton(m[k]); x != nil {
			p.Binds = append(p.Binds, srsBind{i, *x, srsButton(m["Modifier"+k])})
		}
	}
	return p
}

// dikScan donne, dans l'ordre, les codes des touches que SRS numérote.
var dikScan = func() (l []int) {
	add := func(a, b int) {
		for ; a <= b; a++ {
			l = append(l, a)
		}
	}
	for _, r := range [][2]int{{0, 83}, {86, 88}, {100, 102}, {112, 112}, {115, 115}, {121, 121}, {123, 123}, {125, 126}, {141, 141}, {144, 151}, {153, 153}, {156, 157}, {160, 162}, {164, 164},
		{174, 174}, {176, 176}, {178, 179}, {181, 181}, {183, 184}, {197, 197}, {199, 201}, {203, 203}, {205, 205}, {207, 211}, {219, 223}, {227, 227}, {229, 237}} {
		add(r[0], r[1])
	}
	return l
}()

func srsScan(i int) int {
	if i >= len(dikScan) {
		return 0
	}
	return dikScan[i]
}

// loadSRS lit tous les profils du dossier Client de SRS, "default" en premier.
func loadSRS(dir string) []srsProfile {
	b, err := os.ReadFile(filepath.Join(dir, "global.cfg"))
	if err != nil {
		return nil
	}
	names := []string{"default"}
	l := strings.Trim(sections(b)["Client Settings"]["settingsprofiles"], "{}")
	for _, n := range strings.Split(l, ",") {
		n = strings.TrimSuffix(strings.Trim(strings.TrimSpace(n), `"`), ".cfg")
		if n != "" && n == filepath.Base(n) && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	var out []srsProfile
	for _, n := range names {
		if b, err := os.ReadFile(filepath.Join(dir, n+".cfg")); err == nil {
			out = append(out, parseSRS(n, b))
		}
	}
	return out
}

// srsStamp change dès qu'un réglage de SRS est enregistré.
func srsStamp(dir string) (t time.Time) {
	l, _ := filepath.Glob(filepath.Join(dir, "*.cfg"))
	for _, f := range l {
		if i, err := os.Stat(f); err == nil && i.ModTime().After(t) {
			t = i.ModTime()
		}
	}
	return t
}

var reNotName = regexp.MustCompile(`[^a-z0-9]`)

// profileFor choisit le profil comme le fait SRS : celui dont le nom est le
// début du nom de l'avion, sinon "default", sinon le premier qui a des touches.
func profileFor(l []srsProfile, plane string) *srsProfile {
	name := reNotName.ReplaceAllString(strings.ToLower(plane), "")
	best, size := (*srsProfile)(nil), 0
	for i := range l {
		short, _, _ := strings.Cut(strings.ToLower(l[i].Name), "_")
		n := reNotName.ReplaceAllString(short, "")
		if len(n) > size && strings.HasPrefix(name, n) && len(l[i].Binds) > 0 {
			best, size = &l[i], len(n)
		}
	}
	for i := range l {
		if best == nil && len(l[i].Binds) > 0 {
			best = &l[i]
		}
	}
	return best
}

// keyed renvoie la radio commandée par les touches enfoncées, et si elle émet.
// Comme dans SRS, une combinaison avec modificateur prime sur la touche seule.
func (p *srsProfile) keyed(down func(srsBtn) bool) (radio int, send bool) {
	radio = -1
	if p == nil {
		return
	}
	var on []srsBind
	for _, b := range p.Binds {
		if down(b.Main) && (b.Mod == nil || down(*b.Mod)) {
			on = append(on, b)
		}
	}
	for _, b := range on {
		if b.Mod == nil && slices.ContainsFunc(on, func(o srsBind) bool { return o.Mod != nil && (o.Main == b.Main || *o.Mod == b.Main) }) {
			continue
		}
		if b.Radio == 0 {
			send = true
		} else if radio < 0 {
			radio, send = b.Radio, send || p.SwitchPTT
		}
	}
	if send && radio < 0 {
		radio = 0
	}
	return
}

func (p *srsProfile) keyFor(radio int) string {
	if p != nil {
		for _, b := range p.Binds {
			if b.Radio == radio {
				return b.label()
			}
		}
	}
	return ""
}

func srsDown(b srsBtn) bool {
	switch {
	case b.Hat:
		return false
	case b.VK > 0:
		return pressed(PTT{Key: b.VK})
	}
	return joys.named(b.Dev, b.Model, b.Btn)
}

// ---- Radios de chaque avion ---------------------------------------------------

type planeRadio struct {
	Dev  int // numéro d'appareil dans DCS, 0 si illisible
	Name string
}

// planeRadios donne les radios dans l'ordre des touches de SRS. Un avion absent
// de la table utilise les radios trouvées, dans l'ordre des appareils.
var planeRadios = func() map[string][]planeRadio {
	m := map[string][]planeRadio{}
	for _, l := range strings.Split(strings.TrimSpace(`
FA-18C_hornet,FA-18E,FA-18F,EA-18G: 38 COMM 1, 39 COMM 2, 0 MIDS A, 0 MIDS B
M-2000C,M-2000D: 19 V/UHF, 20 UHF
F-16C_50,F-16D_50_NS,F-16D_52_NS,F-16D_50,F-16D_52,F-16D_Barak_40,F-16D_Barak_30,F-16I: 36 COM 1 UHF, 38 COM 2 VHF
F-15ESE: 7 UHF 1, 8 UHF 2
F-14B,F-14A-135-GR,F-14A-135-GR-Early,F-14A-95-GR,F-14BU: 3 UHF ARC-159, 4 V/UHF ARC-182
F-4E-45MC: 3 UHF ARC-164
A-10C: 55 VHF AM, 54 UHF, 56 VHF FM
A-10C_2: 55 V/UHF ARC-210, 54 UHF, 56 VHF FM
AV8BNA: 2 COMM 1, 3 COMM 2
JF-17: 25 COMM 1, 26 COMM 2
Mirage-F1CE,Mirage-F1EE,Mirage-F1BE: 6 V/UHF, 8 UHF
AJS37: 30 FR 22, 31 FR 24
C-101CC,C-101EB: 11 UHF, 10 VHF
F-5E-3: 23 UHF
F-86F Sabre: 26 UHF
F-100D: 4 UHF
F-104G: 6 UHF, 7 UHF 2
A-4E-C: 5 UHF
T-45: 1 COMM 1, 2 COMM 2
Hawk: 0 UHF, 7 VHF
L-39C,L-39ZA: 19 R-832M
MiG-15bis: 30 RSI-6K
MiG-19P: 17 RSIU-4V
MiG-21Bis: 22 R-832
MiG-29 Fulcrum: 51 R-862
Ka-50,Ka-50_3: 48 R-800, 49 R-828
Mi-8MT: 38 R-863, 37 JADRO, 39 R-828
Mi-24P: 49 R-863, 51 JADRO, 50 R-828, 52 R-852
UH-1H: 23 VHF FM, 22 UHF, 20 VHF AM
UH-60L,UH-60L_DAP,MH-60R: 6 FM 1, 5 UHF, 8 VHF, 10 FM 2
AH-64D_BLK_II: 58 VHF, 57 UHF, 59 FM 1, 60 FM 2, 61 HF
OH58D: 29 FM 1, 30 UHF, 31 VHF, 32 FM 2
OH-6A: 15 Radio 1, 14 Radio 2
CH-47Fbl1: 52 FM 1, 50 UHF, 51 VHF, 53 HF
SA342M,SA342L,SA342Mistral,SA342Minigun: 0 VHF AM, 30 UHF, 27 FM
C-130J-30: 7 UHF 1, 9 UHF 2, 6 VHF 1, 8 VHF 2, 10 HF 1, 11 HF 2
Bf-109K-4: 14 FuG 16
FW-190D9,FW-190A8: 15 FuG 16
SpitfireLFMkIX,SpitfireLFMkIXCW: 15 VHF
MosquitoFBMkVI: 24 VHF, 27 R1155, 26 T1154
P-47D-30,P-47D-30bl1,P-47D-40: 23 VHF
P-51D,P-51D-30-NA,TF-51D: 24 VHF
La-7: 8 HF
Yak-52: 27 VHF
Christen Eagle II: 5 VHF
SK-60: 6 VHF
`), "\n") {
		names, list, _ := strings.Cut(l, ": ")
		var r []planeRadio
		for _, x := range strings.Split(list, ", ") {
			id, n, _ := strings.Cut(x, " ")
			d, _ := strconv.Atoi(id)
			r = append(r, planeRadio{d, n})
		}
		for _, n := range strings.Split(names, ",") {
			m[n] = r
		}
	}
	return m
}()

type cockpitRadio struct {
	Name string
	Dev  int // numéro d'appareil dans DCS
	MHz  float64
	On   bool
	None bool // absente ou illisible
}

// cockpitRadios range les radios reçues de DCS : [appareil, Hz, marche], ou
// [Hz, marche] avec la liaison des versions précédentes.
func cockpitRadios(plane string, l [][]float64) (out []cockpitRadio) {
	type got struct {
		id, hz float64
		on     bool
	}
	var g []got
	for _, r := range l {
		switch len(r) {
		case 2:
			g = append(g, got{0, r[0], r[1] > 0})
		case 3:
			g = append(g, got{r[0], r[1], r[2] > 0})
		}
	}
	found := false
	for _, s := range planeRadios[plane] {
		i := slices.IndexFunc(g, func(x got) bool { return s.Dev > 0 && int(x.id) == s.Dev })
		if i < 0 {
			out = append(out, cockpitRadio{Name: s.Name, Dev: s.Dev, None: true})
			continue
		}
		found = true
		out = append(out, cockpitRadio{Name: s.Name, Dev: s.Dev, MHz: g[i].hz / 1e6, On: g[i].on})
	}
	if found {
		return out
	}
	out = nil
	for i, x := range g {
		out = append(out, cockpitRadio{Name: "Radio " + strconv.Itoa(i+1), Dev: int(x.id), MHz: x.hz / 1e6, On: x.on})
	}
	return out
}

// srsState est l'état que SRS envoie aux panneaux de contrôle de ce PC quand il
// est connecté à un serveur.
type srsState struct {
	RadioInfo struct {
		IFF *struct {
			Control int // 2 : transpondeur absent
			Status  int // 0 éteint, 1 marche, 2 ident
			Mode1   int
			Mode3   int
			Mode4   bool
		}
		Unit   string
		Radios []struct {
			Name       string
			Freq       float64
			Modulation int
		}
	}
}

// radios donne les radios dans l'ordre des touches ; la première est l'interphone.
func (s srsState) radios() (out []cockpitRadio) {
	for i, r := range s.RadioInfo.Radios {
		if i == 0 {
			continue
		}
		name := r.Name
		if name == "" {
			name = "Radio " + strconv.Itoa(i)
		}
		// 2 interphone, 3 désactivée, 5 satellite, 6 MIDS
		none := r.Modulation == 2 || r.Modulation == 3 || r.Modulation == 5 || r.Modulation == 6
		out = append(out, cockpitRadio{Name: name, MHz: r.Freq / 1e6, On: !none && r.Freq > 1e6, None: none})
	}
	for len(out) > 0 && out[len(out)-1].None {
		out = out[:len(out)-1]
	}
	return out
}

// watchSRSState écoute SRS seulement quand DCS ne donne pas les radios, pour
// laisser le port aux autres programmes le reste du temps.
func (a *App) watchSRSState() {
	b := make([]byte, 65536)
	for ; ; time.Sleep(time.Second) {
		a.mu.Lock()
		need, port := a.needSRS() || a.needXP(), a.srsPort
		a.mu.Unlock()
		if !need {
			continue
		}
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err != nil {
			time.Sleep(10 * time.Second)
			continue
		}
		for {
			a.mu.Lock()
			need = (a.needSRS() || a.needXP()) && port == a.srsPort
			a.mu.Unlock()
			if !need {
				break
			}
			c.SetReadDeadline(time.Now().Add(time.Second))
			n, _, err := c.ReadFromUDP(b)
			var s srsState
			if err != nil || json.Unmarshal(b[:n], &s) != nil {
				continue
			}
			if x := s.RadioInfo.IFF; x != nil && x.Control != 2 {
				a.mu.Lock()
				if a.cfg.Source == "dcs" {
					code := x.Mode3
					if x.Status == 0 {
						code = -1
					}
					a.e.SetXP(code, x.Status == 2)
					a.e.SetModes(x.Mode1, x.Mode4)
				}
				a.mu.Unlock()
			}
			if l := s.radios(); len(l) > 0 {
				a.mu.Lock()
				if a.needSRS() {
					a.radios, a.radiosAt, a.radioSrc = l, time.Now(), "SRS"
				}
				a.mu.Unlock()
			}
		}
		c.Close()
	}
}

// needSRS : en vol dans DCS, sans radio lue dans le cockpit (verrou tenu).
func (a *App) needSRS() bool {
	return a.cfg.Source == "dcs" && time.Since(a.lastOwn) < 5*time.Second && time.Since(a.luaRadios) > 3*time.Second
}

// needXP : l'ATC attend un code ou un ident (verrou tenu). Le port n'est pris
// que pendant cette attente, pour ne pas gêner les autres panneaux.
func (a *App) needXP() bool {
	return a.cfg.Source == "dcs" && time.Since(a.lastOwn) < 5*time.Second && (a.e.WantXP() || a.follower() && time.Since(a.sh.grp.wantXP) < 4*time.Second)
}

// srsPortIn lit le port des panneaux dans les réglages de SRS.
func srsPortIn(dir string) int {
	b, _ := os.ReadFile(filepath.Join(dir, "global.cfg"))
	if n, err := strconv.Atoi(sections(b)["Network Settings"]["outgoingdcsudpother"]); err == nil && n > 1023 && n < 65536 {
		return n
	}
	return 7082
}

// radioState dit d'où viennent les radios, ou pourquoi elles manquent (verrou tenu).
func (a *App) radioState() (source, why string) {
	switch {
	case a.cfg.Source != "dcs":
		return "", "Phraseology training : pas de radio à lire, toutes les positions t'entendent."
	case a.cockpit() && a.radioSrc == "SRS":
		return "SRS", ""
	case a.cockpit():
		return "cockpit de DCS", ""
	case time.Since(a.lastOwn) > 5*time.Second:
		return "", "DCS n'envoie pas ton avion. Entre dans l'avion et enlève la pause."
	case a.linkV == 0:
		return "", "La mission a été lancée avant la mise à jour d'Ogma. Relance la mission une fois pour lire tes radios."
	case a.devices > 0:
		return "", "L'avion a des radios, mais aucune ne donne de fréquence. Allume le courant de bord."
	}
	return "", "Cet avion ne donne pas ses radios (c'est le cas des avions simplifiés). Connecte SRS à un serveur : Ogma y lira tes fréquences."
}

// planeName écrit le type d'avion comme on le lit.
func planeName(t string) string {
	n, ok := map[string]string{"FA-18C_hornet": "F/A-18C Hornet", "M-2000C": "Mirage 2000C", "F-16C_50": "F-16C Viper", "F-15ESE": "F-15E Strike Eagle", "AV8BNA": "AV-8B Harrier", "A-10C_2": "A-10C II",
		"F-14B": "F-14B Tomcat", "F-4E-45MC": "F-4E Phantom II", "AH-64D_BLK_II": "AH-64D Apache", "CH-47Fbl1": "CH-47F Chinook", "Mi-24P": "Mi-24P Hind", "MiG-21Bis": "MiG-21bis", "AJS37": "AJS 37 Viggen", "OH58D": "OH-58D Kiowa"}[t]
	if !ok {
		return strings.ReplaceAll(t, "_", " ")
	}
	return n
}
