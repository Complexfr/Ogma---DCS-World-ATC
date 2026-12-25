package main

import (
	"strings"
	"testing"
)

func TestChatter(t *testing.T) {
	r := newRig(t, "parking")
	r.s.Scenario("final")
	var said []string
	for i := 0; i < 400; i++ {
		r.run(1)
		svc, l := r.e.chatter()
		for _, x := range l {
			said = append(said, svc+" | "+x.Who+" : "+x.Text)
		}
	}
	all := strings.Join(said, "\n")
	t.Log("\n" + all)
	for _, w := range []string{"final runway", "cleared to land", "runway vacated", "taxi to parking"} {
		if !strings.Contains(all, w) {
			t.Errorf("manque %q", w)
		}
	}
	if strings.Count(all, "cleared to land runway") != 1 {
		t.Error("autorisation répétée ou absente")
	}
}

func TestVoices(t *testing.T) {
	e := newEngine(batumi)
	seen := map[int]string{}
	for _, svc := range []string{svcTower, svcGround, svcApproach, "atis"} {
		v := e.voiceOf(&Pilot{Svc: svc})
		if seen[v] != "" {
			t.Errorf("%s et %s ont la même voix", svc, seen[v])
		}
		seen[v] = svc
	}
}
