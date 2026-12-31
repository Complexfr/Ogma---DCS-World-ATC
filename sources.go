package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// ---- Export.lua -----------------------------------------------------------

//go:embed assets/OgmaExport.lua
var exportLua []byte

const (
	markBegin = "-- >>> Ogma (ne pas modifier)"
	markEnd   = "-- <<< Ogma"
	hookLine  = `pcall(function() local l = require("lfs"); dofile(l.writedir() .. [[Scripts\Ogma\OgmaExport.lua]]) end)`
)

// savedGames est remplacé par les essais, qui ne doivent pas toucher aux vrais profils.
var savedGames = savedGamesDirs

// dcsProfiles cherche les profils DCS de l'utilisateur.
func dcsProfiles() []string {
	var l []string
	for _, base := range savedGames() {
		m, _ := filepath.Glob(filepath.Join(base, "DCS*"))
		for _, d := range m {
			if st, err := os.Stat(filepath.Join(d, "Config")); err == nil && st.IsDir() {
				l = append(l, d)
			}
		}
	}
	return l
}

func stripHook(s string) string {
	for {
		i := strings.Index(s, markBegin)
		if i < 0 {
			return s
		}
		j := strings.Index(s[i:], markEnd)
		if j < 0 {
			return s // marque de fin absente : ne rien supprimer à l'aveugle
		}
		j += i + len(markEnd)
		for j < len(s) && (s[j] == '\r' || s[j] == '\n') {
			j++
		}
		s = s[:i] + s[j:]
	}
}

func hookInstalled(profile string) bool {
	b, err := os.ReadFile(filepath.Join(profile, "Scripts", "Export.lua"))
	if err != nil || !strings.Contains(string(b), markBegin) {
		return false
	}
	cur, err := os.ReadFile(filepath.Join(profile, "Scripts", "Ogma", "OgmaExport.lua"))
	return err == nil && string(cur) == string(exportLua)
}

// installHook ajoute la ligne d'Ogma à la fin de l'Export.lua existant.
func installHook(profile string) error {
	dir := filepath.Join(profile, "Scripts")
	if err := os.MkdirAll(filepath.Join(dir, "Ogma"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "Ogma", "OgmaExport.lua"), exportLua, 0o644); err != nil {
		return err
	}
	if err := installOverlay(profile); err != nil {
		return err
	}
	f := filepath.Join(dir, "Export.lua")
	old, err := os.ReadFile(f)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil {
		// Sauvegarde de l'original, une seule fois.
		bak := f + ".avant-ogma"
		if _, e := os.Stat(bak); errors.Is(e, os.ErrNotExist) {
			if e := os.WriteFile(bak, old, 0o644); e != nil {
				return e
			}
		}
	}
	s := stripHook(string(old))
	if strings.Contains(s, markBegin) {
		return errors.New("Export.lua contient un bloc Ogma incomplet : retire-le à la main")
	}
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\r\n"
	}
	s += markBegin + "\r\n" + hookLine + "\r\n" + markEnd + "\r\n"
	return replaceFile(f, []byte(s))
}

// refreshHooks met à jour le script d'Ogma là où la liaison est déjà installée.
// L'Export.lua de l'utilisateur n'est pas touché.
func refreshHooks(start bool) {
	for _, d := range dcsProfiles() {
		b, err := os.ReadFile(filepath.Join(d, "Scripts", "Export.lua"))
		if err != nil || !strings.Contains(string(b), markBegin) {
			continue
		}
		installOverlay(d)
		writeStart(d, start)
		if hookInstalled(d) {
			continue
		}
		f := filepath.Join(d, "Scripts", "Ogma", "OgmaExport.lua")
		if _, err := os.Stat(f); err == nil {
			replaceFile(f, exportLua)
		}
	}
}

