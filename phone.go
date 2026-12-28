package main

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"rsc.io/qr"
)

// Ogma sur un téléphone ou une tablette du même réseau. Fermé par défaut.
// L'adresse contient un code secret ; seules les adresses privées sont servies,
// et la page ne peut que lire l'état, écrire à l'ATC et suivre une checklist.

//go:embed assets/phone.html
var phoneHTML []byte

const phonePort = 47813

type phoneServer struct {
	l   net.Listener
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

// setPhone ouvre ou ferme l'accès selon le réglage (verrou tenu).
func (a *App) setPhone() {
	if a.phone.l != nil {
		a.phone.l.Close()
		a.phone.l = nil
	}
	a.phone.err = ""
	if !a.cfg.Phone {
		return
	}
	if len(a.cfg.PhoneKey) < 12 {
		a.cfg.PhoneKey = newPhoneKey()
		a.save()
	}
	l, err := net.Listen("tcp4", fmt.Sprintf(":%d", phonePort))
	if err != nil {
		a.phone.err = "port 47813 déjà utilisé"
		log.Print("téléphone : ", err)
		return
	}
	a.phone.l, a.phone.key = l, a.cfg.PhoneKey
	s := &http.Server{Handler: a.phoneHandler(a.cfg.PhoneKey), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, MaxHeaderBytes: 1 << 14}
	go s.Serve(l)
}

func (a *App) phoneHandler(key string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		k, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if ip == nil || !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() || subtle.ConstantTimeCompare([]byte(k), []byte(key)) != 1 {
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
			a.inUI(w, phoneHTML, "", false)
		case r.Method == "GET" && path == "i18n.js":
			a.serveI18n(w, r)
		case r.Method == "GET" && path == "controle":
			a.inUI(w, controlHTML, "", false)
		case r.Method == "GET" && path == "api/controle":
			h.Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(a.controlView())
		case r.Method == "GET" && path == "logo.svg":
			h.Set("Content-Type", "image/svg+xml")
			w.Write(logoSVG)
		case r.Method == "GET" && path == "state":
			n := 0
			fmt.Sscan(r.URL.Query().Get("since"), &n)
			h.Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(a.phoneState(n))
		case r.Method == "POST" && (path == "cmd" || path == "api/cmd") && r.Header.Get("Content-Type") == "application/json":
			var c struct{ Cmd, Arg string }
			b, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
			if json.Unmarshal(b, &c) != nil || c.Cmd != "say" && c.Cmd != "check" && c.Cmd != "defaut" && c.Cmd != "controle" || len(c.Arg) > 300 && c.Cmd != "controle" {
				http.Error(w, "refusé", 400)
				return
			}
			b, _ = json.Marshal(map[string]string{"cmd": c.Cmd, "arg": c.Arg})
			if err := a.command(b); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			w.WriteHeader(204)
		default:
			http.NotFound(w, r)
		}
	})
}

// phoneState ne garde de l'état que ce que la page montre.
func (a *App) phoneState(since int) map[string]any {
	s := a.state(since)
	out := map[string]any{}
	for _, k := range []string{"log", "last", "traffic", "ships", "own", "dcs", "dcsColor", "hint", "zones", "path", "arr", "dep", "wind", "qnh", "wx", "field", "check"} {
		out[k] = s[k]
	}
	return out
}

// lanIP donne l'adresse de ce PC sur le réseau de la maison.
func lanIP() string {
	// Aucun paquet n'est envoyé : Windows choisit seulement la carte réseau.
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

func (a *App) phoneURL() string {
	ip := lanIP()
	if a.phone.l == nil || ip == "" {
		return ""
	}
	return fmt.Sprintf("http://%s:%d/%s/", ip, phonePort, a.phone.key)
}

func (a *App) phoneView() map[string]any {
	if !a.cfg.Phone {
		return map[string]any{"on": false}
	}
	u, e := a.phoneURL(), a.phone.err
	if u == "" && e == "" {
		e = "ce PC n'a pas d'adresse sur un réseau local"
	}
	return map[string]any{"on": true, "url": u, "err": e}
}

func qrPNG(s string) []byte {
	c, err := qr.Encode(s, qr.M)
	if err != nil {
		return nil
	}
	c.Scale = 6
	return c.PNG()
}
