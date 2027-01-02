package radio

import (
	"fmt"
	"log"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/multi"
	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/station"
)

// Radio passes messages between the pilot and the controllers.
type Radio struct {
	*core.Base
	Reviews  *logs.Reviews
	Recorder *logs.Recorder
	Field    *cockpit.Field
	Sharing  *multi.Sharing
	Recorded *Recorded

	ChatAt time.Time // last chat message
	ChatID string    // player to answer in the chat
}

// Emit plays an ATC message to the player on this PC (lock held).
func (a *Radio) Emit(p *model.Pilot, text string) {
	a.Last.Answer = time.Now()
	if a.Sharing.Sh != nil && a.Sharing.Sh.Grp != nil { // friends on the same frequency hear it too
		a.Sharing.Sh.GroupSay(a.Sharing.Sh.HostSeat(), p, text)
	}
	if !a.Alone() { // the host hears ATC through SRS, like the others
		svc := p.Svc
		if svc == "" {
			svc = station.Tower
		}
		a.Add("atc", text, "")
		a.Subtitle(a.E.Shown(p, svc), text, 'a', core.ReadTime(text))
		a.Sharing.Sh.Say(a.Sharing.Sh.HostSeat(), p, text)
		return
	}
	if !a.Reaches(p) {
		if now := time.Now(); now.Sub(a.Missed) > config.Talk.MissedEvery {
			a.Missed = now
			a.Add("info", fmt.Sprintf("%s%s émet sur %s, tu n'es pas sur cette fréquence.", a.E.Station(p, p.Svc), "", desk.SvcFreq(a.E.State, p)), "")
		}
		return
	}
	a.Add("atc", text, "")
	if a.ChatID != "" && time.Since(a.ChatAt) < config.Chat.Fresh {
		dcs.ChatBack(a.ChatID, text)
	}
	svc := p.Svc
	if svc == "" {
		svc = station.Tower
	}
	who := a.E.Shown(p, svc)
	if a.Syn == nil { // without the voices, the subtitle is enough
		p.Airing(p.Msgs, a.E.Now())
		p.Aired(p.Msgs, a.E.Now())
		a.Subtitle(who, text, 'a', core.ReadTime(text))
		p.LastAt = a.E.Now()
		a.Reviews.Spoke(p)
	}
	select {
	case a.Speech <- core.Speech{P: p, Nth: p.Msgs, Who: who, Text: text, Epoch: a.Epoch}:
	default:
	}
}

// Transmit gives a message to the position listening (lock held).
func (a *Radio) Transmit(text string, tuned []float64, on bool) {
	if a.Follower() {
		if why := a.Sharing.Sh.ToLead(text, tuned, on); why != "" {
			a.Log[len(a.Log)-1].Lost = why
			a.Subtitle("", "Non reçu : "+why, 'r', config.Subtitles.Short)
		}
		return
	}
	a.Recorder.RecSaid(text, tuned, on)
	before := a.E.F
	defer func() {
		if a.E.F != before {
			a.Field.Called = true
		}
	}()
	if on {
		a.Field.Remap(tuned)
	}
	p := a.Own()
	a.HeardNote = ""
	text = a.E.English(text)
	if !on {
		a.E.OnAir = false
		if svc := a.E.Addressed(text); svc != "" {
			if why := a.E.HearSide(svc, text); why != "" {
				a.Log[len(a.Log)-1].Lost = why
				a.Subtitle("", "Non reçu : "+why, 'r', config.Subtitles.Short)
			}
			return
		}
		p.Svc = ""
		a.E.Hear(p, text)
		return
	}
	why := "radio du cockpit éteinte"
	if len(tuned) > 0 {
		why = a.E.Receive(p, text, tuned)
	}
	if len(tuned) > 0 && why != "" && a.Recorded.onAtis(tuned) {
		why = "l'ATIS est un enregistrement, il n'écoute pas"
	}
	if why != "" { // radio silence, as in real life: only the window says so
		a.Log[len(a.Log)-1].Lost = why
		a.HeardNote, a.HeardAt = why, time.Now()
		a.Subtitle("", "Non reçu : "+why, 'r', config.Subtitles.Short)
		log.Print("not received: ", why)
	}
}
