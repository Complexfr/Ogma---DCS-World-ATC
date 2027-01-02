package app

import (
	"bytes"
	"encoding/json"
	"errors"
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
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/web"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// guard only lets Ogma's own page talk to the program.
func guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Host != core.UiAddr || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+core.UiAddr {
			http.Error(w, "refusé", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h(w, r)
	}
}

func sendJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// failed is the answer to a request that could not be done: the page shows the reason.
func failed(err error) map[string]string {
	return map[string]string{"error": err.Error()}
}

// page serves a page of the window.
func (a *App) page(b []byte) http.HandlerFunc {
	return guard(func(w http.ResponseWriter, r *http.Request) {
		a.InUI(w, b, "", false)
	})
}

// pickedParts reads which parts of the shared settings are ticked.
func pickedParts(r *http.Request) map[string]bool {
	m := map[string]bool{}
	for _, k := range strings.Split(r.URL.Query().Get("parts"), ",") {
		m[k] = true
	}
	return m
}

// routes lists the pages and the requests of the window.
func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	for _, add := range []func(*http.ServeMux){a.pageRoutes, a.stateRoutes, a.missionRoutes, a.airspaceRoutes, a.planRoutes, a.campaignRoutes, a.shareRoutes, a.reviewRoutes, a.bridgeRoutes} {
		add(mux)
	}
	return mux
}

// pageRoutes serves the window and its static pages.
func (a *App) pageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", guard(func(w http.ResponseWriter, r *http.Request) {
		a.InUI(w, core.WindowPage(), "", false)
	}))
	mux.HandleFunc("GET /radios", guard(func(w http.ResponseWriter, r *http.Request) {
		a.InUI(w, assets.Radios, "", false)
	}))
	mux.HandleFunc("GET /logo.svg", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write(assets.Logo)
	}))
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
	mux.HandleFunc("GET /calibrage", a.page(assets.Calibration))
	mux.HandleFunc("GET /codes", a.page(assets.Codes))
	mux.HandleFunc("GET /debrief", a.page(assets.Debrief))
	mux.HandleFunc("GET /rejeu", a.page(assets.Replay))
	mux.HandleFunc("GET /controle", a.page(assets.Control))
	mux.HandleFunc("GET /licences", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(assets.Licenses)
	}))
}

// stateRoutes gives the state of the program, and takes the commands.
func (a *App) stateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/state", guard(func(w http.ResponseWriter, r *http.Request) {
		n := 0
		fmt.Sscan(r.URL.Query().Get("since"), &n)
		sendJSON(w, a.state(n))
	}))
	mux.HandleFunc("GET /api/setup", guard(func(w http.ResponseWriter, r *http.Request) { sendJSON(w, a.setup()) }))
	mux.HandleFunc("GET /api/radios", guard(func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, core.Locked(a.State, a.RadioView))
	}))
	mux.HandleFunc("GET /api/calib", guard(func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, core.Locked(a.State, a.Calibration.CalibView))
	}))
	mux.HandleFunc("GET /api/codes", guard(func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, core.Locked(a.State, a.Codes.AuthView))
	}))
	mux.HandleFunc("GET /api/controle", guard(func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, a.Control.ControlView(core.Locked(a.State, a.Phone.PhoneURL)))
	}))
	mux.HandleFunc("GET /api/qr", guard(func(w http.ResponseWriter, r *http.Request) {
		u := core.Locked(a.State, a.Phone.PhoneURL)
		w.Header().Set("Content-Type", "image/png")
		w.Write(web.QrPNG(u))
	}))
	mux.HandleFunc("GET /api/nouveautes", guard(func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, core.Locked(a.State, a.News))
	}))
	mux.HandleFunc("GET /api/planches", guard(func(w http.ResponseWriter, r *http.Request) { sendJSON(w, dcs.BoardsView()) }))
	mux.HandleFunc("GET /api/terrain", guard(func(w http.ResponseWriter, r *http.Request) {
		v, err := a.lookField(r.URL.Query().Get("f"))
		if err != nil {
			sendJSON(w, failed(err))
			return
		}
		sendJSON(w, v)
	}))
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
			sendJSON(w, failed(err))
			return
		}
		sendJSON(w, map[string]bool{"ok": true})
	}))
}

