package atc

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/testkit"
)

// TestAccentScore counts the messages understood from the transcripts.
func TestAccentScore(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("OGMA_BENCH"))
	if err != nil {
		t.Skip("bench missing")
	}
	var res []testkit.HeardCase
	json.Unmarshal(b, &res)
	cases := testkit.LoadCases(t)
	f := geo.FieldNamed("Caucase", "Batumi")
	type n struct{ ok, conf, wrong, wconf, miss, all int }
	sum := map[string]*n{}
	for _, h := range res {
		c := cases[h.Case]
		e := New(f)
		p := e.Pilot("own", "Colt 1-1")
		p.Phase = c.Phase
		if c.Phase != model.PhNew && c.Phase != model.PhTaxi && c.Phase != model.PhHold {
			p.Rwy = "13"
		}
		q := nlu.Parse(h.Heard, "Colt 1-1", e.Prior(p), f)
		k := h.STT + map[bool]string{true: " tuning", false: " held out"}[c.Dev]
		if sum[k] == nil {
			sum[k] = &n{}
		}
		s := sum[k]
		s.all++
		intent := q.Intent
		if q.Score < 0.55 {
			intent = ""
		}
		good := false
		for _, x := range strings.Split(c.Intent, "/") {
			good = good || intent == x
		}
		good = good && (c.Rwy == "" || f.Runway(q.Runway) == c.Rwy) && (c.Point == "" || q.Point == c.Point)
		switch {
		case good && q.Score < config.Hearing.Sure:
			s.conf++
		case good:
			s.ok++
		case intent == "":
			s.miss++
		case q.Score < config.Hearing.Sure:
			s.wconf++
		default:
			s.wrong++
		}
		if !good && (c.Dev || os.Getenv("OGMA_ALL") != "") && (os.Getenv("OGMA_SHOW") == "" || strings.Contains(h.STT, os.Getenv("OGMA_SHOW"))) {
			t.Logf("%-5s %q heard %q -> %s %.2f rwy=%s pt=%s [%s]", h.Voice, c.Text, h.Heard, q.Intent, q.Score, q.Runway, q.Point, q.Norm)
		}
	}
	for k, s := range sum {
		t.Logf("RESULT %-60s understood %d+%d/%d (%.0f%%), misunderstood %d, wrong question %d, say again %d", k, s.ok, s.conf, s.all, 100*float64(s.ok+s.conf)/float64(s.all), s.wrong, s.wconf, s.miss)
	}
}
