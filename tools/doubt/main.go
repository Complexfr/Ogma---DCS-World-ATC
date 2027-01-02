// Command doubt measures what a language model makes of the messages ATC is not sure to understand
// (docs/adr/0012). Each case is heard by the real engine, which decides whether the model is asked.
//
//	go run ./tools/doubt                       asks nothing: which cases would be sent
//	go run ./tools/doubt -ask                  asks Anthropic, with the key in OGMA_AI_KEY: this costs money
//	go run ./tools/doubt -ask -url http://127.0.0.1:11434/v1 -model NAME
//	                                           asks a model of this PC
//	go run ./tools/doubt -ask -url https://... -model NAME -key VARIABLE
//	                                           asks another service, with the key in that variable
//	go run ./tools/doubt -cases f.jsonl ...    other cases, one JSON object per line, see cases.jsonl
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"ogma/internal/adapter/llm"
	"ogma/internal/app/core"
	"ogma/internal/app/radio"
	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// example is a message, and what the pilot wanted.
type example struct {
	Text   string   `json:"text"`
	Phase  string   `json:"phase"`  // in the words of atc/model
	Svc    string   `json:"svc"`    // position the pilot is talking to
	Ground bool     `json:"ground"` // the aircraft is on the ground
	French bool     `json:"french"` // ATC speaks French
	Want   []string `json:"want"`   // requests that are right, empty if nothing must be proposed
}

// What may become of a case.
const (
	understood = "understood by the rules"
	mistaken   = "MISTAKEN by the rules" // the model is not asked: to correct in nlu
	never      = "never sent"
	sent       = "sent"
	right      = "right"
	silent     = "nothing proposed"
	wrong      = "WRONG"
	failed     = "failed"
)

type result struct {
	what, in string
	took     time.Duration
}

func main() {
	file := flag.String("cases", "tools/doubt/cases.jsonl", "file of the cases")
	ask := flag.Bool("ask", false, "ask the model: an online one costs money")
	url := flag.String("url", "", "address of a service with the Chat Completions format, Anthropic if empty")
	name := flag.String("model", "", "name of the model")
	key := flag.String("key", "", "variable with the key of -url: the one in OGMA_AI_KEY only goes to Anthropic")
	flag.Parse()
	if err := run(*file, *ask, *url, *name, *key); err != nil {
		fmt.Fprintln(os.Stderr, "FAILED:", err)
		os.Exit(1)
	}
}

// anthropicKey is the variable whose key only goes to Anthropic.
const anthropicKey = "OGMA_AI_KEY"

func run(file string, ask bool, url, name, key string) error {
	l, err := load(file)
	if err != nil {
		return err
	}
	var m core.Interpreter
	if ask {
		c := core.Config{AidVia: radio.AidAnthropic, AidModel: name, AidURL: url}
		if url != "" {
			if strings.EqualFold(key, anthropicKey) { // Windows does not tell the case of a variable apart
				return fmt.Errorf("the key in %s only goes to Anthropic, name another variable", anthropicKey)
			}
			c.AidVia = radio.AidCustom
		} else {
			key = anthropicKey
		}
		if m, err = radio.MakeInterpreter(c, os.Getenv(key)); err != nil {
			return err
		}
	}
	show(l, measure(l, m))
	return nil
}

func load(file string) (l []example, err error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for n := 1; s.Scan(); n++ {
		if strings.TrimSpace(s.Text()) == "" {
			continue
		}
		var x example
		if err := json.Unmarshal(s.Bytes(), &x); err != nil {
			return nil, fmt.Errorf("%s, line %d: %w", file, n, err)
		}
		l = append(l, x)
	}
	return l, s.Err()
}

// measure runs the cases, four questions at a time.
func measure(l []example, m core.Interpreter) []result {
	out, free := make([]result, len(l)), make(chan bool, 4)
	var all sync.WaitGroup
	for i, x := range l {
		r, d := hear(x)
		out[i] = r
		if d == nil || m == nil {
			continue
		}
		q := radio.AidQuestion(*d)
		all.Go(func() {
			free <- true
			defer func() { <-free }()
			out[i] = question(m, q, x.Want)
		})
	}
	all.Wait()
	return out
}

// hear gives a message to an engine, and returns the doubt it has, nil if the model is not needed.
func hear(x example) (result, *desk.Doubt) {
	var got *desk.Doubt
	now := time.Now()
	e := atc.Open(geo.Batumi, desk.Ports{
		Now:   func() time.Time { return now },
		Out:   func(*model.Pilot, string) {},
		Doubt: func(d desk.Doubt) bool { got = &d; return true },
	})
	e.French = x.French
	o := traffic.Obs{ID: "1", Type: "F-16C_50", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon, AltM: geo.Batumi.ElevFt * geo.Ft}
	if !x.Ground {
		o.Lon, o.AGLm = o.Lon+0.1, 600
		o.AltM += o.AGLm
	}
	e.Tr.SetOwn(o, now)
	p := e.Pilot("own", "Colt 1-1")
	p.Phase, p.Svc, p.Contacted, p.Greeted = x.Phase, x.Svc, true, true
	q := e.Hear(p, e.English(x.Text))
	in := q.Intent
	if q.Score < config.Hearing.Sure {
		in += "?" // ATC asks to confirm
	}
	switch {
	case got != nil:
		return result{what: sent}, got
	case q.Score < config.Hearing.Heard:
		return result{what: never}, nil
	case slices.Contains(x.Want, q.Intent):
		return result{what: understood, in: in}, nil
	}
	return result{what: mistaken, in: in}, nil
}

func question(m core.Interpreter, q llm.Question, want []string) result {
	ctx, stop := context.WithTimeout(context.Background(), config.Aid.Wait)
	defer stop()
	from := time.Now()
	in, err := m.Choose(ctx, q)
	r := result{in: in, took: time.Since(from)}
	switch {
	case err != nil:
		r.what, r.in = failed, llm.WhyOf(err)
	case in == "":
		r.what = silent
	case slices.Contains(want, in):
		r.what = right
	default:
		r.what = wrong
	}
	return r
}

func show(l []example, res []result) {
	n := map[string]int{}
	var took []time.Duration
	wanted, asked := 0, 0
	for i, r := range res {
		n[r.what]++
		fmt.Printf("%-24s %-12s %5d ms  want %-20s %s\n", r.what, r.in, r.took.Milliseconds(), strings.Join(l[i].Want, "/"), l[i].Text)
		if r.took == 0 {
			continue
		}
		asked++
		if took = append(took, r.took); len(l[i].Want) > 0 {
			wanted++
		}
	}
	fmt.Printf("\n%d cases: %d understood by the rules, %d mistaken by them, %d never sent\n", len(l), n[understood], n[mistaken], n[never])
	if asked == 0 {
		fmt.Printf("%d would be sent (-ask to send them)\n", n[sent])
		return
	}
	slices.Sort(took)
	fmt.Printf("%d asked: wrong %s, found %s, failed %s\n", asked, share(n[wrong], asked), share(n[right], wanted), share(n[failed], asked))
	fmt.Printf("time: median %d ms, 95th percentile %d ms\n", took[len(took)/2].Milliseconds(), took[len(took)*95/100].Milliseconds())
	fmt.Println("to drop \"experimental\": at least 200 new cases, wrong 2 % at most, found 80 % at least, median 1500 ms, 95th percentile 2500 ms")
}

func share(n, of int) string {
	if of == 0 {
		return "0/0"
	}
	return fmt.Sprintf("%d/%d (%.1f %%)", n, of, 100*float64(n)/float64(of))
}
