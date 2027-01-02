// Package radio passes messages between the pilot, the crew and the controllers.
package radio

import (
	"slices"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/app/core"
	"ogma/internal/app/multi"
	"ogma/internal/config"
	"ogma/internal/domain/atc/ambiance"
	"ogma/internal/domain/atc/model"
)

// Chat makes the other aircraft heard.
type Chat struct {
	*core.Base
	Sharing *multi.Sharing
}

// Ambiance plays these exchanges when the frequency is free. A message for the
// player, or their own transmission, cuts them off. In Shared mode, see airTalk.
func (a *Chat) Ambiance() {
	var wait []*model.Talk
	for range a.Life.Every(config.Chat.Every) {
		var l []model.Line
		var busy func() bool
		a.Under(func() { wait, l, busy = a.nextTalk(wait) })
		if len(l) > 0 {
			a.playTalk(l, busy)
		}
	}
}

// nextTalk adds the new conversations to those waiting, and takes one to play if the
// frequency is quiet. busy tells, under the lock, that it must be cut (lock held).
func (a *Chat) nextTalk(wait []*model.Talk) (left []*model.Talk, l []model.Line, busy func() bool) {
	if a.Sharing.Sh != nil || a.Paused || a.E.Tr.Own == nil {
		return nil, nil, nil
	}
	epoch, e, now := a.Epoch, a.E, a.E.Now()
	wait = ambiance.Talks(wait, e.Banter.Chatter(!a.Cfg.Chatter, nil), now)
	busy = func() bool {
		return a.AirBusy() || a.Epoch != epoch || a.E != e
	}
	quiet := time.Since(a.Own().LastAt) > config.Chat.Quiet && time.Since(a.Own().TalkAt) > config.Chat.Quiet
	if a.Syn == nil || busy() || !quiet {
		return wait, nil, nil
	}
	i := slices.IndexFunc(wait, func(k *model.Talk) bool {
		p := *a.Own()
		p.Svc = k.Svc
		return k.F == e.F && !now.Before(k.At) && a.Reaches(&p)
	})
	if i < 0 {
		return wait, nil, nil
	}
	l = wait[i].Lines
	return slices.Delete(wait, i, i+1), l, busy
}

// playTalk plays a conversation, and stops as soon as the frequency is busy.
func (a *Chat) playTalk(l []model.Line, busy func() bool) {
	syn, c := a.Speaks()
	if syn == nil {
		return
	}
	for _, x := range l {
		pcm, rate := syn.Speak(x.Text, x.Voice, float32(c.Speed)*1.05)
		if stop := core.Locked(a.State, func() bool {
			if busy() {
				return true
			}
			a.LogLine("autre", x.Text, x.Who)
			return false
		}); stop {
			return
		}
		cut := false
		desktop.PlayPCM(c.Out, desktop.Radio(pcm, max(rate, 1), c.Volume*0.75, c.Radio), rate, func() bool {
			a.Mu.Lock()
			defer a.Mu.Unlock()
			cut = busy()
			return cut
		})
		if cut || !a.Life.Pause(config.Chat.Pause) {
			return
		}
	}
}
