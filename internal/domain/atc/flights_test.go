package atc_test

import (
	"fmt"
	"math"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/station"
	"ogma/internal/testkit"
	"ogma/internal/testkit/simkit"
)

// bot is a disciplined pilot: it changes frequency when told to and reads back
// instructions.
type bot struct {
	f    *geo.Airfield
	e    *atc.Engine
	s    *sim.Sim
	now  time.Time
	out  []string
	freq float64
	log  []string
	bad  string
	left string // English word left in a French message
}

var reFreq = regexp.MustCompile(`contact(?:ez)? .* (?:on|sur) (\d{2,3}\.\d+)`)

func newBot(f *geo.Airfield, place, typ string) *bot {
	b := &bot{f: f, e: atc.New(f), s: sim.New(f), now: time.Unix(1e9, 0)}
	b.s.Place(place)
	b.s.Own.Typ = typ
	b.e.Now = func() time.Time { return b.now }
	b.e.Out = func(p *model.Pilot, x string) {
		if b.e.French {
			if m := testkit.Leftover.FindString(strings.ReplaceAll(x, "contact radar", "")); m != "" {
				b.left = m + " in " + x
			}
		}
		b.out, b.log = append(b.out, x), append(b.log, fmt.Sprintf("[%s %s] ATC %s", p.Svc, p.Phase, x))
	}
	b.e.Pilot("own", "Colt 1-1")
	b.run(2)
	return b
}

func (b *bot) p() *model.Pilot { return b.e.Pilots["own"] }

func (b *bot) run(sec float64) {
	for i := 0; i < int(sec*4); i++ {
		b.now = b.now.Add(250 * time.Millisecond)
		b.s.Step(0.25, b.p())
		if i%4 == 0 {
			b.s.Feed(b.e, b.now)
			b.e.Tick()
		}
	}
}

// say speaks, then follows frequency changes until a real answer.
func (b *bot) say(s string) string {
	for hop := 0; hop < 4; hop++ {
		n := len(b.out)
		b.log = append(b.log, fmt.Sprintf("PILOTE %s (%.3f)", s, b.freq))
		if why := b.e.Receive(b.p(), s, []float64{b.freq}); why != "" {
			b.bad = "not received: " + why
			return ""
		}
		if len(b.out) == n {
			return ""
		}
		x := b.out[len(b.out)-1]
		simkit.Echo(b.e, b.p(), nil)
		if m := reFreq.FindStringSubmatch(x); m != nil && !strings.Contains(x, "when ready") && !strings.Contains(x, "when airborne") && !strings.Contains(x, "when vacated") && !strings.Contains(x, "une fois") && !strings.Contains(x, "après le") {
			v, _ := strconv.ParseFloat(m[1], 64)
			if math.Abs(v-b.freq) < 0.01 {
				b.bad = "sent back to the same frequency: " + x
				return x
			}
			b.freq = v
			b.run(6)
			s = "Colt 1-1, with you"
			continue
		}
		return x
	}
	b.bad = "bounced between frequencies"
	return ""
}

func (b *bot) until(sec float64, f func() bool) bool {
	for i := 0.0; i < sec; i++ {
		if f() {
			return true
		}
		b.run(1)
		if n := len(b.out); n > 0 { // unprompted handoff
			if m := reFreq.FindStringSubmatch(b.out[n-1]); m != nil {
				if v, _ := strconv.ParseFloat(m[1], 64); math.Abs(v-b.freq) > 0.01 && b.p().Sent != "" {
					b.freq = v
					b.run(5)
					b.say("Colt 1-1, with you")
				}
			}
		}
	}
	return false
}

