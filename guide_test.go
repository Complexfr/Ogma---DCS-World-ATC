package main

import (
	"html"
	"regexp"
	"testing"
)

// Chaque phrase du guide doit être comprise par Ogma.
func TestGuide(t *testing.T) {
	re := regexp.MustCompile(`data-i="(\w*)" data-p="(\w*)" data-s="(\w*)"><b lang="en">([^<]+)</b>`)
	l := re.FindAllStringSubmatch(string(guideHTML), -1)
	if len(l) < 60 {
		t.Fatal(len(l), "phrases")
	}
	for _, m := range l {
		p := calibPhrase{html.UnescapeString(m[4]), m[1], m[2], m[3]}
		if !p.check(p.text, "Colt 1-1", batumi) {
			e := newEngine(batumi)
			x := e.Pilot("own", "Colt 1-1")
			x.Phase = p.phase
			q := parse(p.text, "Colt 1-1", e.prior(x), batumi)
			t.Errorf("%q attendu %s : %s %.2f / %s", p.text, p.intent, q.Intent, q.Score, pickOrder(ordersOf(p.svc), plainText(p.text), 0.3))
		}
	}
}

// Les phrases françaises aussi.
func TestGuideFrench(t *testing.T) {
	l := regexp.MustCompile(`data-f="(\w*)" data-p="(\w*)"(?: data-v="(\w+)")?><b lang="fr">([^<]+)</b>`).FindAllStringSubmatch(string(guideHTML), -1)
	if len(l) < 15 {
		t.Fatal(len(l), "phrases")
	}
	for _, m := range l {
		text := html.UnescapeString(m[4])
		p := calibPhrase{fromFrench(text), m[1], m[2], m[3]}
		if m[3] != "" {
			p.text = fromFrenchSide(m[3], text)
		}
		if m[3] == "" && !isFrench(text) || !p.check(p.text, "Colt 1-1", batumi) {
			t.Errorf("%q -> %q, attendu %s", text, p.text, m[1])
		}
	}
}
