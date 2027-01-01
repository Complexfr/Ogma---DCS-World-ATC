package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"

	"rsc.io/qr"

	"ogma/assets"
	"ogma/internal/app/core"
	"ogma/internal/app/radio"
	"ogma/internal/config"
)

// Phone serves the page of the phone.
type Phone struct {
	*core.Base
	Control *radio.Control

	Obey     func(b []byte) error           // runs a command of the window
	Describe func(since int) map[string]any // the state shown in the window
	Server   phoneServer
}

// Ogma on a phone or tablet on the same network. Off by default. The address
// contains a secret code; only private addresses are served, and the page can only
// read the state, write to ATC and follow a checklist.

type phoneServer struct {
	s   *http.Server // nil when closed
	key string
	err string
}

func newPhoneKey() string {
	const abc = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 12)
	rand.Read(b)
	for i := range b {
		b[i] = abc[int(b[i])%len(abc)]
	}
	return string(b)
}

// Close shuts the page of the phone, and the connections already open (lock held).
func (a *Phone) Close() {
	if a.Server.s != nil {
		a.Server.s.Close()
		a.Server.s = nil
	}
}

// SetPhone opens or closes access according to the setting (lock held).
func (a *Phone) SetPhone() {
	a.Close()
	a.Server.err = ""
	if !a.Cfg.Phone || a.Life.Over() {
		return
	}
	if len(a.Cfg.PhoneKey) < 12 {
		a.Cfg.PhoneKey = newPhoneKey()
		a.Save()
	}
	l, err := net.Listen("tcp4", fmt.Sprintf(":%d", config.Ports.Phone))
	if err != nil {
		a.Server.err = "port 47813 déjà utilisé"
		log.Print("phone: ", err)
		return
	}
	s := &http.Server{Handler: a.phoneHandler(a.Cfg.PhoneKey), ReadHeaderTimeout: config.Window.ReadHeader, ReadTimeout: config.Phone.Read, WriteTimeout: config.Phone.Write, MaxHeaderBytes: 1 << 14}
	a.Server.s, a.Server.key = s, a.Cfg.PhoneKey
	if !a.Life.Go(func() { s.Serve(l) }) { // Ogma has just started closing
		l.Close()
		a.Server.s = nil
	}
}

func (a *Phone) phoneHandler(key string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		k, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if !homeNetwork(ip) || subtle.ConstantTimeCompare([]byte(k), []byte(key)) != 1 {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		switch {
		case r.Method == "GET" && path == "":
			if !strings.HasSuffix(r.URL.Path, "/") {
				http.Redirect(w, r, "/"+key+"/", http.StatusFound)
				return
			}
			a.InUI(w, assets.Phone, "", false)
		case r.Method == "GET":
			a.phoneGet(w, r, path)
		case r.Method == "POST" && (path == "cmd" || path == "api/cmd") && r.Header.Get("Content-Type") == "application/json":
			a.phoneCmd(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

// homeNetwork refuses the addresses of the internet.
func homeNetwork(ip net.IP) bool {
	return ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
}

// phoneGet serves what the page reads.
func (a *Phone) phoneGet(w http.ResponseWriter, r *http.Request, path string) {
	h := w.Header()
	switch path {
	case "i18n.js":
		a.ServeI18n(w, r)
	case "controle":
		a.InUI(w, assets.Control, "", false)
	case "api/controle":
		h.Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a.Control.ControlView(core.Locked(a.State, a.PhoneURL)))
	case "logo.svg":
		h.Set("Content-Type", "image/svg+xml")
		w.Write(assets.Logo)
	case "state":
		n := 0
		fmt.Sscan(r.URL.Query().Get("since"), &n)
		h.Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a.phoneState(n))
	default:
		http.NotFound(w, r)
	}
}

// phoneCmd runs one of the few commands allowed from the phone.
func (a *Phone) phoneCmd(w http.ResponseWriter, r *http.Request) {
	var c struct{ Cmd, Arg string }
	b, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	if json.Unmarshal(b, &c) != nil || c.Cmd != "say" && c.Cmd != "check" && c.Cmd != "defaut" && c.Cmd != "controle" || len(c.Arg) > 300 && c.Cmd != "controle" {
		http.Error(w, "refusé", 400)
		return
	}
	b, _ = json.Marshal(map[string]string{"cmd": c.Cmd, "arg": c.Arg})
	if err := a.Obey(b); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.WriteHeader(204)
}

// phoneState keeps only the part of the state the page shows.
func (a *Phone) phoneState(since int) map[string]any {
	s := a.Describe(since)
	out := map[string]any{}
	for _, k := range []string{"log", "last", "traffic", "ships", "own", "dcs", "dcsColor", "hint", "zones", "path", "arr", "dep", "wind", "qnh", "wx", "field", "check"} {
		out[k] = s[k]
	}
	return out
}

// lanIP returns this PC's address on the home network.
func lanIP() string {
	// No packet is sent: Windows only picks the network adapter.
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		defer c.Close()
		if ip := c.LocalAddr().(*net.UDPAddr).IP; ip.IsPrivate() {
			return ip.String()
		}
	}
	l, _ := net.InterfaceAddrs()
	for _, x := range l {
		if n, ok := x.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	return ""
}

func (a *Phone) PhoneURL() string {
	ip := lanIP()
	if a.Server.s == nil || ip == "" {
		return ""
	}
	return fmt.Sprintf("http://%s:%d/%s/", ip, config.Ports.Phone, a.Server.key)
}

func (a *Phone) PhoneView() map[string]any {
	if !a.Cfg.Phone {
		return map[string]any{"on": false}
	}
	u, e := a.PhoneURL(), a.Server.err
	if u == "" && e == "" {
		e = "ce PC n'a pas d'adresse sur un réseau local"
	}
	return map[string]any{"on": true, "url": u, "err": e}
}

func QrPNG(s string) []byte {
	c, err := qr.Encode(s, qr.M)
	if err != nil {
		return nil
	}
	c.Scale = 6
	return c.PNG()
}
