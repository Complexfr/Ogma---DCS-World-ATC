package app

import (
	"errors"
	"log"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
)

// watchOnline looks for a new version at startup, then every day.
func (a *App) watchOnline() {
	for online.UpdateRepo != "" {
		a.mu.Lock()
		on := a.cfg.Updates
		a.mu.Unlock()
		if on {
			if err := a.lookOnline(); err != nil {
				log.Print("update check: ", err)
				time.Sleep(time.Hour) // offline at startup: retry sooner
				continue
			}
		}
		time.Sleep(24 * time.Hour)
	}
}

func (a *App) lookOnline() error {
	if online.UpdateRepo == "" {
		return errors.New("aucune adresse de mise à jour dans cette version")
	}
	v, err := online.LastVersion()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.upErr = ""; err != nil {
		a.upErr = "Recherche impossible : " + err.Error() + "."
		return err
	}
	if v != nil && (a.online == nil || a.online.Version != v.Version) {
		a.add("info", "Ogma "+v.Version+" est disponible. Clique sur « Installer et relancer Ogma » en haut à droite, hors d'un vol.", "")
	}
	a.online, a.looked = v, true
	return nil
}

// upgrade downloads the version found, installs it and restarts Ogma.
func (a *App) upgrade() error {
	a.mu.Lock()
	v, dst := a.online, desktop.UpdateFile()
	switch {
	case v == nil:
		a.mu.Unlock()
		return errors.New("aucune mise à jour à installer")
	case dst == "":
		a.mu.Unlock()
		return errors.New("mise à jour possible sous Windows seulement")
	case a.upPart > 0:
		a.mu.Unlock()
		return errors.New("mise à jour déjà en cours")
	}
	a.upPart, a.upErr = 0.001, ""
	a.mu.Unlock()
	go func() {
		err := v.Download(dst, func(n int64) {
			a.mu.Lock()
			a.upPart = max(0.001, float64(n)/float64(v.Size))
			a.mu.Unlock()
		})
		if err == nil {
			err = desktop.ApplyUpdate()
		}
		if err == nil {
			exit()
			return
		}
		log.Print("update: ", err)
		a.mu.Lock()
		a.upPart = 0
		a.upErr = "Mise à jour impossible : " + err.Error() + "."
		a.add("info", "Mise à jour impossible : "+err.Error()+".", "")
		a.mu.Unlock()
	}()
	return nil
}

// onlineView describes the update for the window (lock held).
func (a *App) onlineView() map[string]any {
	return map[string]any{"on": online.UpdateRepo != "", "version": online.Version, "new": a.online, "looked": a.looked, "part": a.upPart, "err": a.upErr, "link": online.DirectLink()}
}
