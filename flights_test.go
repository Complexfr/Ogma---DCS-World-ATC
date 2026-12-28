package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// bot est un pilote discipliné : il change de fréquence quand on le lui dit et
// répète les consignes.
type bot struct {
	f    *Airfield
	e    *Engine
	s    *Sim
	now  time.Time
	out  []string
	freq float64
	log  []string
	bad  string
	left string // mot anglais resté dans un message français
}

var reFreq = regexp.MustCompile(`contact(?:ez)? .* (?:on|sur) (\d{2,3}\.\d+)`)

func newBot(f *Airfield, place, typ string) *bot {
	b := &bot{f: f, e: newEngine(f), s: newSim(f), now: time.Unix(1e9, 0)}
	b.s.Place(place)
	b.s.Own.typ = typ
	b.e.Now = func() time.Time { return b.now }
	b.e.Out = func(p *Pilot, x string) {
		if b.e.French {
			if m := leftover.FindString(strings.ReplaceAll(x, "contact radar", "")); m != "" {
				b.left = m + " dans " + x
			}
		}
		b.out, b.log = append(b.out, x), append(b.log, fmt.Sprintf("[%s %s] ATC %s", p.Svc, p.Phase, x))
	}
	b.e.Pilot("own", "Colt 1-1")
	b.run(2)
	return b
}

func (b *bot) p() *Pilot { return b.e.Pilots["own"] }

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

// say parle, puis suit les changements de fréquence jusqu'à une vraie réponse.
func (b *bot) say(s string) string {
	for hop := 0; hop < 4; hop++ {
		n := len(b.out)
		b.log = append(b.log, fmt.Sprintf("PILOTE %s (%.3f)", s, b.freq))
		if why := b.e.Receive(b.p(), s, []float64{b.freq}); why != "" {
			b.bad = "non reçu : " + why
			return ""
		}
		if len(b.out) == n {
			return ""
		}
		x := b.out[len(b.out)-1]
		echo(b.e, b.p(), nil)
		if m := reFreq.FindStringSubmatch(x); m != nil && !strings.Contains(x, "when ready") && !strings.Contains(x, "when airborne") && !strings.Contains(x, "when vacated") && !strings.Contains(x, "une fois") && !strings.Contains(x, "après le") {
			v, _ := strconv.ParseFloat(m[1], 64)
			if math.Abs(v-b.freq) < 0.01 {
				b.bad = "renvoyé sur la même fréquence : " + x
				return x
			}
			b.freq = v
			b.run(6)
			s = "Colt 1-1, with you"
			continue
		}
		return x
	}
	b.bad = "ballotté entre fréquences"
	return ""
}

func (b *bot) until(sec float64, f func() bool) bool {
	for i := 0.0; i < sec; i++ {
		if f() {
			return true
		}
		b.run(1)
		if n := len(b.out); n > 0 { // transfert spontané
			if m := reFreq.FindStringSubmatch(b.out[n-1]); m != nil {
				if v, _ := strconv.ParseFloat(m[1], 64); math.Abs(v-b.freq) > 0.01 && b.p().sent != "" {
					b.freq = v
					b.run(5)
					b.say("Colt 1-1, with you")
				}
			}
		}
	}
	return false
}

