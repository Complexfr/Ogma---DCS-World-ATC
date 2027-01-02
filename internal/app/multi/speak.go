package multi

import (
	"slices"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/voice"
	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/ambiance"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// AirTalk lets every player hear the other aircraft's exchanges, phrase by phrase,
// to leave room for whoever is calling (lock held).
func (s *Shared) AirTalk(now time.Time) {
	a := s.A
	if !s.Active() {
		s.Talks = nil
		return
	}
	peers := s.Net.Peers()
	flesh := func(t *traffic.Track) bool {
		return t.ID == a.OwnID || slices.ContainsFunc(peers, func(p srs.Peer) bool { return (&Seat{Peer: p}).is(traffic.Obs{ID: t.ID, Pilot: t.Pilot}) })
	}
	engines := []*atc.Engine{}
	if a.E.Tr.Own != nil {
		engines = append(engines, a.E)
	}
	for _, x := range s.Seats {
		if e := s.engine(x); !slices.Contains(engines, e) {
			engines = append(engines, e)
		}
	}
	done := map[*geo.Airfield]bool{}
	for _, e := range engines {
		s.Talks = ambiance.Talks(s.Talks, e.Banter.Chatter(!a.Cfg.Chatter || done[e.F], flesh), now)
		done[e.F] = true
	}
	taken := map[string]bool{} // only one exchange at a time per position
	for _, k := range s.Talks {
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
	if s.Grp != nil {
		k.Lines = k.Lines[1:]
		k.Next = now.Add(time.Duration(len(x.Text))*70*time.Millisecond + config.Multi.Pause)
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
			if station.On(fs, t.MHz()) && !slices.Contains(to, c) {
				to = append(to, c)
			}
		}
	}
	if slices.ContainsFunc(to, func(c call) bool { return s.Net.Busy(c.on.Hz) || s.Net.Queued(c.on) > 0 }) {
		return // someone is talking
	}
	k.Lines = k.Lines[1:]
	if len(to) == 0 {
		k.Next = now.Add(config.Multi.Silent) // said to nobody, without a voice
		return
	}
	s.A.LogLine("autre", x.Text, x.Who)
	k.Busy = true
	left := len(to)
	for _, c := range to {
		s.speak(c.side, c.on, x.Text, x.Voice, nil, func() {
			if left--; left == 0 {
				k.Busy, k.Next = false, time.Now().Add(config.Multi.Next)
			}
		})
	}
}

// Say transmits the ATC reply to a player (lock held).
func (s *Shared) Say(x *Seat, p *model.Pilot, text string) {
	if s.Grp != nil {
		s.GroupSay(x, p, text)
		return
	}
	a, e := s.A, s.engine(x)
	if !x.Host {
		a.LogLine("atc", text, "à "+x.Peer.Name)
	}
	if x.chat != "" && time.Since(x.chatAt) < config.Chat.Fresh {
		dcs.ChatBack(x.chat, text)
	}
	fs := e.SvcFreqs(p)
	in := func(t srs.Tuning) bool {
		return station.On(fs, t.MHz())
	}
	on, l := srs.Tuning{}, s.ears(x)
	switch i := slices.IndexFunc(l, in); {
	case in(x.on) && (len(l) == 0 || slices.Contains(l, x.on)):
		on = x.on
	case i >= 0:
		on = l[i]
	case x.on.Hz > 0 && in(x.on):
		on = x.on
	default:
		if now := time.Now(); x.chat == "" && now.Sub(x.missed) > config.Multi.MissedEvery {
			x.missed = now
			a.LogLine("info", x.Peer.Name+" n'écoute pas "+e.Station(p, p.Svc)+", "+desk.SvcFreq(e.State, p)+".", "")
		}
		return
	}
	nth := p.Msgs
	if a.Syn == nil { // the message is only shown
		p.Airing(nth, time.Now())
		p.Aired(nth, time.Now())
	}
	s.speak(x.Peer.Coalition, on, text, e.Banter.VoiceOf(p), func() { p.Airing(nth, time.Now()) }, func() {
		p.LastAt = time.Now()
		if p.Aired(nth, p.LastAt); x.Host {
			a.Reviews.Spoke(p)
		}
	})
}

// speak queues a message on a frequency. begin, if any, runs when it starts to be heard, done at its end,
// both with the lock held.
func (s *Shared) speak(side int, on srs.Tuning, text string, who int, begin, done func()) {
	a := s.A
	s.Net.Say(side, on, func() []float32 {
		syn, c := a.Speaks()
		if syn == nil {
			return nil
		}
		s.voice.Lock()
		defer s.voice.Unlock()
		pcm, rate := syn.Speak(text, who, float32(c.Speed))
		return voice.Resample(pcm, rate, srs.Rate)
	}, func() {
		if begin != nil {
			a.Under(func() {
				if a.Sh == s { // not left while it waited for the lock
					begin()
				}
			})
		}
	}, func() {
		a.Under(done)
	})
}

// atisOn reads the ATIS in a loop as long as a player is listening to it.
func (s *Shared) atisOn(t srs.Tuning, side int, now time.Time) {
	r := s.runs[t]
	if r == nil {
		r = &atisRun{}
		s.runs[t] = r
	}
	if r.busy || now.Before(r.next) || s.A.Syn == nil {
		return
	}
	f := atisField(s.A.E.F.Map, t.MHz(), s.A.E.F)
	e := s.A.E
	if f.Main() != e.F.Main() {
		if e = s.atis[f]; e == nil {
			e = atc.New(f)
			s.atis[f] = e
		}
		e.Share(s.A.E)
	}
	_, text := e.CurrentAtis()
	r.busy = true
	s.speak(side, t, text, e.Banter.VoiceOf(&model.Pilot{Svc: "atis"}), nil, func() { r.busy, r.next = false, time.Now().Add(config.Multi.AtisGap) })
}
