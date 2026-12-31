package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Rapport : un seul fichier à envoyer, avec les défauts signalés et ce qu'il
// faut pour les comprendre. Il ne contient ni nom, ni adresse, ni code, ni son.

const reportFlights = 5

var (
	rePath  = regexp.MustCompile(`(?i)[a-z]:[\\/][^"\n,;]*|\\\\[^\s"]+|/(?:home|users)/[^\s"]+`)
	reIP    = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}(?::\d+)?\b|\b(?:[0-9a-fA-F]{1,4}:){3,7}[0-9a-fA-F]{0,4}\b`)
	reEmail = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)
	reHost  = regexp.MustCompile(`(?i)\bhttps?://\S+`)

	// Seules ces lignes du journal sont reprises : les autres peuvent citer quelqu'un.
	logKept = []string{"Ogma ", "UDP :", "config :", "modèles :", "carte :", "Presets :", "Météo de la mission", "Tacview :", "non reçu :", "version.json :", "recherche de mise à jour :", "mise à jour :", "joystick :", "écoute des joysticks", "contrôleur :", "icône", "nouveautés :", "scores :", "rejeu des vols :"}
)

// scrubber remplace tout ce qui désigne quelqu'un.
type scrubber struct{ re *regexp.Regexp }

// newScrubber connaît les noms du joueur, de son PC et des autres (verrou tenu).
func (a *App) newScrubber(more []string) scrubber {
	home, _ := os.UserHomeDir()
	host, _ := os.Hostname()
	l := []string{a.player, a.cfg.Pilot, radioName(a.player), radioName(a.cfg.Pilot), host, a.cfg.GroupCode, a.cfg.PhoneKey}
	l = append(l, more...)
	if home != "" {
		l = append(l, filepath.Base(home))
	}
	if a.e.Tr.Own != nil {
		l = append(l, a.e.Tr.Own.Pilot)
	}
	for _, t := range a.e.Tr.Others {
		l = append(l, t.Pilot, radioName(t.Pilot))
	}
	l = append(l, a.aboard...)
	if a.sh != nil {
		for _, x := range a.sh.seats {
			for _, p := range x.all() {
				l = append(l, p.Name, radioName(p.Name))
			}
		}
	}
	// L'indicatif sert à comprendre la radio : on ne l'enlève que s'il est le pseudo.
	seen, alt := map[string]bool{}, []string{}
	for _, x := range l {
		if x = strings.TrimSpace(x); len([]rune(x)) < 3 || seen[strings.ToLower(x)] || strings.EqualFold(x, "root") {
			continue
		}
		seen[strings.ToLower(x)] = true
		alt = append(alt, regexp.QuoteMeta(x))
	}
	if len(alt) == 0 {
		return scrubber{}
	}
	sort.Slice(alt, func(i, j int) bool { return len(alt[i]) > len(alt[j]) })
	return scrubber{regexp.MustCompile(`(?i)` + strings.Join(alt, "|"))}
}

func (s scrubber) clean(t string) string {
	t = reHost.ReplaceAllString(t, "[adresse]")
	t = rePath.ReplaceAllString(t, "[dossier]")
	t = reEmail.ReplaceAllString(t, "[adresse]")
	t = reIP.ReplaceAllString(t, "[adresse]")
	if s.re != nil {
		t = s.re.ReplaceAllString(t, "[nom]")
	}
	return t
}

// reportSettings ne garde que les réglages qui changent le travail de l'ATC.
func (a *App) reportSettings() map[string]any {
	c := a.cfg
	return map[string]any{"mode": a.modeName(), "source": c.Source, "écoute": c.Model, "voix prêtes": a.voiceOK, "langue de l'ATC": c.Lang, "langue de la fenêtre": a.uiLang(), "copilote": c.Copilot, "fréquences respectées": c.RealFreq, "touches de SRS": c.SrsKeys, "portée": c.Range, "terrain choisi": c.Field, "piste choisie": c.Runway, "presets": c.Presets, "erreurs du contrôleur": c.Slips, "relève": c.Relief, "missions": c.Missions, "zones": c.Areas, "avions IA": c.AIOrders, "codes militaires": c.Auth.On, "pression": c.Press, "réglé sur la voix": c.Tune != (Tune{}), "sous-titres": !c.SubsOff}
}

