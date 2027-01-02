package radio

import (
	"encoding/json"
	"log"
	"net"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/app/core"
	"ogma/internal/app/multi"
	"ogma/internal/config"
)

// Finder looks for the SRS server and listens to it.
type Finder struct {
	*core.Base
	Sharing *multi.Sharing

	Kick chan struct{}
}

// WatchSRSState listens to SRS only when DCS does not give the radios, to leave
// the port to other programs the rest of the time.
func (a *Finder) WatchSRSState() {
	for ok := true; ok; ok = a.Life.Pause(config.Radio.SrsEvery) {
		var need bool
		var port int
		a.Under(func() { need, port = a.wantsState(), a.SrsPort })
		if !need {
			continue
		}
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err != nil {
			a.Life.Pause(config.Radio.SrsBusy)
			continue
		}
		a.readStates(c, port)
		c.Close()
	}
}

// wantsState tells whether what SRS sends about the cockpit is useful (lock held).
func (a *Finder) wantsState() bool { return a.NeedSRS() || a.needXP() }

// readStates reads what SRS sends on this port, for as long as it is useful.
func (a *Finder) readStates(c *net.UDPConn, port int) {
	b := make([]byte, 65536)
	for {
		need := core.Locked(a.State, func() bool { return a.wantsState() && port == a.SrsPort && !a.Life.Over() })
		if !need {
			return
		}
		c.SetReadDeadline(time.Now().Add(config.Radio.SrsRead))
		n, _, err := c.ReadFromUDP(b)
		var s srs.State
		if err != nil || json.Unmarshal(b[:n], &s) != nil {
			continue
		}
		a.Under(func() { a.cockpit(s) })
	}
}

// cockpit takes the transponder and the radios of the cockpit from SRS (lock held).
func (a *Finder) cockpit(s srs.State) {
	if x := s.RadioInfo.IFF; x != nil && x.Control != 2 && a.Cfg.Source == "dcs" {
		code := x.Mode3
		if x.Status == 0 {
			code = -1
		}
		a.E.Regimes.SetXP(code, x.Status == 2)
		a.E.Transponder.SetModes(x.Mode1, x.Mode4)
	}
	if l := s.CockpitRadios(); len(l) > 0 && a.NeedSRS() {
		a.Sets, a.RadiosAt, a.RadioSrc = l, time.Now(), "SRS"
	}
}

// NeedSRS: flying in DCS, with no radio read from the cockpit (lock held).
func (a *Finder) NeedSRS() bool {
	return a.Cfg.Source == "dcs" && time.Since(a.LastOwn) < config.Dcs.Live && time.Since(a.LuaRadios) > config.Radio.LuaFresh
}

// needXP: ATC is waiting for a code or an ident (lock held). The port is only
// taken during that wait, so as not to get in the way of other panels.
func (a *Finder) needXP() bool {
	return a.Cfg.Source == "dcs" && time.Since(a.LastOwn) < config.Dcs.Live && (a.E.Regimes.WantXP() || a.Follower() && time.Since(a.Sharing.Sh.Grp.WantXP) < config.Transponder.Fresh)
}

// JoinSRS connects to the SRS server as soon as it is known (lock held). An
// address typed by hand is used if SRS is not connected to anything.
func (a *Finder) JoinSRS() {
	a.Sharing.Joining = a.Cfg.Shared
	a.Sharing.Leave()
	if a.Cfg.Group && (a.Cfg.GroupAddr != "" || !srs.GroupReady(a.Cfg.GroupCode)) {
		a.Sharing.Joining = false
		a.Sharing.SetShared()
		return
	}
	select {
	case a.Kick <- struct{}{}:
	default:
	}
}

func (a *Finder) FollowSRS() {
	for {
		var dir string
		var on bool
		a.Under(func() { on, dir = a.Cfg.Shared, a.SrsDir })
		if on {
			a.SrsFound(srs.Server(dir))
		}
		select {
		case <-a.Life.Done():
			return
		case <-a.Kick:
		case <-time.After(config.Radio.SrsFollow):
		}
	}
}

// SrsFound follows the server found, only if that was just asked for: Ogma never
// changes server on its own, it would be talking to other players.
func (a *Finder) SrsFound(at string) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Sharing.Found = at
	if !a.Sharing.Joining || !a.Cfg.Shared || at == "" && !a.Cfg.SrsManual {
		return
	}
	a.Sharing.Joining = false
	if at != "" {
		a.Cfg.SrsAddr, a.Cfg.SrsManual = at, false
		a.Save()
		log.Print("Shared: SRS server found")
	}
	a.Sharing.SetShared()
}
