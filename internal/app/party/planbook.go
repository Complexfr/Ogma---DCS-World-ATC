package party

import (
	"slices"
	"strings"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/phrase"
)

type planBook struct {
	Mine *model.Filed   `json:"mine"`
	Got  []*model.Filed `json:"got"`
}

// PlanOf finds the plan received from a player, by name or callsign.
func (b *planBook) PlanOf(m string, names []string) *model.Filed {
	for _, by := range []func(model.Plan) string{func(p model.Plan) string { return p.Pilot }, func(p model.Plan) string { return p.Call }} {
		for _, f := range b.Got {
			k := phrase.RadioName(by(f.Plan))
			if f.Plan.Map == m && len(k) > 2 && slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(phrase.RadioName(n), k) }) {
				return f
			}
		}
	}
	return nil
}
