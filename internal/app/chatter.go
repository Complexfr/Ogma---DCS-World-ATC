package app

import (
	"math"
	"slices"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/srs"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/ambiance"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// ambiance plays these exchanges when the frequency is free. A message for the
// player, or their own transmission, cuts them off. In Shared mode, see airTalk.
func (a *App) ambiance() {
	var wait []*model.Talk
	for range time.Tick(time.Second) {
		a.mu.Lock()
		if a.sh != nil || a.paused || a.e.Tr.Own == nil {
			wait = nil
			a.mu.Unlock()
			continue
		}
		epoch, e, now := a.epoch, a.e, a.e.Now()
		wait = ambiance.Talks(wait, e.Banter.Chatter(!a.cfg.Chatter, nil), now)
		busy := func() bool {
			return a.rxSvc != "" || len(a.speech) > 0 || a.talking || a.calibRec > 0 || a.epoch != epoch || a.e != e
		}
		quiet := time.Since(a.own().LastAt) > 6*time.Second && time.Since(a.own().TalkAt) > 6*time.Second
		if a.syn == nil || busy() || !quiet {
			a.mu.Unlock()
			continue
		}
		i := slices.IndexFunc(wait, func(k *model.Talk) bool {
			p := *a.own()
			p.Svc = k.Svc
			return k.F == e.F && !now.Before(k.At) && a.reaches(&p)
		})
		if i < 0 {
			a.mu.Unlock()
			continue
		}
		l := wait[i].Lines
		wait = slices.Delete(wait, i, i+1)
		syn, c := a.syn, a.cfg
		a.mu.Unlock()
		for _, x := range l {
			pcm, rate := syn.Speak(x.Text, x.Voice, float32(c.Speed)*1.05)
			a.mu.Lock()
			stop := busy()
			if !stop {
				a.logLine("autre", x.Text, x.Who)
			}
			a.mu.Unlock()
			if stop {
				break
			}
			cut := false
			desktop.PlayPCM(c.Out, desktop.Radio(pcm, max(rate, 1), c.Volume*0.75, c.Radio), rate, func() bool {
				a.mu.Lock()
				defer a.mu.Unlock()
				cut = busy()
				return cut
			})
			if cut {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
}

// airTalk lets every player hear the other aircraft's exchanges, phrase by phrase,
// to leave room for whoever is calling (lock held).
func (s *Shared) airTalk(now time.Time) {
	a := s.a
	if !s.active() {
		s.talks = nil
		return
	}
	peers := s.net.Peers()
	flesh := func(t *traffic.Track) bool {
		return t.ID == a.ownID || slices.ContainsFunc(peers, func(p srs.Peer) bool { return (&seat{peer: p}).is(traffic.Obs{ID: t.ID, Pilot: t.Pilot}) })
	}
	engines := []*atc.Engine{}
	if a.e.Tr.Own != nil {
		engines = append(engines, a.e)
	}
	for _, x := range s.seats {
		if e := s.engine(x); !slices.Contains(engines, e) {
			engines = append(engines, e)
		}
	}
	done := map[*geo.Airfield]bool{}
	for _, e := range engines {
		s.talks = ambiance.Talks(s.talks, e.Banter.Chatter(!a.cfg.Chatter || done[e.F], flesh), now)
		done[e.F] = true
	}
	taken := map[string]bool{} // only one exchange at a time per position
	for _, k := range s.talks {
		seat := k.F.Name + k.Svc
		if now.Before(k.At) || taken[seat] || len(k.Lines) == 0 {
			continue
		}
		taken[seat] = true
		if k.Busy || now.Before(k.Next) || slices.ContainsFunc(engines, func(e *atc.Engine) bool { return e.F == k.F && e.Banter.InTalk(k.Svc, now) }) {
			continue
		}
		s.airLine(k, peers, now)
	}
}

// airLine transmits the next phrase on the monitored frequencies (lock held).
func (s *Shared) airLine(k *model.Talk, peers []srs.Peer, now time.Time) {
	x, fs := k.Lines[0], k.F.Freqs(k.Svc)
	if s.grp != nil {
		k.Lines = k.Lines[1:]
		k.Next = now.Add(time.Duration(len(x.Text))*70*time.Millisecond + time.Second)
		m := srs.GroupMsg{T: srs.SaidATC, F: fs, Text: x.Text, Who: x.Who, Svc: k.Svc, Voice: x.Voice, Mood: 1}
		s.cast(m)
		s.groupPlay(m, false)
		return
	}
	type call struct {
		side int
		on   srs.Tuning
	}
	var to []call
	for _, p := range peers {
		for _, t := range s.tuned(p) {
			c := call{p.Coalition, t}
			if slices.ContainsFunc(fs, func(v float64) bool { return math.Abs(v-t.MHz()) < 0.012 }) && !slices.Contains(to, c) {
				to = append(to, c)
			}
		}
	}
	if slices.ContainsFunc(to, func(c call) bool { return s.net.Busy(c.on.Hz) || s.net.Queued(c.on) > 0 }) {
		return // someone is talking
	}
	k.Lines = k.Lines[1:]
	if len(to) == 0 {
		k.Next = now.Add(4 * time.Second) // said to nobody, without a voice
		return
	}
	s.a.logLine("autre", x.Text, x.Who)
	k.Busy = true
	left := len(to)
	for _, c := range to {
		s.speak(c.side, c.on, x.Text, x.Voice, func() {
			if left--; left == 0 {
				k.Busy, k.Next = false, time.Now().Add(300*time.Millisecond)
			}
		})
	}
}
