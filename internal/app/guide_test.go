package app

import (
	"html"
	"regexp"
	"testing"

	"ogma/assets"
	"ogma/internal/app/voices"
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
		p := voices.CalibPhrase{Text: html.UnescapeString(m[4]), Intent: m[1], Phase: m[2], Svc: m[3]}
		if !p.Check(p.Text, "Colt 1-1", geo.Batumi) {
			e := atc.New(geo.Batumi)
			x := e.Pilot("own", "Colt 1-1")
			x.Phase = p.Phase
			q := nlu.Parse(p.Text, "Colt 1-1", e.Prior(x), geo.Batumi)
			t.Errorf("%q want %s: %s %.2f / %s", p.Text, p.Intent, q.Intent, q.Score, nlu.PickOrder(nlu.OrdersOf(p.Svc), nlu.PlainText(p.Text), 0.3))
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
		p := voices.CalibPhrase{Text: french.FromFrench(text), Intent: m[1], Phase: m[2], Svc: m[3]}
		if m[3] != "" {
			p.Text = french.FromFrenchSide(m[3], text)
		}
		if m[3] == "" && !french.IsFrench(text) || !p.Check(p.Text, "Colt 1-1", geo.Batumi) {
			t.Errorf("%q -> %q, want %s", text, p.Text, m[1])
		}
	}
}
