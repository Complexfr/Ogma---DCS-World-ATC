package app

import (
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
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
	url := "http://" + core.UiAddr + "/"
	l, err := net.Listen("tcp4", core.UiAddr)
	for i := 0; err != nil && *after && i < 40; i++ { // the old version is closing
		time.Sleep(250 * time.Millisecond)
		l, err = net.Listen("tcp4", core.UiAddr)
	}
	if err != nil && *quiet {
		return
	}
	if err != nil {
		// Ogma is probably already running: ask it to show its window.
		c := http.Client{Timeout: 3 * time.Second}
		if r, e := c.Post(url+"api/cmd", "application/json", strings.NewReader(`{"cmd":"show"}`)); e == nil && r.StatusCode == 200 {
			return
		}
		desktop.FatalBox("Le port local 47810 est déjà utilisé par un autre programme.")
		return
	}
	// Update dropped in while Ogma was closed.
	if !*after && desktop.UpdateReady() {
		l.Close()
		if desktop.ApplyUpdate() == nil {
			return
		}
		if l, err = net.Listen("tcp4", core.UiAddr); err != nil {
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
	if _, err := dcs.ListenExport(a.Link.OnExport); err != nil {
		log.Print("UDP: ", err)
		a.Add("info", "Liaison avec DCS impossible : le port local 47811 n'est pas disponible. Ferme le programme qui l'utilise, puis relance Ogma.", "")
	}
	dcs.RefreshHooks(a.Cfg.WithDCS)
	go a.ticks()
	go a.Link.WatchDCS()
	go a.Recorder.WatchReruns()
	go a.Voices.SpeakLoop()
	go a.Recorded.AtisLoop()
	go a.Chat.Ambiance()
	go desktop.RunJoysticks()
	go a.WatchSRS()
	go a.Finder.FollowSRS()
	go a.Updates.WatchOnline()
	go a.Lessons.WatchCommon()
	go a.Finder.WatchSRSState()
	go a.Voices.PttLoop()
	go func() { a.Voices.OpenMic(); a.Voices.Voices(false) }()
	a.Mu.Lock()
	a.Sharing.SetShared()
	a.Phone.SetPhone()
	a.Link.StartTacview()
	a.Mu.Unlock()
	go a.serve(l)
	if !*noWin && !*quiet {
		go showUI(*dir)
	}
	// Closing the window does not stop Ogma: it stays next to the clock.
	if err := runTray(a); err != nil {
		log.Print("icon: ", err)
	}
	select {}
}
