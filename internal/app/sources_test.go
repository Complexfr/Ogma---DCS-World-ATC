package app

import (
	"testing"

	"ogma/internal/adapter/dcs"
)

// Lines taken from real DCS recordings (Tacview 1.9.6).
func TestTacviewReel(t *testing.T) {
	var a dcs.Acmi
	for _, s := range []string{
		"FileType=text/acmi/tacview", "0,Author=Nouveau Surnom", "0,ReferenceLongitude=36", "0,ReferenceLatitude=36",
		"101,T=5.1829208|5.4175968|3046.48|||5.5|584605.75|-380562.84|,Type=Air+FixedWing,Name=M-2000C,Pilot=Nouveau Surnom,Group=Aérien_g-1,AGL=3046.48",
		"102,T=9.342001|9.2440666|-0.04|||205,Type=Sea+Watercraft+AircraftCarrier,Name=CVN_75,Pilot=CVN",
	} {
		a.Line(s)
	}
	l, _ := a.Objects()
	if len(l) != 1 || l[0].Type != "M-2000C" || a.Author != l[0].Pilot || l[0].AGLm != 3046.48 || a.Delay != 0 {
		t.Fatalf("%+v %q", l, a.Author)
	}
	a.Line("0,PlaybackDelay=600.000000")
	if a.Delay != 600 {
		t.Fatal("delay ignored")
	}
	p := newApp(t.TempDir())
	if p.Link.LocalTac(l, "Autre") || !p.Link.LocalTac(l, a.Author) || p.Cfg.Source != "dcs" || !p.TacLive {
		t.Fatal("player's aircraft wrongly recognised")
	}
	if c, _, _ := p.Rights.DcsState(); c != "vert" {
		t.Fatal(c)
	}
	p.DcsLive = true
	if p.Link.LocalTac(l, a.Author) {
		t.Fatal("the Ogma link must keep priority")
	}
}