// Un départ et une arrivée complets sur chaque terrain, par vent au hasard.
func TestEveryField(t *testing.T) {
	for i, f := range fields {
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
				b.freq = f.Freqs(svcGround)[0]
				if x == "arrivée" {
					b.freq = f.Freqs(svcTower)[0]
				}
				b.say(fmt.Sprintf(first, f.Name))
				if b.bad != "" || len(b.out) == 0 || strings.Contains(b.out[len(b.out)-1], "again") {
					fail(b, x+" : premier appel")
					return
				}
				if x == "départ" {
					b.run(15)
					if !b.until(400, func() bool { return b.s.Own.gnd && len(b.s.Own.q) == 0 }) {
						fail(b, "roulage sans fin")
						return
					}
					b.freq = b.e.F.Freqs(svcTower)[0]
					b.run(5)
					b.say("Colt 1-1, ready for departure")
					if !b.until(720, func() bool { return b.p().Phase == phTakeoff }) {
						fail(b, "pas d'autorisation de décollage")
						return
					}
					if !b.until(400, func() bool { return !b.e.Tr.Own.Ground && b.p().Phase == phDep }) {
						fail(b, "pas d'envol")
					}
					continue
				}
				if !b.until(500, func() bool {
					_, d := b.e.Tr.Own.Leg(b.e.F, b.p().Rwy)
					l, _ := b.e.Tr.Own.Leg(b.e.F, b.p().Rwy)
					return l == "final" && d < 4*nm
				}) {
					fail(b, "jamais en finale")
					return
				}
				b.say("Colt 1-1, on final, gear down")
				if !b.until(120, func() bool { return b.p().Phase == phCleared || b.p().Phase == phRollout }) {
					fail(b, "pas d'autorisation d'atterrissage")
					return
				}
				if !b.until(900, func() bool { return b.e.Tr.Own.Ground && !b.e.Tr.Own.onRunway(b.e.F) }) {
					fail(b, "piste jamais dégagée")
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

// Des messages abîmés de DCS, de SRS et de la fenêtre ne doivent rien casser.
func TestGarbageInput(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.Source = "dcs"
	r := rand.New(rand.NewSource(1))
	kinds := []string{"o", "w", "s", "m", "h", "c", "", "zz"}
	num := func() any {
		return []any{0, -1, 1e300, -1e300, 90, 180, 41.6, 1e-320, nil, "x", true, []int{1}, 45.0 + r.Float64()}[r.Intn(13)]
	}
	try := func(what string, f func()) {
		defer func() {
			if x := recover(); x != nil {
				t.Fatalf("%s : %v", what, x)
			}
		}()
		f()
	}
	for i := 0; i < 20000; i++ {
		v := map[string]any{"k": kinds[r.Intn(len(kinds))]}
		for _, k := range []string{"id", "type", "pilot", "text", "lat", "lon", "alt", "agl", "gear", "mmhg", "wn", "we", "side", "tod", "own", "ok", "l", "r", "v", "rn", "dyn", "t", "dens", "vis", "base", "preset", "prec", "fog", "fogtop", "dust"} {
			switch r.Intn(5) {
			case 0:
				v[k] = num()
			case 1, 2:
				v[k] = map[string]any{"id": "1", "type": "FA-18C_hornet", "pilot": "é\x00", "text": "request taxi", "lat": 41.6, "lon": 41.6, "alt": 500, "agl": 100, "l": []any{[]any{num(), num(), num(), num(), num(), num(), num(), num()}, []any{}, nil}, "r": []any{[]any{num(), num()}, []any{}, []any{38, 131e6, 1}}, "preset": "Preset99999999999999999999", "own": true, "ok": true}[k]
			}
		}
		b, _ := json.Marshal(v)
		var m exportMsg
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		try(string(b), func() {
			a.onExport(m)
			if i%50 == 0 {
				a.mu.Lock()
				a.e.Tick()
				a.e.atis()
				a.mu.Unlock()
				if _, err := json.Marshal(a.state(0)); err != nil {
					t.Fatalf("état illisible par la fenêtre après %s : %v", b, err)
				}
			}
		})
	}
	args := []string{"", "x", "parking", "boat", "far", "none", "enemy", "-1", "999999999999", "{}", strings.Repeat("a", 5000), "é\xff", "0", "ifr", "vfr"}
	for i := 0; i < 1500; i++ {
		cmd := []string{"say", "config", "reset", "place", "scenario", "unbind", "calibrer", "calibrer-zero", "sous-titre", "atis", "exercice", "kneeboard", "vols-zero", "rien", "install", "uninstall"}[r.Intn(16)]
		c := map[string]any{"Cmd": cmd, "Arg": args[r.Intn(len(args))]}
		if cmd == "config" {
			o := map[string]any{}
			d, _ := json.Marshal(defaults())
			json.Unmarshal(d, &o)
			for k := range o {
				if k == "Shared" || k == "shared" || strings.HasPrefix(strings.ToLower(k), "mic") {
					continue
				}
				if r.Intn(6) == 0 {
					o[k] = []any{num(), "x", "", -5, 1e9, true, "Caucase|Batumi", "Nulle|Part"}[r.Intn(8)]
				}
			}
			c["Config"] = o
		}
		b, _ := json.Marshal(c)
		try(string(b), func() {
			a.command(b)
			if _, err := json.Marshal(a.state(0)); err != nil {
				t.Fatalf("état illisible après %s : %v", b, err)
			}
			a.setup()
		})
	}
	for _, s := range []string{"", "null", "[]", "{", `{"Cmd":1}`, `{"Cmd":"config"}`, `{"Cmd":"config","Config":null}`, `{"Cmd":"config","Config":[]}`} {
		try(s, func() { a.command([]byte(s)) })
	}
}

// Arrivées guidées par l'approche, avec un avion et une demande au hasard : le
// pilote doit finir posé, ou recevoir un refus clair.
func TestApproachEverywhere(t *testing.T) {
	types := []string{"FA-18C_hornet", "M-2000C", "F-16C_50", "A-10C_2", "MiG-21Bis", "Ka-50_3", "F-5E-3", "C-130J-30"}
	asks := []string{"request ILS approach", "request radar approach", "request vectors to final", "request visual approach", "IFR, request approach"}
	got := make([]int, 3)
	var mu sync.Mutex
	t.Run("all", func(t *testing.T) {
		for i, f := range fields {
			i, f := i, f
			t.Run(f.Map+"/"+f.Name, func(t *testing.T) {
				t.Parallel()
				r := rand.New(rand.NewSource(int64(i) + 77))
				b := newBot(f, "far", types[r.Intn(len(types))])
				b.e.French = r.Intn(3) == 0
				b.freq = f.Freqs(svcApproach)[0]
				ask := asks[r.Intn(len(asks))]
				defer func() {
					if b.left != "" {
						t.Error("mal traduit : " + b.left)
					}
				}()
				x := b.say(fmt.Sprintf("%s Approach, Colt 1-1, %s", f.Name, ask))
				fail := func(what string) {
					t.Errorf("%s : %s (%s)\n   %s", ask, what, b.bad, strings.Join(b.log[max(0, len(b.log)-9):], "\n   "))
				}
				if x == "" || b.bad != "" {
					fail("sans réponse")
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
					if l, d := o.Leg(f, p.Rwy); l == "final" && d < 4*nm && p.Phase != phCleared && p.IFR.App == "" {
						b.log = append(b.log, "PILOTE finale")
						b.e.Receive(p, "Colt 1-1, on final", []float64{b.freq})
					}
					return p.Phase == phRollout || p.landed || p.Phase == phNew
				}) {
					mu.Lock()
					got[2]++
					mu.Unlock()
					fail("jamais posé")
					return
				}
				mu.Lock()
				got[0]++
				mu.Unlock()
			})
		}
	})
	t.Logf("%d posés, %d refus, %d échecs", got[0], got[1], got[2])
}

// Positions de DCS, fenêtre et radio en même temps : aucune donnée ne doit être
// lue pendant qu'un autre la change (à lancer avec -race).
func TestAllAtOnce(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.Source = "dcs"
	stop := time.Now().Add(3 * time.Second)
	var wg sync.WaitGroup
	work := func(f func(i int)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; time.Now().Before(stop); i++ {
				f(i)
				time.Sleep(time.Millisecond)
			}
		}()
	}
	work(func(i int) {
		b := fmt.Sprintf(`{"k":"s","id":"1","type":"FA-18C_hornet","pilot":"x","lat":%f,"lon":41.6,"alt":500,"agl":%d,"own":true,"ok":true}`, 41.6+float64(i%300)/1e4, i%900)
		var m exportMsg
		if json.Unmarshal([]byte(b), &m) == nil {
			a.onExport(m)
		}
	})
	work(func(i int) {
		b := fmt.Sprintf(`{"k":"w","o":[{"id":"%d","type":"F-16C_50","pilot":"y","lat":41.6,"lon":%f,"alt":900,"agl":800}]}`, i%9, 41.5+float64(i%300)/1e4)
		var m exportMsg
		if json.Unmarshal([]byte(b), &m) == nil {
			a.onExport(m)
		}
	})
	said := []string{"request taxi", "ready for departure", "inbound for landing", "wind", "say again", "demande roulage"}
	for range 2 {
		work(func(i int) {
			b, _ := json.Marshal(map[string]any{"Cmd": "say", "Arg": "Batumi Tower, Colt 1-1, " + said[i%len(said)]})
			a.command(b)
		})
		work(func(i int) { a.state(0) })
	}
	work(func(i int) {
		c := defaults()
		c.Press, c.Moods = []string{"", "inhg", "hpa"}[i%3], i%3 == 0
		b, _ := json.Marshal(map[string]any{"Cmd": "config", "Config": c})
		if i%20 == 0 {
			a.command(b)
		}
	})
	work(func(i int) {
		a.mu.Lock()
		a.e.Tick()
		a.mu.Unlock()
	})
	wg.Wait()
}
