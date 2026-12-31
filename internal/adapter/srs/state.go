package srs

import (
	"strconv"
)

// State is the state SRS sends to the control panels on this PC when it is
// connected to a server.
type State struct {
	RadioInfo struct {
		IFF *struct {
			Control int // 2: no transponder
			Status  int // 0 off, 1 on, 2 ident
			Mode1   int
			Mode3   int
			Mode4   bool
		}
		Unit   string
		Radios []struct {
			Name       string
			Freq       float64
			Modulation int
		}
	}
}

// CockpitRadios gives the radios in key order; the first one is the intercom.
func (s State) CockpitRadios() (out []CockpitRadio) {
	for i, r := range s.RadioInfo.Radios {
		if i == 0 {
			continue
		}
		name := r.Name
		if name == "" {
			name = "Radio " + strconv.Itoa(i)
		}
		// 2 intercom, 3 disabled, 5 satellite, 6 MIDS
		none := r.Modulation == 2 || r.Modulation == 3 || r.Modulation == 5 || r.Modulation == 6
		out = append(out, CockpitRadio{Name: name, MHz: r.Freq / 1e6, On: !none && r.Freq > 1e6, None: none})
	}
	for len(out) > 0 && out[len(out)-1].None {
		out = out[:len(out)-1]
	}
	return out
}