func or(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

type report struct {
	text  string
	files map[string][]byte
}

// makeReport rassemble tout (verrou pris ici).
func (a *App) makeReport() report {
	a.mu.Lock()
	a.saveFlight()
	a.recSave()
	a.mu.Unlock()
	recs, known := map[string][]recEvent{}, []string{} // pseudos lus lors des vols enregistrés
	files0, _ := filepath.Glob(filepath.Join(flightDir(a.dir), "*.enreg"))
	for _, f := range files0 {
		ev, _ := readRec(f)
		recs[strings.TrimSuffix(filepath.Base(f), ".enreg")] = ev
		for _, x := range ev {
			if x.Env != nil && len(x.Env.Names) > 1 {
				known = append(known, x.Env.Names[1:]...)
			}
		}
	}
	a.mu.Lock()
	s := a.newScrubber(known)
	list := slices.Clone(a.defects)
	set := a.reportSettings()
	plane, link := planeName(a.plane), a.linkV
	_, dcs, _ := a.dcsState()
	field, m := a.e.F.Name, a.e.F.Map
	a.mu.Unlock()

	files := map[string][]byte{}
	add := func(name string, v any) {
		b, _ := json.MarshalIndent(v, "", " ")
		files[name] = []byte(s.clean(string(b)))
	}
	var t strings.Builder
	p := func(f string, x ...any) { fmt.Fprintf(&t, f+"\n", x...) }
	p("Rapport d'Ogma %s, %s", version, time.Now().Format("02/01/2006 15:04"))
	p("Contenu : défauts signalés, derniers vols, phrases non comprises, dernier plantage, réglages utiles.")
	p("Retiré : noms, pseudos, adresses, codes, dossiers. Aucun enregistrement de voix.")
	p("Ce que tu as dit à la radio y est, en texte.")
	p("")
	p("DCS : %s. Avion : %s. Liaison : %d. Terrain : %s (%s).", dcs, or(plane, "inconnu"), link, field, m)
	p("")
	p("RÉGLAGES")
	keys := []string{}
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		p("  %s : %v", k, set[k])
	}
	since := time.Now().AddDate(0, 0, -30).Format("2006-01-02 15:04:05")
	list = slices.DeleteFunc(list, func(d defect) bool { return d.At < since })
	p("")
	p("DÉFAUTS SIGNALÉS : %d", len(list))
	want := map[string]bool{}
	for i := len(list) - 1; i >= 0; i-- {
		d := list[i]
		if d.Flight != "" && len(want) < reportFlights {
			want[d.Flight] = true
		}
		p("")
		p("  %s, version %s, %s", d.At, d.Version, d.Mode)
		if d.Text != "" {
			p("  Remarque : %s", d.Text)
		}
		p("  %s, %s, phase %s, station %s, fréquences %s", or(d.Plane, "avion inconnu"), or(d.Place, d.Field), or(d.Phase, "inconnue"), or(d.Station, "aucune"), or(mhz(d.Tuned), "inconnues"))
		p("  %d ft, %d kt, route %03d, piste %s, vent %s, QNH %d", d.AltFt, d.GS, d.Hdg, or(d.Runway, "?"), or(d.Wind, "inconnu"), d.QNH)
		for _, x := range d.Near {
			p("  Autour : %s", x)
		}
		for _, x := range d.Lines {
			lost := ""
			if x.Lost != "" {
				lost = " [non reçu : " + x.Lost + "]"
			}
			p("    %s %-4s %s%s", x.Time, x.Who, x.Text, lost)
		}
	}
	if len(list) > 0 {
		add("defauts.json", list)
	}

	l, _ := filepath.Glob(filepath.Join(flightDir(a.dir), "*.json"))
	sort.Sort(sort.Reverse(sort.StringSlice(l)))
	for _, f := range l { // le dernier vol, puis ceux des défauts signalés
		if len(want) == 0 {
			want[strings.TrimSuffix(filepath.Base(f), ".json")] = true
		}
	}
	for _, f := range l {
		id := strings.TrimSuffix(filepath.Base(f), ".json")
		var fl Flight
		b, err := os.ReadFile(f)
		if !want[id] || err != nil || json.Unmarshal(b, &fl) != nil {
			continue
		}
		p("")
		p("VOL DU %s, %s, %s, note %.1f", id, or(fl.Plane, "Phraseology training"), fl.Field, fl.Score)
		for _, x := range fl.Lines {
			p("  %s %-4s %s", x.Time, x.Who, x.Text)
		}
		if r, ok := readRerun(rerunPath(a.dir, id)); ok && r.Before != "" {
			p("  Rejoué avec %s, comparé à %s : %d réponses identiques, %d différentes.", r.Result.Version, r.Before, r.Same, len(r.Diffs))
		}
		if ev := recs[id]; len(ev) > 0 {
			files["vols/"+id+".enreg"] = scrubRec(ev, s)
		}
	}

	if b, err := os.ReadFile(filepath.Join(a.dir, "phrases-incomprises.jsonl")); err == nil {
		x := strings.Split(strings.TrimSpace(string(b)), "\n")
		if len(x) > 60 {
			x = x[len(x)-60:]
		}
		p("")
		p("PHRASES NON COMPRISES, LES PLUS RÉCENTES")
		for _, y := range x {
			var v map[string]string
			if json.Unmarshal([]byte(y), &v) == nil {
				p("  %s, %s : %s", clip(strings.Replace(v["date"], "T", " ", 1), 16), v["phase"], v["entendu"])
			}
		}
	}
	if b, err := os.ReadFile(crashFile(a.dir)); err == nil {
		p("")
		p("DERNIER PLANTAGE")
		for _, y := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			p("  %s", y)
		}
	}
	if b, err := os.ReadFile(filepath.Join(a.dir, "ogma.log")); err == nil {
		p("")
		p("JOURNAL")
		x := strings.Split(string(b), "\n")
		if len(x) > 3000 {
			x = x[len(x)-3000:]
		}
		for _, y := range x {
			if len(y) > 20 && slices.ContainsFunc(logKept, func(k string) bool { return strings.HasPrefix(y[20:], k) }) {
				p("  %s", y)
			}
		}
	}
	return report{s.clean(t.String()), files}
}

