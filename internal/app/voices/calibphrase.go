package voices

import (
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

// Calibration: you read known phrases, Ogma shows which ones it understands and
// keeps the recordings on this PC. They are used to tune the recognition to your
// real voice, and to check each setting.

type CalibPhrase struct{ Text, Intent, Phase, Svc string }

func (p CalibPhrase) Shown(field, call string) string {
	return strings.NewReplacer("{field}", field, "{call}", call).Replace(p.Text)
}

// Check says whether Ogma understands the phrase as it was heard.
func (p CalibPhrase) Check(heard, call string, f *geo.Airfield) bool {
	if p.Svc != "" {
		return nlu.PickOrder(nlu.OrdersOf(p.Svc), nlu.PlainText(heard), 0.3) == p.Intent
	}
	e := atc.New(f)
	x := e.Pilot("own", call)
	x.Phase = p.Phase
	q := nlu.Parse(heard, call, e.Prior(x), f)
	return q.Score >= config.Hearing.Heard && q.Intent == p.Intent
}
