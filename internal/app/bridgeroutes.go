package app

import (
	"encoding/json"
	"mime"
	"net/http"

	"ogma/internal/app/voices"
)

// bridgeRoutes lets another program of this PC bring the messages it has transcribed (docs/adr/0013). A
// page of the web cannot: guard refuses its origin, and the type of the content needs its agreement first.
func (a *App) bridgeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/bridge", guard(func(w http.ResponseWriter, r *http.Request) { sendJSON(w, a.Bridge.Hello()) }))
	mux.HandleFunc("POST /api/bridge", guard(func(w http.ResponseWriter, r *http.Request) {
		if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
			http.Error(w, "refusé", 415)
			return
		}
		var o voices.Order
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&o) != nil {
			sendJSON(w, map[string]any{"v": voices.BridgeVersion, "error": "request"})
			return
		}
		sendJSON(w, a.Bridge.Obey(o))
	}))
}