func uninstallHook(profile string) error {
	f := filepath.Join(profile, "Scripts", "Export.lua")
	b, err := os.ReadFile(f)
	if err == nil {
		s := stripHook(string(b))
		if strings.Contains(s, markBegin) {
			return errors.New("Export.lua contient un bloc Ogma incomplet : retire-le à la main")
		}
		if strings.TrimSpace(s) == "" {
			err = os.Remove(f)
		} else {
			err = replaceFile(f, []byte(s))
		}
		if err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	uninstallOverlay(profile)
	os.Remove(filepath.Join(profile, "Scripts", "Ogma", "OgmaExport.lua"))
	removeBoards(profile, nil)
	os.Remove(authBoardPath(profile))
	os.Remove(filepath.Join(profile, "Scripts", "Ogma")) // seulement s'il est vide
	return nil
}

func replaceFile(f string, b []byte) error {
	tmp := f + ".ogma-tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, f)
}

// ---- Réception UDP ---------------------------------------------------------

type exportMsg struct {
	K, ID, Type, Pilot string
	Text               string // message du chat du jeu
	Lat, Lon, Alt, AGL float64
	Gear, Bank         *float64
	MmHg               float64
	WN, WE             *float64
	Side               string
	X, Y               float64 // place de la fenêtre d'Ogma dans DCS
	TOD                float64 // heure de la mission, en secondes
	Own, OK            *bool
	Obj, MP, Host      *bool // droits d'export, partie multijoueur, partie hébergée ici
	L                  [][]any
	R                  *[][]float64 // radios du cockpit : appareil, fréquence en Hz, allumée ou non
	V                  int          // version de la liaison
	RN                 int          // appareils radio sans fréquence exploitable

	// Météo de la mission (OgmaHook.lua).
	Dyn               bool     // météo dynamique : nuages, visibilité et vent au sol inconnus
	T, Dens           *float64 // température, densité des nuages de 0 à 10
	Vis, Base         float64  // mètres
	Preset            string
	Prec              int
	Fog, FogTop, Dust float64

	// Canaux préréglés d'un avion de la mission (OgmaHook.lua).
	Ch        [][]float64
	Av        []float64 // fréquences des autres vols et navires
	Dtc, File string
	Who       []string // autres joueurs du même avion

	// Zone de la mission (OgmaHook.lua) : numéro, contour, ou rayon en mètres.
	N      int
	End    bool
	Radius float64
	Pts    [][2]float64
}

func listenExport(handle func(exportMsg)) (io.Closer, error) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 47811})
	if err != nil {
		return nil, err
	}
	go func() {
		b := make([]byte, 65536)
		for {
			n, _, err := c.ReadFromUDP(b)
			if errors.Is(err, net.ErrClosed) {
				return
			}
			if err != nil {
				time.Sleep(200 * time.Millisecond)
				continue
			}
			var m exportMsg
			if json.Unmarshal(b[:n], &m) == nil {
				handle(m)
			}
		}
	}()
	return c, nil
}

func (m exportMsg) objects() (l, ships []Obs) {
	for _, r := range m.L {
		if len(r) < 6 {
			continue
		}
		s := func(i int) string { v, _ := r[i].(string); return v }
		f := func(i int) float64 { v, _ := r[i].(float64); return v }
		o := Obs{ID: "x" + s(0), Type: s(1), Pilot: s(2), Lat: f(3), Lon: f(4), AltM: f(5), AGLm: -1}
		if len(r) >= 9 {
			o.Side, o.Hdg = s(6), f(8)
			if o.Land = f(7) == 2; o.Land || f(7) == 3 {
				ships = append(ships, o)
				continue
			}
		}
		l = append(l, o)
	}
	return
}

// ---- Tacview temps réel -----------------------------------------------------

func crc64we(b []byte) uint64 {
	c := ^uint64(0)
	for _, x := range b {
		c ^= uint64(x) << 56
		for i := 0; i < 8; i++ {
			if c>>63 == 1 {
				c = c<<1 ^ 0x42f0e1eba9ea3693
			} else {
				c <<= 1
			}
		}
	}
	return ^c
}

func tacviewHash(pw string) string {
	if pw == "" {
		return "0"
	}
	var b []byte
	for _, u := range utf16.Encode([]rune(pw)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return fmt.Sprintf("%x", crc64we(b))
}

type tacObj struct {
	lon, lat, alt     float64
	agl               float64 // -1 si inconnue
	typ, name, pilot  string
	side              string
	hdg               float64
	haveLon, haveLat  bool
	haveAlt, reported bool
}

// acmi décode le flux texte ACMI 2.x.
type acmi struct {
	refLon, refLat float64
	delay          float64 // retard de diffusion en secondes, 10 min par défaut en multijoueur
	author         string  // joueur dont le DCS produit le flux
	objs           map[string]*tacObj
}

func splitProps(s string) []string {
	var l []string
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])
		case s[i] == ',':
			l = append(l, b.String())
			b.Reset()
		default:
			b.WriteByte(s[i])
		}
	}
	return append(l, b.String())
}