// missionRoutes creates missions.
func (a *App) missionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /mission", a.page(assets.MissionBuilder))
	mux.HandleFunc("GET /api/mission/choix", guard(func(w http.ResponseWriter, r *http.Request) { sendJSON(w, mission.CreateLists()) }))
	mux.HandleFunc("GET /api/mission/meteo", guard(func(w http.ResponseWriter, r *http.Request) {
		m, n := r.FormValue("map"), r.FormValue("field")
		i := slices.IndexFunc(geo.Fields, func(f *geo.Airfield) bool { return f.Map == m && f.Name == n })
		if i < 0 {
			sendJSON(w, map[string]string{"error": "Aérodrome inconnu."})
			return
		}
		x, err := mission.FetchWx(r.Context(), geo.Fields[i])
		if err != nil {
			sendJSON(w, map[string]string{"error": "Météo réelle indisponible : " + err.Error() + ". Tes réglages n'ont pas changé."})
			return
		}
		sendJSON(w, x)
	}))
	mux.HandleFunc("POST /api/mission", guard(func(w http.ResponseWriter, r *http.Request) {
		var q mission.Ask
		if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q) != nil {
			http.Error(w, "refusé", 415)
			return
		}
		v, err := a.Campaigns.CreateMission(q)
		if err != nil {
			sendJSON(w, failed(err))
			return
		}
		sendJSON(w, v)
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
}

// airspaceRoutes serves the editor of the zones.
func (a *App) airspaceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /zones", a.page(assets.AirspacesPage))
	mux.HandleFunc("GET /api/zones", guard(func(w http.ResponseWriter, r *http.Request) { sendJSON(w, a.Airspaces.View()) }))
	mux.HandleFunc("GET /api/zones/fond", guard(func(w http.ResponseWriter, r *http.Request) {
		m := r.URL.Query().Get("map")
		if m == "" {
			a.Under(func() { m = a.E.F.Map })
		}
		v := cockpit.Ground(m)
		if v == nil {
			http.Error(w, "carte inconnue", 404)
			return
		}
		sendJSON(w, v)
	}))
	mux.HandleFunc("POST /api/zones", guard(func(w http.ResponseWriter, r *http.Request) {
		var c struct {
			Do   string
			I    int
			Zone *geo.Sector
		}
		if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c) != nil {
			http.Error(w, "refusé", 415)
			return
		}
		err := errors.New("Demande inconnue.")
		switch {
		case c.Do == "put" && c.Zone != nil:
			err = a.Airspaces.Put(c.I, c.Zone)
		case c.Do == "drop":
			err = a.Airspaces.Drop(c.I)
		}
		if err != nil {
			sendJSON(w, failed(err))
			return
		}
		sendJSON(w, a.Airspaces.View())
	}))
}

// planRoutes serves the flight plans.
func (a *App) planRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /plan", guard(func(w http.ResponseWriter, r *http.Request) {
		a.InUI(w, a.Plans.PlanPage(true), "", false)
	}))
	mux.HandleFunc("GET /api/plan/formulaire", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="Ogma-flight-plan.html"`)
		a.InUI(w, a.Plans.PlanPage(false), "", true)
	}))
	mux.HandleFunc("GET /api/plan", guard(func(w http.ResponseWriter, r *http.Request) { sendJSON(w, a.Plans.PlanView()) }))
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
			sendJSON(w, failed(err))
			return
		}
		sendJSON(w, map[string]string{"ok": t})
	}))
}

// campaignRoutes serves the campaign and the squadron.
func (a *App) campaignRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /campagne", a.page(assets.Campaign))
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
			sendJSON(w, failed(err))
			return
		}
		if v == nil {
			sendJSON(w, struct{}{})
			return
		}
		sendJSON(w, v)
	}))
	mux.HandleFunc("GET /escadrille", a.page(assets.Squad))
	mux.HandleFunc("GET /api/escadrille", guard(func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, core.Locked(a.State, func() any { return a.Squads.SquadView(time.Now()) }))
	}))
	mux.HandleFunc("POST /api/escadrille", guard(func(w http.ResponseWriter, r *http.Request) {
		var c struct{ Do, Arg string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c) != nil {
			http.Error(w, "refusé", 400)
			return
		}
		err := core.Locked(a.State, func() error { return a.Squads.SquadDo(c.Do, c.Arg, time.Now()) })
		if err != nil {
			sendJSON(w, failed(err))
			return
		}
		sendJSON(w, map[string]bool{"ok": true})
	}))
}

// shareRoutes sends and receives the shared settings.
func (a *App) shareRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /partage", a.page(assets.Share))
	mux.HandleFunc("GET /api/partage", guard(func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, map[string]any{"parts": a.shareAll().parts()})
	}))
	mux.HandleFunc("GET /api/partage/fichier", guard(func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.MarshalIndent(a.shareAll().keep(pickedParts(r)), "", " ")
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
			if notes, err = a.shareApply(s.keep(pickedParts(r))); err == nil {
				sendJSON(w, map[string]any{"ok": true, "notes": notes})
				return
			}
		}
		if err != nil {
			sendJSON(w, failed(err))
			return
		}
		sendJSON(w, map[string]any{"version": s.Version, "parts": s.parts()})
	}))
}

// reviewRoutes gives the past flights, the defects and what is learned from them.
func (a *App) reviewRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/bilan", guard(func(w http.ResponseWriter, r *http.Request) { sendJSON(w, a.Reviews.Report(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/rejeu", guard(func(w http.ResponseWriter, r *http.Request) { sendJSON(w, a.Recorder.Replay(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/vols", guard(func(w http.ResponseWriter, r *http.Request) { sendJSON(w, a.Reviews.Flights(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/rejoue", guard(func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, a.Recorder.RerunView(r.URL.Query().Get("id")))
	}))
	mux.HandleFunc("GET /api/tir", guard(func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, core.Locked(a.State, func() any { return a.Scores.Book.View() }))
	}))
	mux.HandleFunc("GET /api/carnet", guard(func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, core.Locked(a.State, func() any { return a.Logbooks.Lb.View(time.Now()) }))
	}))
	mux.HandleFunc("GET /api/defauts", guard(func(w http.ResponseWriter, r *http.Request) {
		l := core.Locked(a.State, func() []logs.Defect { return slices.Clone(a.Defects.List) })
		slices.Reverse(l)
		if l == nil {
			l = []logs.Defect{}
		}
		sendJSON(w, l)
	}))
	mux.HandleFunc("GET /api/appris", guard(func(w http.ResponseWriter, r *http.Request) { sendJSON(w, a.Lessons.LessonsView()) }))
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
}
