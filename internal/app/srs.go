package app

import (
	"encoding/json"
	"net"
	"time"

	"ogma/internal/adapter/srs"
)

// watchSRSState listens to SRS only when DCS does not give the radios, to leave
// the port to other programs the rest of the time.
func (a *App) watchSRSState() {
	b := make([]byte, 65536)
	for ; ; time.Sleep(time.Second) {
		a.mu.Lock()
		need, port := a.needSRS() || a.needXP(), a.srsPort
		a.mu.Unlock()
		if !need {
			continue
		}
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err != nil {
			time.Sleep(10 * time.Second)
			continue
		}
		for {
			a.mu.Lock()
			need = (a.needSRS() || a.needXP()) && port == a.srsPort
			a.mu.Unlock()
			if !need {
				break
			}
			c.SetReadDeadline(time.Now().Add(time.Second))
			n, _, err := c.ReadFromUDP(b)
			var s srs.State
			if err != nil || json.Unmarshal(b[:n], &s) != nil {
				continue
			}
			if x := s.RadioInfo.IFF; x != nil && x.Control != 2 {
				a.mu.Lock()
				if a.cfg.Source == "dcs" {
					code := x.Mode3
					if x.Status == 0 {
						code = -1
					}
					a.e.Regimes.SetXP(code, x.Status == 2)
					a.e.Transponder.SetModes(x.Mode1, x.Mode4)
				}
				a.mu.Unlock()
			}
			if l := s.CockpitRadios(); len(l) > 0 {
				a.mu.Lock()
				if a.needSRS() {
					a.radios, a.radiosAt, a.radioSrc = l, time.Now(), "SRS"
				}
				a.mu.Unlock()
			}
		}
		c.Close()
	}
}

// needSRS: flying in DCS, with no radio read from the cockpit (lock held).
func (a *App) needSRS() bool {
	return a.cfg.Source == "dcs" && time.Since(a.lastOwn) < 5*time.Second && time.Since(a.luaRadios) > 3*time.Second
}

// needXP: ATC is waiting for a code or an ident (lock held). The port is only
// taken during that wait, so as not to get in the way of other panels.
func (a *App) needXP() bool {
	return a.cfg.Source == "dcs" && time.Since(a.lastOwn) < 5*time.Second && (a.e.Regimes.WantXP() || a.follower() && time.Since(a.sh.grp.WantXP) < 4*time.Second)
}

// radioState tells where the radios come from, or why they are missing (lock held).
func (a *App) radioState() (source, why string) {
	switch {
	case a.cfg.Source != "dcs":
		return "", "Phraseology training : pas de radio à lire, toutes les positions t'entendent."
	case a.cockpit() && a.radioSrc == "SRS":
		return "SRS", ""
	case a.cockpit():
		return "cockpit de DCS", ""
	case time.Since(a.lastOwn) > 5*time.Second:
		return "", "DCS n'envoie pas ton avion. Entre dans l'avion et enlève la pause."
	case a.linkV == 0:
		return "", "La mission a été lancée avant la mise à jour d'Ogma. Relance la mission une fois pour lire tes radios."
	case a.devices > 0:
		return "", "L'avion a des radios, mais aucune ne donne de fréquence. Allume le courant de bord."
	}
	return "", "Cet avion ne donne pas ses radios (c'est le cas des avions simplifiés). Connecte SRS à un serveur : Ogma y lira tes fréquences."
}