func (a *acmi) line(s string) {
	if a.objs == nil {
		a.objs = map[string]*tacObj{}
	}
	if s == "" || s[0] == '#' || strings.HasPrefix(s, "//") {
		return
	}
	if s[0] == '-' {
		delete(a.objs, s[1:])
		return
	}
	p := splitProps(s)
	if len(p) < 2 {
		return
	}
	if p[0] == "0" {
		for _, x := range p[1:] {
			k, v, _ := strings.Cut(x, "=")
			f, _ := strconv.ParseFloat(v, 64)
			switch k {
			case "ReferenceLongitude":
				a.refLon = f
			case "ReferenceLatitude":
				a.refLat = f
			case "PlaybackDelay":
				a.delay = f
			case "Author":
				a.author = v
			}
		}
		return
	}
	o := a.objs[p[0]]
	if o == nil {
		o = &tacObj{agl: -1}
		a.objs[p[0]] = o
	}
	for _, x := range p[1:] {
		k, v, ok := strings.Cut(x, "=")
		if !ok {
			continue
		}
		switch k {
		case "T":
			t := strings.Split(v, "|")
			set := func(i int, dst *float64, have *bool, off float64) {
				if i < len(t) && t[i] != "" {
					if f, err := strconv.ParseFloat(t[i], 64); err == nil {
						*dst, *have = f+off, true
					}
				}
			}
			set(0, &o.lon, &o.haveLon, a.refLon)
			set(1, &o.lat, &o.haveLat, a.refLat)
			set(2, &o.alt, &o.haveAlt, 0)
		case "AGL":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				o.agl = f
			}
		case "Type":
			o.typ = v
		case "Name":
			o.name = v
		case "Coalition":
			o.side = v
		case "Heading":
			o.hdg, _ = strconv.ParseFloat(v, 64)
		case "Pilot":
			o.pilot = v
		}
	}
}

func (a *acmi) objects() (l, ships []Obs) {
	for id, o := range a.objs {
		if !o.haveLon || !o.haveLat || !o.haveAlt {
			continue
		}
		x := Obs{ID: "t" + id, Type: o.name, Pilot: o.pilot, Lat: o.lat, Lon: o.lon, AltM: o.alt, AGLm: o.agl, Side: o.side, Hdg: o.hdg}
		switch k := strings.Split(o.typ, "+"); {
		case slices.Contains(k, "Air"):
			l = append(l, x)
		case slices.Contains(k, "Ground") && !slices.Contains(k, "Static"):
			x.Land = true
			ships = append(ships, x)
		case slices.Contains(k, "Sea"):
			ships = append(ships, x)
		}
	}
	return
}

// localTacview : le Tacview installé dans le DCS de ce PC, essayé d'office.
const localTacview = "127.0.0.1:42674"

var (
	errTacOffline = errors.New("serveur injoignable")
	errTacDelay   = errors.New("positions diffusées en retard par Tacview, inutilisables")
)

// runTacview reste connecté jusqu'à la fermeture de stop.
func runTacview(addr, pw string, stop <-chan struct{}, emit func(l, ships []Obs, author string), status func(string)) {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, "42674")
	}
	wait := 3 * time.Second
	for {
		t0 := time.Now()
		err := tacviewSession(addr, pw, stop, emit, status)
		select {
		case <-stop:
			return
		default:
		}
		status("déconnecté : " + err.Error())
		if time.Since(t0) > time.Minute {
			wait = 3 * time.Second
		}
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
		if wait = min(wait*2, time.Minute); addr == localTacview && err == errTacOffline {
			wait = 3 * time.Second // DCS pas encore en mission
		}
	}
}

func tacviewSession(addr, pw string, stop <-chan struct{}, emit func(l, ships []Obs, author string), status func(string)) error {
	status("connexion…")
	c, err := net.DialTimeout("tcp", addr, 8*time.Second)
	if err != nil {
		return errTacOffline
	}
	defer c.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-stop:
			c.Close()
		case <-done:
		}
	}()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReaderSize(c, 1<<16)
	hello, err := r.ReadString(0)
	if err != nil || !strings.HasPrefix(hello, "XtraLib.Stream.0\nTacview.RealTimeTelemetry.0") {
		return errors.New("ce n'est pas un serveur Tacview temps réel")
	}
	if _, err := io.WriteString(c, "XtraLib.Stream.0\nTacview.RealTimeTelemetry.0\nOgma\n"+tacviewHash(pw)+"\x00"); err != nil {
		return err
	}
	var a acmi
	last, first := time.Now(), true
	cont := ""
	for {
		c.SetReadDeadline(time.Now().Add(30 * time.Second))
		s, err := r.ReadString('\n')
		if err != nil {
			if first {
				return errors.New("connexion refusée, vérifie le mot de passe")
			}
			return errors.New("flux interrompu")
		}
		if first {
			first = false
			status("connecté")
		}
		s = cont + strings.TrimRight(s, "\r\n")
		cont = ""
		if strings.HasSuffix(s, "\\") && len(s) < 1<<16 { // valeur sur plusieurs lignes
			cont = s[:len(s)-1] + " "
			continue
		}
		a.line(strings.TrimPrefix(s, "\ufeff"))
		if a.delay > 0 {
			return errTacDelay
		}
		if time.Since(last) > 900*time.Millisecond {
			last = time.Now()
			l, ships := a.objects()
			emit(l, ships, a.author)
		}
	}
}

func windFrom(north, east float64) (dir, kts float64) {
	return norm360(math.Atan2(-east, -north) / rad), math.Hypot(north, east) / kt
}
