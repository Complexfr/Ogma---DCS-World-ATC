package app

import (
	"context"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/update"
	"ogma/internal/config"
)

// Main runs Ogma; news is the changelog shown in the window after an update.
func Main(version, news string) {
	online.Version, core.Changelog = version, news
	noWin := flag.Bool("sans-fenetre", false, "do not open the window")
	dir := flag.String("donnees", desktop.DataDir(), "data folder")
	after := flag.Bool("apres-maj", false, "restart after an update")
	quiet := flag.Bool("avec-dcs", false, "started by DCS: no window")
	redo := flag.Bool("rejouer", false, "replay the recorded flights with this version, then exit")
	flag.Parse()
	if *redo {
		log.SetOutput(io.Discard)
		logs.RerunAll(*dir, "")
		return
	}
	l, err := net.Listen("tcp4", core.UiAddr)
	for i := 0; err != nil && *after && i < 60; i++ { // the old version is closing, in ten seconds at most
		time.Sleep(config.Window.StartRetry)
		l, err = net.Listen("tcp4", core.UiAddr)
	}
	if err != nil && *quiet {
		return
	}
	if err != nil {
		if !showOther("http://" + core.UiAddr + "/") { // Ogma is probably already running
			desktop.FatalBox("Le port local 47810 est déjà utilisé par un autre programme.")
		}
		return
	}
	update.Restore(*dir)
	// Update downloaded, then Ogma closed before installing it.
	if file := update.Waiting(*dir); file != "" && !*after {
		if resume(l, func() error { return update.Install(*dir, file, true) }) {
			return
		}
	}
	go desktop.CleanUpdate()
	if err := os.MkdirAll(*dir, 0o755); err != nil {
		desktop.FatalBox("Dossier de données inaccessible : " + err.Error())
		return
	}
	if f, err := logs.OpenLog(*dir); err == nil {
		log.SetOutput(logs.LineLog{Writer: f})
	}
	log.Print("Ogma ", online.Version)
	a := newApp(*dir)
	core.Exit = func() { a.leave(); os.Exit(0) } // set once, before anything that may call it
	a.start(l)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() { <-stop; core.Exit() }()
	if !*noWin && !*quiet {
		go showUI(*dir)
	}
	// Closing the window does not stop Ogma: it stays next to the clock.
	if err := runTray(a); err != nil {
		log.Print("icon: ", err)
	}
	select {}
}

// showOther asks the Ogma that holds the port to show its window. It insists for a while: one
// that starts, or installs an update, holds the port before it can answer.
func showOther(url string) bool {
	ctx, stop := context.WithTimeout(context.Background(), config.Window.OtherFor)
	defer stop()
	// Ogma never redirects: another program that does is not followed.
	c := http.Client{Timeout: config.Window.Other, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for {
		q, err := http.NewRequestWithContext(ctx, "POST", url+"api/cmd", strings.NewReader(`{"cmd":"show"}`))
		if err != nil {
			return false
		}
		q.Header.Set("Content-Type", "application/json")
		if r, err := c.Do(q); err == nil {
			r.Body.Close()
			return r.StatusCode == http.StatusOK
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(config.Window.StartRetry):
		}
	}
}

// resume installs an update, then frees the port for the new version, which waits for it. Not
// before: another Ogma started meanwhile would touch the same files.
func resume(l net.Listener, install func() error) bool {
	if err := install(); err != nil {
		log.Print("update: ", err)
		return false
	}
	l.Close()
	return true
}
