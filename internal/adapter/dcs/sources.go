// Package dcs talks to DCS World and Tacview, and installs the scripts in DCS.
package dcs

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"ogma/assets"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/store"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// ---- Export.lua -----------------------------------------------------------

const (
	markBegin = "-- >>> Ogma (ne pas modifier)"
	markEnd   = "-- <<< Ogma"
	hookLine  = `pcall(function() local l = require("lfs"); dofile(l.writedir() .. [[Scripts\Ogma\OgmaExport.lua]]) end)`
)

// SavedGames is replaced by the tests, which must not touch the real profiles.
var SavedGames = desktop.SavedGamesDirs

// DcsProfiles finds the user's DCS profiles.
func DcsProfiles() []string {
	var l []string
	for _, base := range SavedGames() {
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
			return s // end marker missing: do not delete anything blindly
		}
		j += i + len(markEnd)
		for j < len(s) && (s[j] == '\r' || s[j] == '\n') {
			j++
		}
		s = s[:i] + s[j:]
	}
}

func HookInstalled(profile string) bool {
	b, err := os.ReadFile(filepath.Join(profile, "Scripts", "Export.lua"))
	if err != nil || !strings.Contains(string(b), markBegin) {
		return false
	}
	cur, err := os.ReadFile(filepath.Join(profile, "Scripts", "Ogma", "OgmaExport.lua"))
	return err == nil && string(cur) == string(assets.ExportLua)
}

// InstallHook adds Ogma's line at the end of the existing Export.lua.
func InstallHook(profile string) error {
	dir := filepath.Join(profile, "Scripts")
	if err := os.MkdirAll(filepath.Join(dir, "Ogma"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "Ogma", "OgmaExport.lua"), assets.ExportLua, 0o644); err != nil {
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
		// Backup of the original, only once.
		bak := f + ".before-ogma"
		if !store.Exists(bak) {
			os.Rename(f+".avant-ogma", bak) // name used up to 0.47.1
		}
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
	return store.ReplaceFile(f, []byte(s))
}

// RefreshHooks updates Ogma's script where the link is already installed. The
// user's Export.lua is left alone.
func RefreshHooks(start bool) {
	for _, d := range DcsProfiles() {
		b, err := os.ReadFile(filepath.Join(d, "Scripts", "Export.lua"))
		if err != nil || !strings.Contains(string(b), markBegin) {
			continue
		}
		installOverlay(d)
		WriteStart(d, start)
		if HookInstalled(d) {
			continue
		}
		f := filepath.Join(d, "Scripts", "Ogma", "OgmaExport.lua")
		if _, err := os.Stat(f); err == nil {
			store.ReplaceFile(f, assets.ExportLua)
		}
	}
}

func UninstallHook(profile string) error {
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
			err = store.ReplaceFile(f, []byte(s))
		}
		if err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	uninstallOverlay(profile)
	os.Remove(filepath.Join(profile, "Scripts", "Ogma", "OgmaExport.lua"))
	RemoveBoards(profile, nil)
	os.Remove(AuthBoardPath(profile))
	os.Remove(filepath.Join(profile, "Scripts", "Ogma")) // only if it is empty
	return nil
}

func ListenExport(handle func(ExportMsg)) (io.Closer, error) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: config.Ports.FromDcs})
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
				time.Sleep(config.Dcs.ReadAgain)
				continue
			}
			var m ExportMsg
			if json.Unmarshal(b[:n], &m) == nil {
				handle(m)
			}
		}
	}()
	return c, nil
}

// ---- Real-time Tacview ------------------------------------------------------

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

// LocalTacview: the Tacview installed in this PC's DCS, tried automatically.
var LocalTacview = config.Local(config.Ports.Tacview)

var (
	errTacOffline = errors.New("serveur injoignable")
	errTacDelay   = errors.New("positions diffusées en retard par Tacview, inutilisables")
)

// RunTacview stays connected until stop is closed.
func RunTacview(addr, pw string, stop <-chan struct{}, emit func(l, ships []traffic.Obs, author string), status func(string)) {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, strconv.Itoa(config.Ports.Tacview))
	}
	wait := config.Tacview.Retry
	for {
		t0 := time.Now()
		err := tacviewSession(addr, pw, stop, emit, status)
		select {
		case <-stop:
			return
		default:
		}
		status("déconnecté : " + err.Error())
		if time.Since(t0) > config.Tacview.Stable {
			wait = config.Tacview.Retry
		}
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
		if wait = min(wait*2, config.Tacview.RetryMax); addr == LocalTacview && err == errTacOffline {
			wait = config.Tacview.Retry // DCS not in a mission yet
		}
	}
}

func tacviewSession(addr, pw string, stop <-chan struct{}, emit func(l, ships []traffic.Obs, author string), status func(string)) error {
	status("connexion…")
	c, err := net.DialTimeout("tcp", addr, config.Tacview.Connect)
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
	c.SetDeadline(time.Now().Add(config.Tacview.Hello))
	r := bufio.NewReaderSize(c, 1<<16)
	hello, err := r.ReadString(0)
	if err != nil || !strings.HasPrefix(hello, "XtraLib.Stream.0\nTacview.RealTimeTelemetry.0") {
		return errors.New("ce n'est pas un serveur Tacview temps réel")
	}
	if _, err := io.WriteString(c, "XtraLib.Stream.0\nTacview.RealTimeTelemetry.0\nOgma\n"+tacviewHash(pw)+"\x00"); err != nil {
		return err
	}
	var a Acmi
	last, first := time.Now(), true
	cont := ""
	for {
		c.SetReadDeadline(time.Now().Add(config.Tacview.Silence))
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
		if strings.HasSuffix(s, "\\") && len(s) < 1<<16 { // value spanning several lines
			cont = s[:len(s)-1] + " "
			continue
		}
		a.Line(strings.TrimPrefix(s, "\ufeff"))
		if a.Delay > 0 {
			return errTacDelay
		}
		if time.Since(last) > config.Tacview.Every {
			last = time.Now()
			l, ships := a.Objects()
			emit(l, ships, a.Author)
		}
	}
}

func WindFrom(north, east float64) (dir, kts float64) {
	return geo.Norm360(math.Atan2(-east, -north) / geo.Rad), math.Hypot(north, east) / geo.Kt
}
