package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"ogma/assets"
	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/mission"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/web"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// routes lists the pages and the requests of the window.
func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	// Only Ogma's own page may talk to the program.
	guard := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Host != core.UiAddr || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+core.UiAddr {
				http.Error(w, "refusé", 403)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			h(w, r)
		}
	}
	js := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /{$}", guard(func(w http.ResponseWriter, r *http.Request) {
		a.InUI(w, core.WindowPage(), "", false)
	}))
	mux.HandleFunc("GET /radios", guard(func(w http.ResponseWriter, r *http.Request) {
		a.InUI(w, assets.Radios, "", false)
	}))
	mux.HandleFunc("GET /api/radios", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, a.RadioView))
	}))
	mux.HandleFunc("GET /logo.svg", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write(assets.Logo)
	}))
	page := func(b []byte) http.HandlerFunc {
		return guard(func(w http.ResponseWriter, r *http.Request) {
			a.InUI(w, b, "", false)
		})
	}
	mux.HandleFunc("GET /i18n.js", guard(a.ServeI18n))
	mux.HandleFunc("GET /guide", guard(func(w http.ResponseWriter, r *http.Request) {
		var n string
		var fr bool
		a.Under(func() { n, fr = a.E.SideName(station.Awacs), a.UiLang() == "fr" })
		b := assets.Guide
		if fr {
			b = bytes.ReplaceAll(b, []byte("Magic"), []byte(n))
		}
		a.InUI(w, b, n, false)
	}))
	mux.HandleFunc("GET /calibrage", page(assets.Calibration))
	mux.HandleFunc("GET /api/calib", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, a.Calibration.CalibView))
	}))
	mux.HandleFunc("GET /codes", page(assets.Codes))
	mux.HandleFunc("GET /api/codes", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, a.Codes.AuthView))
	}))
	mux.HandleFunc("GET /debrief", page(assets.Debrief))
	mux.HandleFunc("GET /rejeu", page(assets.Replay))
	mux.HandleFunc("GET /controle", page(assets.Control))
	mux.HandleFunc("GET /mission", page(assets.MissionBuilder))
	mux.HandleFunc("GET /api/mission/choix", guard(func(w http.ResponseWriter, r *http.Request) { js(w, mission.CreateLists()) }))
	mux.HandleFunc("GET /api/mission/meteo", guard(func(w http.ResponseWriter, r *http.Request) {
		m, n := r.FormValue("map"), r.FormValue("field")
		i := slices.IndexFunc(geo.Fields, func(f *geo.Airfield) bool { return f.Map == m && f.Name == n })
		if i < 0 {
			js(w, map[string]string{"error": "Aérodrome inconnu."})
			return
		}
		x, err := mission.FetchWx(r.Context(), geo.Fields[i])
		if err != nil {
			js(w, map[string]string{"error": "Météo réelle indisponible : " + err.Error() + ". Tes réglages n'ont pas changé."})
			return
		}
		js(w, x)
	}))
	mux.HandleFunc("POST /api/mission", guard(func(w http.ResponseWriter, r *http.Request) {
		var q mission.Ask
		if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q) != nil {
			http.Error(w, "refusé", 415)
			return
		}
		v, err := a.Campaigns.CreateMission(q)
		if err != nil {
			v = map[string]any{"error": err.Error()}
		}
		js(w, v)
	}))
	mux.HandleFunc("GET /api/mission/fichier", guard(func(w http.ResponseWriter, r *http.Request) {
		f := core.Locked(a.State, func() mission.Made { return a.Campaigns.Miz })
		if f.B == nil {
			http.Error(w, "aucune mission", 404)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
		w.Write(f.B)
	}))
	mux.HandleFunc("GET /plan", guard(func(w http.ResponseWriter, r *http.Request) {
		a.InUI(w, a.Plans.PlanPage(true), "", false)
	}))
	mux.HandleFunc("GET /api/plan/formulaire", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="Ogma-flight-plan.html"`)
		a.InUI(w, a.Plans.PlanPage(false), "", true)
	}))
	mux.HandleFunc("GET /api/plan", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Plans.PlanView()) }))
	mux.HandleFunc("POST /api/plan", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "refusé", 415)
			return
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<19))
		var t string
		var err error
		a.Under(func() { t, err = a.Plans.PlanCmd(string(b)) })
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]string{"ok": t})
	}))
	mux.HandleFunc("GET /campagne", page(assets.Campaign))
	mux.HandleFunc("GET /api/campagne", guard(func(w http.ResponseWriter, r *http.Request) {
		var b []byte
		a.Under(func() { b, _ = json.Marshal(a.Campaigns.CampView()) })
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	}))
	mux.HandleFunc("POST /api/campagne", guard(func(w http.ResponseWriter, r *http.Request) {
		var c struct{ Do, Arg string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c) != nil {
			http.Error(w, "refusé", 400)
			return
		}
		v, err := a.Campaigns.CampDo(c.Do, c.Arg)
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		if v == nil {
			v = map[string]any{}
		}
		js(w, v)
	}))
	mux.HandleFunc("GET /escadrille", page(assets.Squad))
	mux.HandleFunc("GET /api/escadrille", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, func() any { return a.Squads.SquadView(time.Now()) }))
	}))
	mux.HandleFunc("POST /api/escadrille", guard(func(w http.ResponseWriter, r *http.Request) {
		var c struct{ Do, Arg string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c) != nil {
			http.Error(w, "refusé", 400)
			return
		}
		err := core.Locked(a.State, func() error { return a.Squads.SquadDo(c.Do, c.Arg, time.Now()) })
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /partage", page(assets.Share))
	mux.HandleFunc("GET /api/partage", guard(func(w http.ResponseWriter, r *http.Request) { js(w, map[string]any{"parts": a.shareAll().parts()}) }))
	picked := func(r *http.Request) map[string]bool {
		m := map[string]bool{}
		for _, k := range strings.Split(r.URL.Query().Get("parts"), ",") {
			m[k] = true
		}
		return m
	}
	mux.HandleFunc("GET /api/partage/fichier", guard(func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.MarshalIndent(a.shareAll().keep(picked(r)), "", " ")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="Ogma-settings.json"`)
		w.Write(b)
	}))
	mux.HandleFunc("POST /api/partage", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "refusé", 415)
			return
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, shareMax+1))
		s, err := readShare(b)
		if err == nil && r.URL.Query().Has("parts") {
			var notes []string
			if notes, err = a.shareApply(s.keep(picked(r))); err == nil {
				js(w, map[string]any{"ok": true, "notes": notes})
				return
			}
		}
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]any{"version": s.Version, "parts": s.parts()})
	}))
	mux.HandleFunc("GET /api/controle", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, a.Control.ControlView(core.Locked(a.State, a.Phone.PhoneURL)))
	}))
	mux.HandleFunc("GET /api/bilan", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Reviews.Report(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/rejeu", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Recorder.Replay(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/vols", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Reviews.Flights(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/defauts", guard(func(w http.ResponseWriter, r *http.Request) {
		l := core.Locked(a.State, func() []logs.Defect { return slices.Clone(a.Defects.List) })
		slices.Reverse(l)
		if l == nil {
			l = []logs.Defect{}
		}
		js(w, l)
	}))
	mux.HandleFunc("GET /api/appris", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Lessons.LessonsView()) }))
	mux.HandleFunc("GET /api/rejoue", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Recorder.RerunView(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/rapport", guard(func(w http.ResponseWriter, r *http.Request) {
		b, name, err := a.Reports.ReportFile()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.Write(b)
	}))
	mux.HandleFunc("GET /api/rapport/texte", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, a.Reports.ReportText())
	}))
	mux.HandleFunc("GET /api/tir", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, func() any { return a.Scores.Book.View() }))
	}))
	mux.HandleFunc("GET /api/carnet", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, func() any { return a.Logbooks.Lb.View(time.Now()) }))
	}))
	mux.HandleFunc("GET /api/qr", guard(func(w http.ResponseWriter, r *http.Request) {
		u := core.Locked(a.State, a.Phone.PhoneURL)
		w.Header().Set("Content-Type", "image/png")
		w.Write(web.QrPNG(u))
	}))
	mux.HandleFunc("GET /licences", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(assets.Licenses)
	}))
	mux.HandleFunc("GET /api/state", guard(func(w http.ResponseWriter, r *http.Request) {
		n := 0
		fmt.Sscan(r.URL.Query().Get("since"), &n)
		js(w, a.state(n))
	}))
	mux.HandleFunc("GET /api/nouveautes", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, a.News))
	}))
	mux.HandleFunc("GET /api/planches", guard(func(w http.ResponseWriter, r *http.Request) { js(w, dcs.BoardsView()) }))
	mux.HandleFunc("GET /api/terrain", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.lookField(r.URL.Query().Get("f"))) }))
	mux.HandleFunc("GET /api/setup", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.setup()) }))
	mux.HandleFunc("POST /api/cmd", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "refusé", 415)
			return
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		if err == nil {
			err = a.command(b)
		}
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]bool{"ok": true})
	}))
	return mux
}