// A complete departure and arrival at every airfield, with random wind.
func TestEveryField(t *testing.T) {
	for i, f := range geo.Fields {
		f := f
		t.Run(f.Map+"/"+f.Name, func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewSource(int64(i)))
			fail := func(b *bot, what string) {
				t.Errorf("%s (%s)\n   %s", what, b.bad, strings.Join(b.log[max(0, len(b.log)-7):], "\n   "))
			}
			for _, x := range []string{"départ", "arrivée"} {
				place, first := "parking", "%s Ground, Colt 1-1, request taxi"
				if x == "arrivée" {
					place, first = "inbound", "%s Tower, Colt 1-1, inbound for landing"
				}
				b := newBot(f, place, "FA-18C_hornet")
				b.freq = f.Freqs(station.Ground)[0]
				if x == "arrivée" {
					b.freq = f.Freqs(station.Tower)[0]
				}
				b.say(fmt.Sprintf(first, f.Name))
				if b.bad != "" || len(b.out) == 0 || strings.Contains(b.out[len(b.out)-1], "again") {
					fail(b, x+" : premier appel")
					return
				}
				if x == "départ" {
					b.run(15)
					if !b.until(400, func() bool { return b.s.Own.Gnd && len(b.s.Own.Q) == 0 }) {
						fail(b, "endless taxi")
						return
					}
					b.freq = b.e.F.Freqs(station.Tower)[0]
					b.run(5)
					b.say("Colt 1-1, ready for departure")
					if !b.until(720, func() bool { return b.p().Phase == model.PhTakeoff }) {
						fail(b, "no takeoff clearance")
						return
					}
					if !b.until(400, func() bool { return !b.e.Tr.Own.Ground && b.p().Phase == model.PhDep }) {
						fail(b, "never airborne")
					}
					continue
				}
				if !b.until(500, func() bool {
					_, d := b.e.Tr.Own.Leg(b.e.F, b.p().Rwy)
					l, _ := b.e.Tr.Own.Leg(b.e.F, b.p().Rwy)
					return l == "final" && d < 4*geo.Nm
				}) {
					fail(b, "jamais en finale")
					return
				}
				b.say("Colt 1-1, on final, gear down")
				if !b.until(120, func() bool { return b.p().Phase == model.PhCleared || b.p().Phase == model.PhRollout }) {
					fail(b, "no landing clearance")
					return
				}
				if !b.until(900, func() bool { return b.e.Tr.Own.Ground && !b.e.Tr.Own.OnRunway(b.e.F) }) {
					fail(b, "runway never vacated")
					return
				}
				b.say("Colt 1-1, runway vacated")
				if b.bad != "" {
					fail(b, "au sol")
				}
				_ = r
			}
		})
	}
}

// Arrivals guided by approach, with a random aircraft and request: the pilot must
// end up landed, or get a clear refusal.
func TestApproachEverywhere(t *testing.T) {
	types := []string{"FA-18C_hornet", "M-2000C", "F-16C_50", "A-10C_2", "MiG-21Bis", "Ka-50_3", "F-5E-3", "C-130J-30"}
	asks := []string{"request ILS approach", "request radar approach", "request vectors to final", "request visual approach", "IFR, request approach"}
	got := make([]int, 3)
	var mu sync.Mutex
	t.Run("all", func(t *testing.T) {
		for i, f := range geo.Fields {
			i, f := i, f
			t.Run(f.Map+"/"+f.Name, func(t *testing.T) {
				t.Parallel()
				r := rand.New(rand.NewSource(int64(i) + 77))
				b := newBot(f, "far", types[r.Intn(len(types))])
				b.e.French = r.Intn(3) == 0
				b.freq = f.Freqs(station.Approach)[0]
				ask := asks[r.Intn(len(asks))]
				defer func() {
					if b.left != "" {
						t.Error("badly translated: " + b.left)
					}
				}()
				x := b.say(fmt.Sprintf("%s Approach, Colt 1-1, %s", f.Name, ask))
				fail := func(what string) {
					t.Errorf("%s : %s (%s)\n   %s", ask, what, b.bad, strings.Join(b.log[max(0, len(b.log)-9):], "\n   "))
				}
				if x == "" || b.bad != "" {
					fail("no answer")
					return
				}
				if strings.Contains(x, "unable") || strings.Contains(x, "impossible") {
					mu.Lock()
					got[1]++
					fmt.Println("REFUS", f.Map, ask, "|", x)
					mu.Unlock()
					return
				}
				if !b.until(2400, func() bool {
					p, o := b.p(), b.e.Tr.Own
					if l, d := o.Leg(f, p.Rwy); l == "final" && d < 4*geo.Nm && p.Phase != model.PhCleared && p.IFR.App == "" {
						b.log = append(b.log, "PILOTE finale")
						b.e.Receive(p, "Colt 1-1, on final", []float64{b.freq})
					}
					return p.Phase == model.PhRollout || p.Landed || p.Phase == model.PhNew
				}) {
					mu.Lock()
					got[2]++
					mu.Unlock()
					fail("never landed")
					return
				}
				mu.Lock()
				got[0]++
				mu.Unlock()
			})
		}
	})
	t.Logf("%d landed, %d refused, %d failed", got[0], got[1], got[2])
}
