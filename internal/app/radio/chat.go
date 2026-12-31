// Package radio passes messages between the pilot, the crew and the controllers.
package radio

import (
	"slices"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/app/core"
	"ogma/internal/app/multi"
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
	for range a.Life.Every(time.Second) {
		a.Mu.Lock()
		if a.Sharing.Sh != nil || a.Paused || a.E.Tr.Own == nil {
			wait = nil
			a.Mu.Unlock()
			continue
		}
		epoch, e, now := a.Epoch, a.E, a.E.Now()
		wait = ambiance.Talks(wait, e.Banter.Chatter(!a.Cfg.Chatter, nil), now)
		busy := func() bool {
			return a.Life.Over() || a.RxSvc != "" || len(a.Speech) > 0 || a.Talking || a.CalibRec > 0 || a.Epoch != epoch || a.E != e
		}
		quiet := time.Since(a.Own().LastAt) > 6*time.Second && time.Since(a.Own().TalkAt) > 6*time.Second
		if a.Syn == nil || busy() || !quiet {
			a.Mu.Unlock()
			continue
		}
		i := slices.IndexFunc(wait, func(k *model.Talk) bool {
			p := *a.Own()
			p.Svc = k.Svc
			return k.F == e.F && !now.Before(k.At) && a.Reaches(&p)
		})
		if i < 0 {
			a.Mu.Unlock()
			continue
		}
		l := wait[i].Lines
		wait = slices.Delete(wait, i, i+1)
		syn, c := a.Syn, a.Cfg
		a.Mu.Unlock()
		for _, x := range l {
			pcm, rate := syn.Speak(x.Text, x.Voice, float32(c.Speed)*1.05)
			a.Mu.Lock()
			stop := busy()
			if !stop {
				a.LogLine("autre", x.Text, x.Who)
			}
			a.Mu.Unlock()
			if stop {
				break
			}
			cut := false
			desktop.PlayPCM(c.Out, desktop.Radio(pcm, max(rate, 1), c.Volume*0.75, c.Radio), rate, func() bool {
				a.Mu.Lock()
				defer a.Mu.Unlock()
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
