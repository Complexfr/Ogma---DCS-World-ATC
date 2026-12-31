package atc_test

import (
	"fmt"
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/testkit"
	"ogma/internal/testkit/simkit"
)

func TestPresetContact(t *testing.T) {
	r := simkit.PresetRig(t)
	for _, svc := range []string{station.Ground, station.Tower, station.Approach, station.Civil} { // never with a civil controller
		p := &model.Pilot{Svc: svc}
		if s := r.E.On(p, station.Military); strings.Contains(s, "channel") || !strings.Contains(s, " on ") {
			t.Error(svc, s)
		}
	}
	p := r.E.SidePilot(station.Awacs)
	p.Svc = station.Awacs
	s := r.E.Carrier.BoatOn(p, station.Marshal)
	if !strings.HasPrefix(s, "contact Marshal, push channel ") {
		t.Fatal(s)
	}
	n := r.E.Push.Ch
	if f := testkit.HornetPresets[n-1]; f != r.E.Presets.Side[station.Marshal] {
		t.Error(n, f)
	}
	if fr := french.ToFrench("Colt 1-1, "+s+".", "Colt 1-1", nil); !strings.Contains(fr, "contactez Marshal, passez canal ") {
		t.Error(fr)
	}
	// Readback: silence. Wrong number: correction.
	r.Last = ""
	for _, x := range []string{"push channel " + phrase.SpellDigits(fmt.Sprint(n)) + ", Colt 1-1", fmt.Sprintf("channel %d, Colt 1-1", n)} {
		if r.E.HearSide(station.Awacs, x); r.Last != "" {
			t.Error(x, r.Last)
		}
	}
	r.E.HearSide(station.Awacs, "pushing channel 1, Colt 1-1")
	r.Want("negative, contact Marshal, push channel ")
	// The channel is wrong: the frequency, and never that channel again.
	r.E.HearSide(station.Awacs, "Colt 1-1, wrong preset, say frequency")
	r.Want("contact Marshal on 2")
	if s := r.E.Carrier.BoatOn(p, station.Marshal); strings.Contains(s, "channel") {
		t.Error("wrong channel given again", s)
	}
}

func TestPresetWords(t *testing.T) {
	r := simkit.PresetRig(t)
	p := r.E.SidePilot(station.Awacs)
	for s, fr := range map[string]bool{"negative preset": false, "I don't have that preset": false, "channel five is not good": false, "the preset is wrong": false, "say frequency": false,
		"what's the frequency for Marshal": false, "give me the frequency": false, "unable channel, request the frequency": false, "channel 5 is incorrect": false,
		"le preset n'est pas bon": true, "mauvais canal, donnez-moi la fréquence": true, "quelle est la fréquence": true, "le canal est faux": true, "je n'ai pas ce canal": true} {
		p.Svc, r.E.BadCh = station.Awacs, nil
		r.E.Carrier.BoatOn(p, station.Marshal)
		raw := ""
		if fr {
			raw = s
			s = french.FromFrench(s)
		}
		var q nlu.Parsed
		r.Last = ""
		if !r.E.PresetTalk(p, nlu.Normalize(s, "Colt 1-1", geo.Batumi, &q), s, raw) || !strings.Contains(r.Last, "contact Marshal on ") {
			t.Errorf("%q %q : %q", raw, s, r.Last)
		}
	}
	r.E.Carrier.BoatOn(p, station.Marshal)
	for _, s := range []string{"request bogey dope", "say TACAN channel", "Magic, Colt 1-1, picture", "inbound for landing", "leaving your frequency", "commencing", "no joy"} {
		var q nlu.Parsed
		if r.E.PresetTalk(p, nlu.Normalize(s, "Colt 1-1", geo.Batumi, &q), s, "") {
			t.Error("taken for a reply about the channel:", s)
		}
	}
}

// From military control to approach, then from one region to another.
func TestPresetMilitary(t *testing.T) {
	r := simkit.PresetRig(t)
	r.P.Svc = station.Military
	if s := r.E.On(r.P, station.Tower); !strings.Contains(s, "contact Batumi Tower, push channel 14") {
		t.Error(s) // 260: channel 14
	}
	if s := r.E.On(r.P, station.Approach); !strings.Contains(s, "Batumi Approach on ") {
		t.Error(s)
	}
	r.E.Presets = nil
	if s := r.E.On(r.P, station.Tower); !strings.Contains(s, "Batumi Tower on ") {
		t.Error("option off", s)
	}
}

// A player on another PC has the channels of their own aircraft, not the host's.
func TestPresetGuest(t *testing.T) {
	r := simkit.PresetRig(t)
	r.E.Guest = true
	if r.E.Channels() != nil {
		t.Error("host's channels given to a guest")
	}
	r.E.Presets.Types = map[string][][]float64{"FA-18C_hornet": {{250}}}
	if l := r.E.Channels(); len(l) != 1 {
		t.Error(l)
	}
}
