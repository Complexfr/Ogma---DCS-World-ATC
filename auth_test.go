package main

import (
	"strings"
	"testing"
	"time"
)

func authPilot(t *testing.T, mode string) (*Engine, *[]string, *time.Time) {
	e := newEngine(batumi)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	out := &[]string{}
	e.Out = func(p *Pilot, s string) { *out = append(*out, s) }
	e.Pilot("own", "Colt 1-1")
	e.Tr.SeesOthers = true
	e.Tr.SetOwn(Obs{ID: "1", Type: "FA-18C_hornet", Side: "blue", Lat: batumi.Lat + 0.3, Lon: batumi.Lon, AltM: 5000, AGLm: 4000}, now)
	e.Tr.Own.Ground = false
	a := newAuth(Auth{On: true, Mode: mode})
	n, err := a.normal()
	if err != nil {
		t.Fatal(err)
	}
	e.Auth = n
	return e, out, &now
}

func last(l *[]string) string { return (*l)[len(*l)-1] }

func TestAuth(t *testing.T) {
	for _, mode := range []string{authTable, authRamrod, authWord} {
		e, out, now := authPilot(t, mode)
		e.HearSide(svcAwacs, "Magic, Colt 1-1, bogey dope")
		if !strings.Contains(last(out), "authenticate ") {
			t.Fatal(mode, *out)
		}
		w := e.auth.wait
		if w.want == "" {
			t.Fatal(mode, "pas de réponse attendue")
		}
		*now = now.Add(5 * time.Second)
		e.HearSide(svcAwacs, "I authenticate wrong thing")
		if !strings.Contains(last(out), "negative, authenticate") {
			t.Error(mode, last(out))
		}
		*now = now.Add(5 * time.Second)
		e.HearSide(svcAwacs, "Colt 1-1, I authenticate "+e.Auth.saidAs(e.auth.wait.want))
		if !strings.Contains(last(out), "authentication correct, ") || !strings.Contains(last(out), "clean") {
			t.Error(mode, last(out))
		}
		// Identifié : plus de défi, et le pilote peut en lancer un.
		e.HearSide(svcAwacs, "Magic, picture")
		if strings.Contains(last(out), "authenti") {
			t.Error(mode, last(out))
		}
		ch, said := e.Auth.challenge()
		e.HearSide(svcAwacs, "Magic, Colt 1-1, authenticate "+said)
		if last(out) != "Colt 1-1, I authenticate "+e.Auth.saidAs(e.Auth.answer(ch))+"." {
			t.Error(mode, said, last(out))
		}
	}
}

func TestAuthSilence(t *testing.T) {
	e, out, now := authPilot(t, authTable)
	e.HearSide(svcJtac, "Warrior, Colt 1-1, checking in")
	for range 3 {
		*now = now.Add(31 * time.Second)
		e.Pilots["own"].lastAt = *now
		e.authTick()
	}
	if !strings.Contains(last(out), "authentication failed") {
		t.Error(*out)
	}
	if why := e.HearSide(svcJtac, "Warrior, Colt 1-1, ready for nine line"); !strings.Contains(why, "ignore") {
		t.Error(why)
	}
	*now = now.Add(4 * time.Minute)
	e.HearSide(svcJtac, "Warrior, Colt 1-1, ready for nine line")
	if !strings.Contains(last(out), "authenticate ") {
		t.Error(last(out))
	}
	e.HearSide(svcJtac, "Colt 1-1, unable, no table")
	if e.auth.wait != nil || !strings.Contains(last(out), "remain clear") {
		t.Error(last(out))
	}
}

func TestAuthRead(t *testing.T) {
	a := Auth{Mode: authTable, Table: "BCDEA\nCDEAB\nDEABC\nEABCD\nABCDE"}
	a, err := a.normal()
	if err != nil || a.answer("AB") != "C" || a.answer("EA") != "B" {
		t.Error(err, a.answer("AB"), a.answer("EA"))
	}
	a.Rule = "droite"
	if a.answer("AA") != "B" || a.answer("ZZ") != "" {
		t.Error("droite")
	}
	for said, want := range map[string]string{"I authenticate Yankee": "Y", "j'authentifie Québec": "Q", "authenticate x-ray": "X", "Colt 1-1 authenticates whisky": "W", "yankee": "Y", "I authenticate y": "Y", "I authentic eight Romeo": "R", "Je m'authentifie Zoulou": "Z", "I authenticate Sierre": "S"} {
		if !a.match(authText(said), want) {
			t.Error(said, letters(authText(said), want))
		}
	}
	for said, want := range map[string]string{"I authenticate Yankee": "R", "I authenticate Bravo": "Q", "negative": "N"} {
		if a.match(authText(said), want) {
			t.Error("accepté :", said, want)
		}
	}
	for _, bad := range []Auth{{Mode: authTable}, {Mode: authTable, Table: "AAB\n"}, {Mode: authRamrod, Ramrod: "ABCDEFGHIA"}, {Mode: authWord, Sign: "flash"}} {
		if _, err := bad.normal(); err == nil {
			t.Error("accepté :", bad)
		}
	}
	for _, m := range []string{authTable, authRamrod, authWord} {
		if b, err := newAuth(Auth{Mode: m}).board(); err != nil || len(b) < 1000 {
			t.Error(m, err)
		}
	}
}

func TestAuthMilitary(t *testing.T) {
	e, out, now := authPilot(t, authTable)
	p := e.Pilots["own"]
	p.Svc = svcMilitary
	e.Hear(p, "Georgia Military, Colt 1-1, request tactical")
	if !strings.Contains(last(out), "authenticate ") {
		t.Fatal(*out)
	}
	*now = now.Add(4 * time.Second)
	e.Hear(p, "I authenticate "+e.Auth.saidAs(e.auth.wait.want))
	if !strings.Contains(last(out), "authentication correct, ") || strings.Contains(last(out), "say again") {
		t.Error(last(out))
	}
	e.French = true
	e.auth = authState{}
	*now = now.Add(40 * time.Second)
	e.Hear(p, e.english("Colt 1-1, demande retour"))
	t.Log(last(out))
}
