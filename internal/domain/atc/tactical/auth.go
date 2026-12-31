// Package tactical has the military positions: AWACS, interception, range, raids, missions, restricted zones.
package tactical

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/station"
)

// Codes is the military authentication.
type Codes struct {
	*desk.Desk

	Auth      model.Auth // military authentication
	AuthState model.AuthState
}

const (
	authWait  = 30 * time.Second
	authGood  = time.Hour
	authMute  = 3 * time.Minute
	authTries = 3
)

var (
	reAuthNo = regexp.MustCompile(`\b(unable|negative|impossible|negatif|no table|no codes?|pas de table)\b`)
)

var ramrods = strings.Fields("BLACKHORSE BACKGROUND DUPLICATES IMPORTANCE WORKPLACES BLACKSMITH PALINDROME CUMBERLAND TRAMPOLINE BANKRUPTCY FLASHPOINT PATHFINDER FORMIDABLE GUNPOWDERS AFTERSHOCK CORNFLAKES BIRTHPLACE DESPICABLY HYPNOTIZED LUMBERJACK COMPATIBLE")

var signs = strings.Fields("thunder flash granite harbor lantern copper saddle winter falcon marble anchor timber desert silver hammer canyon ribbon planet garden castle")

// NewAuth draws random codes, keeping the player's choices.
func NewAuth(a model.Auth) model.Auth {
	var rows []string
	for range 25 {
		l := []byte("ABCDEFGHIJKLMNOPQRSTUVWXY")
		for i := len(l) - 1; i > 0; i-- {
			j := model.PickInt(i + 1)
			l[i], l[j] = l[j], l[i]
		}
		rows = append(rows, string(l))
	}
	a.Table = strings.Join(rows, "\n")
	a.Ramrod = ramrods[model.PickInt(len(ramrods))]
	i := model.PickInt(len(signs))
	a.Sign, a.Reply = signs[i], signs[(i+1+model.PickInt(len(signs)-1))%len(signs)]
	a, _ = a.Normal()
	return a
}

func authKey(svc string) string {
	if svc == station.Awacs || svc == station.Jtac || svc == station.Military {
		return svc
	}
	return ""
}

// authHear runs before the request: true if the message is fully handled. why
// explains a silence. again resumes the request once the pilot is identified.
func (e *Codes) AuthHear(p *model.Pilot, svc, raw, intent string, again func()) (done bool, why string) {
	key := authKey(svc)
	if key == "" || !e.Auth.On {
		return false, ""
	}
	s := &e.AuthState
	if s.Ok == nil {
		s.Ok, s.Mute = map[string]time.Time{}, map[string]time.Time{}
	}
	now, t := e.Now(), model.AuthText(raw)
	if now.Before(s.Mute[key]) {
		if intent == "mayday" {
			return false, ""
		}
		return true, "authentification ratée 3 fois, cette station t'ignore encore " + fmt.Sprint(int(s.Mute[key].Sub(now).Minutes())+1) + " min"
	}
	if ch := e.Auth.Asked(t); ch != "" && !(s.Wait != nil && e.Auth.Match(t, s.Wait.Want)) {
		if r := e.Auth.Answer(ch); r != "" {
			e.Say(p, "", "", "I authenticate %s", e.Auth.SaidAs(r))
		} else {
			e.Say(p, "", "", "invalid challenge, check your codes")
		}
		return true, ""
	}
	if w := s.Wait; w != nil && w.Key == key {
		switch {
		case e.Auth.Match(t, w.Want):
			s.Wait, s.Ok[key] = nil, now
			if w.Resume == nil {
				e.Say(p, "", "", "authentication correct")
				return true, ""
			}
			n := p.LastAt
			p.Pre = "authentication correct, "
			w.Resume()
			if p.Pre != "" && p.LastAt.Equal(n) { // the request did not call for a reply
				p.Pre = ""
				e.Say(p, "", "", "authentication correct")
			}
			p.Pre = ""
			return true, ""
		case intent == "mayday":
			return false, ""
		case intent == "sayagain":
			e.Say(p, "", "", "I say again, %s", model.StripAgain(p.Last))
			return true, ""
		case reAuthNo.MatchString(t):
			s.Wait = nil
			e.Say(p, "", "", "unable to continue without authentication, remain clear, call when ready to authenticate")
			return true, ""
		}
		e.authFail(p, "negative, ")
		return true, ""
	}
	if at, ok := s.Ok[key]; ok && now.Sub(at) < authGood {
		return false, ""
	}
	switch intent {
	case "", "ack", "sayagain", "radiocheck", "leave", "mayday", "pan", "affirm", "negative":
		return false, ""
	}
	e.authAsk(p, key, "", 0, again)
	return true, ""
}

func (e *Codes) authAsk(p *model.Pilot, key, pre string, tries int, again func()) {
	ch, said := e.Auth.Challenge()
	e.AuthState.Wait = &model.Challenge{P: p, Key: key, Want: e.Auth.Answer(ch), Tries: tries, Resume: again}
	e.Say(p, "auth", "", "%sauthenticate %s", pre, said)
}

func (e *Codes) authFail(p *model.Pilot, pre string) {
	w := e.AuthState.Wait
	if w.Tries++; w.Tries >= authTries {
		e.AuthState.Wait, e.AuthState.Mute[w.Key] = nil, e.Now().Add(authMute)
		e.Say(p, "", "", "authentication failed, remain clear, out")
		return
	}
	e.authAsk(p, w.Key, pre, w.Tries, w.Resume)
}

// authTick repeats a challenge left unanswered for 30 seconds.
func (e *Codes) AuthTick() {
	w := e.AuthState.Wait
	switch {
	case w == nil:
	case !e.Auth.On || w.P.Svc != w.Key:
		e.AuthState.Wait = nil
	case e.Now().Sub(w.P.LastAt) > authWait:
		e.authFail(w.P, "no reply, ")
	}
}
