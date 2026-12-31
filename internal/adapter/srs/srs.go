package srs

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ogma/internal/adapter/desktop"
)

// Ogma reads the SRS radio keys from its settings files, without ever changing
// them. SRS does not need to be running.

// srsBtn is a key as described by SRS.
type srsBtn struct {
	Dev, Model string // controller name, plus VID/PID if Windows knows it
	Btn        int    // number, starting at 1
	VK         int    // keyboard key or mouse button
	Hat        bool   // hat: not read by Ogma
}

// srsBind ties a key to a radio of the aircraft. Radio 0: transmit on the last
// selected radio.
type srsBind struct {
	Radio int
	Main  srsBtn
	Mod   *srsBtn
}

type Profile struct {
	Name      string
	SwitchPTT bool // selecting a radio also transmits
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
		return desktop.KeyName(desktop.PTT{Key: b.VK})
	}
	return b.Dev + ", bouton " + strconv.Itoa(b.Btn)
}

func (b srsBind) Label() string {
	if b.Mod != nil {
		return b.Mod.label() + " + " + b.Main.label()
	}
	return b.Main.label()
}

// sections reads an SRS settings file.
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
		if k := desktop.DikToVK(srsScan(n)); k > 0 {
			return &srsBtn{VK: k}
		}
		return nil
	case guidMouse:
		if n > 4 {
			return nil
		}
		return &srsBtn{VK: []int{1, 2, 4, 5, 6}[n]}
	default:
		return &srsBtn{Dev: s["name"], Model: desktop.ControllerModel(g), Btn: n + 1, Hat: n >= 128}
	}
}

func parseSRS(name string, b []byte) Profile {
	m := sections(b)
	set := m["Client Settings"]
	yes := func(k string) bool { return strings.EqualFold(set[k], "true") }
	p := Profile{Name: name, SwitchPTT: yes("radioswitchisptt") || yes("radioswitchispttonlywhenvalid")}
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

// dikScan gives, in order, the codes of the keys that SRS numbers.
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

// Load reads all the profiles in the SRS Client folder, "default" first.
func Load(dir string) []Profile {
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
	var out []Profile
	for _, n := range names {
		if b, err := os.ReadFile(filepath.Join(dir, n+".cfg")); err == nil {
			out = append(out, parseSRS(n, b))
		}
	}
	return out
}

// Stamp changes as soon as an SRS setting is saved.
func Stamp(dir string) (t time.Time) {
	l, _ := filepath.Glob(filepath.Join(dir, "*.cfg"))
	for _, f := range l {
		if i, err := os.Stat(f); err == nil && i.ModTime().After(t) {
			t = i.ModTime()
		}
	}
	return t
}

var reNotName = regexp.MustCompile(`[^a-z0-9]`)

// ProfileFor picks the profile the way SRS does: the one whose name is the start
// of the aircraft name, else "default", else the first one that has keys.
func ProfileFor(l []Profile, plane string) *Profile {
	name := reNotName.ReplaceAllString(strings.ToLower(plane), "")
	best, size := (*Profile)(nil), 0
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

// Keyed returns the radio selected by the keys held down, and whether it
// transmits. As in SRS, a combination with a modifier takes precedence over the
// key alone.
func (p *Profile) Keyed(down func(srsBtn) bool) (radio int, send bool) {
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

func (p *Profile) KeyFor(radio int) string {
	if p != nil {
		for _, b := range p.Binds {
			if b.Radio == radio {
				return b.Label()
			}
		}
	}
	return ""
}

func Down(b srsBtn) bool {
	switch {
	case b.Hat:
		return false
	case b.VK > 0:
		return desktop.Pressed(desktop.PTT{Key: b.VK})
	}
	return desktop.Joys.Named(b.Dev, b.Model, b.Btn)
}

// ---- Radios of each aircraft --------------------------------------------------

type planeRadio struct {
	Dev  int // device number in DCS, 0 if unreadable
	Name string
}

// PlaneRadios gives the radios in the order of the SRS keys. An aircraft missing
// from the table uses the radios found, in device order.
var PlaneRadios = func() map[string][]planeRadio {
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

type CockpitRadio struct {
	Name string
	Dev  int // device number in DCS
	MHz  float64
	On   bool
	None bool // missing or unreadable
}

// CockpitRadios sorts the radios received from DCS: [device, Hz, on], or [Hz, on]
// with the link of earlier versions.
func CockpitRadios(plane string, l [][]float64) (out []CockpitRadio) {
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
	for _, s := range PlaneRadios[plane] {
		i := slices.IndexFunc(g, func(x got) bool { return s.Dev > 0 && int(x.id) == s.Dev })
		if i < 0 {
			out = append(out, CockpitRadio{Name: s.Name, Dev: s.Dev, None: true})
			continue
		}
		found = true
		out = append(out, CockpitRadio{Name: s.Name, Dev: s.Dev, MHz: g[i].hz / 1e6, On: g[i].on})
	}
	if found {
		return out
	}
	out = nil
	for i, x := range g {
		out = append(out, CockpitRadio{Name: "Radio " + strconv.Itoa(i+1), Dev: int(x.id), MHz: x.hz / 1e6, On: x.on})
	}
	return out
}

// State is the state SRS sends to the control panels on this PC when it is
// connected to a server.
type State struct {
	RadioInfo struct {
		IFF *struct {
			Control int // 2: no transponder
			Status  int // 0 off, 1 on, 2 ident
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

// CockpitRadios gives the radios in key order; the first one is the intercom.
func (s State) CockpitRadios() (out []CockpitRadio) {
	for i, r := range s.RadioInfo.Radios {
		if i == 0 {
			continue
		}
		name := r.Name
		if name == "" {
			name = "Radio " + strconv.Itoa(i)
		}
		// 2 intercom, 3 disabled, 5 satellite, 6 MIDS
		none := r.Modulation == 2 || r.Modulation == 3 || r.Modulation == 5 || r.Modulation == 6
		out = append(out, CockpitRadio{Name: name, MHz: r.Freq / 1e6, On: !none && r.Freq > 1e6, None: none})
	}
	for len(out) > 0 && out[len(out)-1].None {
		out = out[:len(out)-1]
	}
	return out
}

// PortIn reads the panel port from the SRS settings.
func PortIn(dir string) int {
	b, _ := os.ReadFile(filepath.Join(dir, "global.cfg"))
	if n, err := strconv.Atoi(sections(b)["Network Settings"]["outgoingdcsudpother"]); err == nil && n > 1023 && n < 65536 {
		return n
	}
	return 7082
}
