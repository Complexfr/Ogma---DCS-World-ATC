package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWrap(t *testing.T) {
	l := wrap("Colt 1-1, Batumi Tower, wind 250 degrees 5 knots, runway 13, cleared for take-off", 30)
	if len(l) != 3 || len(l[0]) > 30 || strings.Join(l, " ") != "Colt 1-1, Batumi Tower, wind 250 degrees 5 knots, runway 13, cleared for take-off" {
		t.Fatalf("%q", l)
	}
}

// The display script runs in a fake DCS and talks to the real program.
func TestOverlayLua(t *testing.T) {
	if exec.Command("lua5.1", "-e", "require 'socket'").Run() != nil {
		t.Skip("lua5.1 or LuaSocket missing")
	}
	a := newApp(t.TempDir())
	a.cfg.Source = "dcs"
	a.cfg.RealFreq, a.e.Slips = false, false
	port := make(chan exportMsg, 20)
	c, err := listenExport(func(m exportMsg) { port <- m })
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	out := filepath.Join(t.TempDir(), "vu")
	cmd := exec.Command("lua5.1", "testdata/dcs/fake.lua", out, "assets")
	var errs strings.Builder
	cmd.Stderr = &errs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var got []string
	var areas []exportMsg
	for end := time.After(700 * time.Millisecond); ; {
		select {
		case m := <-port:
			if m.K == "z" {
				if !m.End {
					areas = append(areas, m)
				}
			} else if m.K == "p" {
				got = append(got, fmt.Sprintln(m.Type, *m.Own, m.Ch, m.Av))
			} else if m.K == "y" {
				got = append(got, "y:"+strings.Join(m.Who, "+"))
			} else if m.K == "e" {
				got = append(got, fmt.Sprint("e:", *m.Own, *m.Obj, *m.MP, *m.Host))
			} else {
				got = append(got, m.K+":"+m.Text)
			}
			if !a.onOverlay(m) {
				t.Fatal(m.K)
			}
			continue
		case <-end:
		}
		break
	}
	if strings.Join(got, ",") != "h:,m:,t:Caucasus,e:true false true false,UH-1H false [[251 264]] [305 251 127.5]\n,a:Overlord,FA-18C_hornet true [[305 264 0 256 254] [305 250]] [305 251 127.5]\n,y:Bob,c:request  taxi " {
		t.Fatalf("%q", got)
	}
	// Mission zones: the red side, a text and "musique 1" stay out.
	var kept []string
	for _, m := range areas {
		kept = append(kept, fmt.Sprintf("%s %.0f %d", m.Text, m.Radius, len(m.Pts)))
	}
	if s := strings.Join(kept, ","); s != "NOFLY Bravo 9260 0,Bombing Range 0 4,Restricted area 0 4,Interdit 0 3" {
		t.Error(s)
	}
	if p := areas[2].Pts; math.Abs((p[0][0]-42)*111000-8000) > 2 || math.Abs((p[0][1]-41)*83000-19000) > 2 { // rectangle rotated a quarter turn
		t.Error(p)
	}
	a.mu.Lock()
	if w := trim(a.e.windText() + a.e.wxText()); !strings.HasPrefix(w, "wind 26") || !strings.HasSuffix(w, "8 knots, visibility 800 meters, fog, broken clouds 2500 feet, temperature 12") {
		t.Error(w)
	}
	a.subtitle("Batumi Tower", "essai", 'a', 300*time.Millisecond)
	a.mu.Unlock()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err, errs.String())
	}
	b, _ := os.ReadFile(out)
	s := string(b)
	t.Log(s)
	for _, w := range []string{"Batumi Tower|Colt 1-1", "Batumi Tower|essai|\n\n", "chat Colt 1-1"} {
		if !strings.Contains(s, w) {
			t.Errorf("%q missing", w)
		}
	}
}