// scrubRec réécrit un enregistrement sans les noms.
func scrubRec(l []recEvent, s scrubber) []byte {
	var z bytes.Buffer
	w, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
	for _, x := range l {
		x.Text = s.clean(x.Text)
		if x.Env != nil {
			v := *x.Env
			v.Call, v.Awacs, v.Names = s.clean(v.Call), s.clean(v.Awacs), nil
			x.Env = &v
		}
		b, _ := json.Marshal(x)
		w.Write(append(b, '\n'))
	}
	w.Close()
	return z.Bytes()
}

func (a *App) reportText() string { return a.makeReport().text }

func (a *App) reportFile() ([]byte, string, error) {
	r := a.makeReport()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	put := func(name string, x []byte) error {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
		if err == nil {
			_, err = w.Write(x)
		}
		return err
	}
	if err := put("rapport.txt", []byte("\ufeff"+strings.ReplaceAll(r.text, "\n", "\r\n"))); err != nil {
		return nil, "", err
	}
	names := []string{}
	for k := range r.files {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if err := put(k, r.files[k]); err != nil {
			return nil, "", err
		}
	}
	if err := z.Close(); err != nil {
		return nil, "", err
	}
	return b.Bytes(), "Ogma-rapport-" + time.Now().Format("2006-01-02-1504") + ".zip", nil
}
