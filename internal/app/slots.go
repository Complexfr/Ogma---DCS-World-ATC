package app

import (
	"math"
	"slices"

	"ogma/internal/domain/atc/flightdata"
	"ogma/internal/domain/atc/model"
)

// slots lists the slots of all players (lock held).
func (s *Shared) slots() []flightdata.SlotView {
	l := []flightdata.SlotView{}
	for _, x := range s.seats {
		e := s.engine(x)
		for _, p := range e.Pilots {
			if e.Slotter.Slots && e.Slotted(p) {
				l = append(l, flightdata.SlotView{Name: p.Callsign, At: e.Clock(p.Slot.At).Format("15:04"), Arr: p.Slot.Arr, Hot: p.Phase == model.PhHold && p.Pending != "", In: int(math.Ceil(p.Slot.At.Sub(e.Now()).Minutes())), At0: e.F.Name, T: p.Slot.At})
			}
		}
	}
	slices.SortFunc(l, func(a, b flightdata.SlotView) int { return a.T.Compare(b.T) })
	return l
}
