package app

import (
	"log"
	"time"

	"ogma/internal/adapter/srs"
)

// joinSRS connects to the SRS server as soon as it is known (lock held). An
// address typed by hand is used if SRS is not connected to anything.
func (a *App) joinSRS() {
	a.srsJoin = a.cfg.Shared
	if a.sh != nil {
		a.sh.net.Close()
		a.sh = nil
	}
	if a.cfg.Group && (a.cfg.GroupAddr != "" || !srs.GroupReady(a.cfg.GroupCode)) {
		a.srsJoin = false
		a.setShared()
		return
	}
	select {
	case a.srsKick <- struct{}{}:
	default:
	}
}

func (a *App) followSRS() {
	for {
		a.mu.Lock()
		on, dir := a.cfg.Shared, a.srsDir
		a.mu.Unlock()
		if on {
			a.srsFound(srs.Server(dir))
		}
		select {
		case <-a.srsKick:
		case <-time.After(2 * time.Second):
		}
	}
}

// srsFound follows the server found, only if that was just asked for: Ogma never
// changes server on its own, it would be talking to other players.
func (a *App) srsFound(at string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.srsAt = at
	if !a.srsJoin || !a.cfg.Shared || at == "" && !a.cfg.SrsManual {
		return
	}
	a.srsJoin = false
	if at != "" {
		a.cfg.SrsAddr, a.cfg.SrsManual = at, false
		a.save()
		log.Print("Shared: SRS server found")
	}
	a.setShared()
}
