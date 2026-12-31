package atc

import (
	"time"

	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
)

func (e *Engine) teach(p *Pilot, norm, in string, w int) {
	if e.Teach != nil && in != "" {
		svc := ""
		if station.IsSide(p.Svc) {
			svc = p.Svc
		}
		e.Teach(p, svc, norm, in, w)
	}
}

// notGot keeps a phrase to link to the next one.
func (e *Engine) notGot(p *Pilot, norm string) {
	if p.unclear = append(p.unclear, nlu.Unclear{Norm: norm, At: e.Now()}); len(p.unclear) > 2 {
		p.unclear = p.unclear[1:]
	}
}

// understood links the missed phrases to the one just understood.
func (e *Engine) understood(p *Pilot, in string) {
	for _, u := range p.unclear {
		if e.Now().Sub(u.At) < nlu.LessonDelay {
			e.teach(p, u.Norm, in, 1)
		}
	}
	p.unclear = nil
}

// objected removes what a learned phrase has just wrongly triggered.
func (e *Engine) objected(p *Pilot, in string) {
	if u := p.taught; u.In != "" && e.Now().Sub(u.At) < 25*time.Second && (in == "negative" || in == "disregard") {
		e.teach(p, u.Norm, u.In, -nlu.LessonSure)
	}
	p.taught = nlu.Taught{}
}
