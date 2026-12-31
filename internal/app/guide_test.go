package app

import (
	"html"
	"regexp"
	"testing"

	"ogma/assets"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

// Ogma must understand every phrase in the guide.
func TestGuide(t *testing.T) {
	re := regexp.MustCompile(`data-i="(\w*)" data-p="(\w*)" data-s="(\w*)"><b lang="en">([^<]+)</b>`)
	l := re.FindAllStringSubmatch(string(assets.Guide), -1)
	if len(l) < 60 {
		t.Fatal(len(l), "phrases")
	}
	for _, m := range l {
		p := calibPhrase{html.UnescapeString(m[4]), m[1], m[2], m[3]}
		if !p.check(p.text, "Colt 1-1", geo.Batumi) {
			e := atc.New(geo.Batumi)
			x := e.Pilot("own", "Colt 1-1")
			x.Phase = p.phase
			q := nlu.Parse(p.text, "Colt 1-1", e.Prior(x), geo.Batumi)
			t.Errorf("%q want %s: %s %.2f / %s", p.text, p.intent, q.Intent, q.Score, nlu.PickOrder(nlu.OrdersOf(p.svc), nlu.PlainText(p.text), 0.3))
		}
	}
}

// The French phrases too.
func TestGuideFrench(t *testing.T) {
	l := regexp.MustCompile(`data-f="(\w*)" data-p="(\w*)"(?: data-v="(\w+)")?><b lang="fr">([^<]+)</b>`).FindAllStringSubmatch(string(assets.Guide), -1)
	if len(l) < 15 {
		t.Fatal(len(l), "phrases")
	}
	for _, m := range l {
		text := html.UnescapeString(m[4])
		p := calibPhrase{french.FromFrench(text), m[1], m[2], m[3]}
		if m[3] != "" {
			p.text = french.FromFrenchSide(m[3], text)
		}
		if m[3] == "" && !french.IsFrench(text) || !p.check(p.text, "Colt 1-1", geo.Batumi) {
			t.Errorf("%q -> %q, want %s", text, p.text, m[1])
		}
	}
}
