package multi

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/app/core"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// hear understands a voice message and passes it to the player's engine.
func (s *Shared) hear(t srs.Talk) {
	rec, from, l, on := s.caller(t)
	if from == nil || rec == nil || len(t.Pcm) < srs.Rate*6/10 {
		return // not for ATC: nothing is transcribed or kept
	}
	start := time.Now()
	text := strings.TrimSpace(rec.Raw(t.Pcm, srs.Rate))
	if text == "" {
		return
	}
	note := fmt.Sprintf("%.1f s · %s", time.Since(start).Seconds(), station.Mhz(l))
	meta := analysis.MeasureVoice(t.Pcm, srs.Rate, t.At)
	s.Message(*from, text, note, l, on, "", &meta)
}

// caller finds who speaks to ATC, nil if nobody does, and on which of its frequencies. The player of this PC is not
// heard here if another program owned their voice when they began: that program brings the message.
func (s *Shared) caller(t srs.Talk) (rec core.Recogniser, from *srs.Peer, l []float64, on srs.Tuning) {
	s.A.Mu.Lock()
	defer s.A.Mu.Unlock()
	if !s.Active() {
		return
	}
	rec = s.A.Rec
	for _, x := range t.On {
		if x.Mod <= 1 && AtcFreq(s.A.E, x.MHz()) {
			l = append(l, x.MHz())
			if on.Hz == 0 {
				on = x
			}
		}
	}
	for _, p := range s.Net.Peers() {
		if p.ClientGuid == t.Guid && len(l) > 0 && !(s.A.isHost(p) && s.A.Lent(t.At)) {
			from = &p
			// Out of range or on the ATIS, nobody is listening: do not transcribe anything.
			x := s.Seat(p)
			s.remap(x, l)
			if len(s.engine(x).Listeners(l)) == 0 {
				from = nil
			}
		}
	}
	return
}

// Message handles what a player said or wrote.
func (s *Shared) Message(p srs.Peer, text, note string, l []float64, on srs.Tuning, chat string, m *analysis.VoiceMeta) {
	a, mine := s.A, false
	a.Under(func() {
		if !s.Active() {
			return
		}
		switch x := s.Seat(p); {
		case x.Host && s.withHost(p):
			s.used(x, on, chat)
			s.crewSaid(p, text, note, l, len(l) > 0)
		case x.Host:
			mine = !a.Above.ControlSaid(text, l)
			s.used(x, on, chat)
		default:
			s.Said(p, text, note, l, on, chat, m)
		}
	})
	if mine { // the player of this Ogma: HearVoice takes the lock itself
		a.Above.HearVoice(text, note, l, len(l) > 0, m)
	}
}

// used remembers where a player has just spoken from.
func (s *Shared) used(x *Seat, on srs.Tuning, chat string) {
	x.Talked = time.Now()
	if on.Hz > 0 {
		x.on = on
	}
	if chat != "" {
		x.chat, x.chatAt = chat, time.Now()
	}
}

// remap puts a player on the right map based on their frequency. The map found
// applies to everyone (lock held).
func (s *Shared) remap(x *Seat, l []float64) {
	a := s.A
	if x.Host {
		a.Field.Remap(l)
		return
	}
	if x.Eng.Remap(l) && !a.E.Theatre.Sure && a.Cfg.Source == "dcs" && a.Cfg.Field == "" {
		a.E.Theatre = x.Eng.Theatre
		if a.E.Vectors.Follow() {
			a.Field.FieldChanged()
		}
	}
}

// Said passes what a player said to their engine; why tells why nobody received it
// (lock held).
func (s *Shared) Said(p srs.Peer, text, note string, l []float64, on srs.Tuning, chat string, m *analysis.VoiceMeta) (why string) {
	a, x := s.A, s.Seat(p)
	s.used(x, on, chat)
	if x.Host {
		return s.crewSaid(p, text, note, l, len(l) > 0)
	}
	a.LogLine("joueur", text, p.Name+" · "+note)
	s.remap(x, l)
	e, me := x.Eng, x.Eng.Pilots["own"]
	text = e.English(text)
	if m != nil {
		e.Began = m.At
		defer func() { e.Began = time.Time{} }()
	}
	if c := desk.LearnCall(text); c != "" && !slices.Contains(me.Names, c) {
		me.Names = append(slices.Clip(me.Names[:min(len(me.Names), 5)]), c)
	}
	if len(l) > 0 {
		k := len(a.Log) - 1
		why = e.Receive(me, text, l)
		if k < len(a.Log) {
			a.Log[k].Lost = why
		}
		return
	}
	if svc := e.Addressed(text); svc != "" {
		return e.HearSide(svc, text)
	}
	me.Svc = ""
	e.Hear(me, text)
	return
}

// Chat handles a game chat message written by another player.
func (s *Shared) Chat(name, id, text string) {
	if s.Grp != nil {
		return // each friend has their own Ogma, the other players are not listened to
	}
	p := srs.Peer{Name: name}
	var l []float64
	s.A.Under(func() {
		for _, x := range s.Net.Peers() {
			if traffic.PilotKey(x.Name) == traffic.PilotKey(name) {
				p = x
				for _, t := range s.tuned(x) {
					l = append(l, t.MHz())
				}
			}
		}
	})
	s.Message(p, text, "chat du jeu", l, srs.Tuning{}, id, nil)
}

// tuned lists the ATC frequencies set on a player's radios (lock held).
func (s *Shared) tuned(p srs.Peer) (l []srs.Tuning) {
	if p.RadioInfo == nil {
		return nil
	}
	for _, r := range p.RadioInfo.Radios {
		if t := (srs.Tuning{Hz: r.Freq, Mod: r.Mod}); r.Freq > 1e6 && r.Mod <= 1 && AtcFreq(s.A.E, t.MHz()) && !slices.Contains(l, t) {
			l = append(l, t)
		}
	}
	return
}
