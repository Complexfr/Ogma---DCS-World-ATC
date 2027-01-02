// Package update looks for new versions.
package update

import (
	"errors"
	"log"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/app/core"
	"ogma/internal/config"
)

// Updates looks for new versions and installs them.
type Updates struct {
	*core.Base

	Online *online.Release // newer version published
	UpErr  string          // why the update failed
	looked bool            // checked at least once
	upPart float64         // downloaded fraction of the update, 0 when idle
}

// WatchOnline looks for a new version at startup, then every day.
func (a *Updates) WatchOnline() {
	for online.UpdateRepo != "" {
		on := core.Locked(a.State, func() bool { return a.Cfg.Updates })
		if on {
			if err := a.LookOnline(); err != nil {
				log.Print("update check: ", err)
				if !a.Life.Pause(config.Update.Retry) { // offline at startup: retry sooner
					return
				}
				continue
			}
		}
		if !a.Life.Pause(config.Update.Every) {
			return
		}
	}
}

func (a *Updates) LookOnline() error {
	if online.UpdateRepo == "" {
		return errors.New("aucune adresse de mise à jour dans cette version")
	}
	v, err := online.LastVersion()
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if a.UpErr = ""; err != nil {
		a.UpErr = "Recherche impossible : " + err.Error() + "."
		return err
	}
	if v != nil && (a.Online == nil || a.Online.Version != v.Version) {
		a.Add("info", "Ogma "+v.Version+" est disponible. Clique sur « Installer et relancer Ogma » en haut à droite, hors d'un vol.", "")
	}
	a.Online, a.looked = v, true
	return nil
}

// begin says which version to download, and where; only one at a time.
func (a *Updates) begin() (v *online.Release, dst string, err error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	v, dst = a.Online, desktop.UpdateFile()
	switch {
	case v == nil:
		return nil, "", errors.New("aucune mise à jour à installer")
	case dst == "":
		return nil, "", errors.New("mise à jour possible sous Windows seulement")
	case a.upPart > 0:
		return nil, "", errors.New("mise à jour déjà en cours")
	}
	a.upPart, a.UpErr = 0.001, ""
	return
}

// Upgrade downloads the version found, installs it and restarts Ogma.
func (a *Updates) Upgrade() error {
	v, dst, err := a.begin()
	if err != nil {
		return err
	}
	go func() {
		err := v.Download(dst, func(n int64) {
			a.Under(func() { a.upPart = max(0.001, float64(n)/float64(v.Size)) })
		})
		if err == nil {
			if e := keep(a.Dir, publishedOf(v)); e != nil { // the next start would ask before installing
				log.Print("update: ", e)
			}
		}
		if a.Life.Over() { // the player quits: a complete download is installed at the next start
			return
		}
		if err == nil {
			err = install(a.Dir, dst, func(f string) bool { return same(f, publishedOf(v)) })
		}
		if err == nil {
			core.Exit()
			return
		}
		log.Print("update: ", err)
		a.Under(func() {
			a.upPart = 0
			a.UpErr = "Mise à jour impossible : " + err.Error() + "."
			a.Add("info", "Mise à jour impossible : "+err.Error()+".", "")
		})
	}()
	return nil
}

// OnlineView describes the update for the window (lock held).
// OnlineInfo is what the window shows of the updates.
type OnlineInfo struct {
	On      bool            `json:"on"`
	Version string          `json:"version"`
	New     *online.Release `json:"new"`
	Looked  bool            `json:"looked"`
	Part    float64         `json:"part"`
	Err     string          `json:"err"`
	Link    string          `json:"link"`
}

func (a *Updates) OnlineView() OnlineInfo {
	return OnlineInfo{online.UpdateRepo != "", online.Version, a.Online, a.looked, a.upPart, a.UpErr, online.DirectLink()}
}
