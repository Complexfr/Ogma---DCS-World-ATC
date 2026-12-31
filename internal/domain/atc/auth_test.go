package atc

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

func authPilot(t *testing.T, mode string) (*Engine, *[]string, *time.Time) {
	e := New(geo.Batumi)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	out := &[]string{}
	e.Out = func(p *model.Pilot, s string) { *out = append(*out, s) }
	e.Pilot("own", "Colt 1-1")
	e.Tr.SeesOthers = true
	e.Tr.SetOwn(traffic.Obs{ID: "1", Type: "FA-18C_hornet", Side: "blue", Lat: geo.Batumi.Lat + 0.3, Lon: geo.Batumi.Lon, AltM: 5000, AGLm: 4000}, now)
	e.Tr.Own.Ground = false
	a := tactical.NewAuth(model.Auth{On: true, Mode: mode})
	n, err := a.Normal()
	if err != nil {
		t.Fatal(err)
	}
	e.Codes.Auth = n
	return e, out, &now
}

func last(l *[]string) string { return (*l)[len(*l)-1] }

func TestAuth(t *testing.T) {
	for _, mode := range []string{model.AuthTable, model.AuthRamrod, model.AuthWord} {
		e, out, now := authPilot(t, mode)
		e.HearSide(station.Awacs, "Magic, Colt 1-1, bogey dope")
		if !strings.Contains(last(out), "authenticate ") {
			t.Fatal(mode, *out)
		}
		w := e.Codes.AuthState.Wait
		if w.Want == "" {
			t.Fatal(mode, "no answer expected")
		}
		*now = now.Add(5 * time.Second)
		e.HearSide(station.Awacs, "I authenticate wrong thing")
		if !strings.Contains(last(out), "negative, authenticate") {
			t.Error(mode, last(out))
		}
		*now = now.Add(5 * time.Second)
		e.HearSide(station.Awacs, "Colt 1-1, I authenticate "+e.Codes.Auth.SaidAs(e.Codes.AuthState.Wait.Want))
		if !strings.Contains(last(out), "authentication correct, ") || !strings.Contains(last(out), "clean") {
			t.Error(mode, last(out))
		}
		// Identified: no more challenges, and the pilot can issue one.
		e.HearSide(station.Awacs, "Magic, picture")
		if strings.Contains(last(out), "authenti") {
			t.Error(mode, last(out))
		}
		ch, said := e.Codes.Auth.Challenge()
		e.HearSide(station.Awacs, "Magic, Colt 1-1, authenticate "+said)
		if last(out) != "Colt 1-1, I authenticate "+e.Codes.Auth.SaidAs(e.Codes.Auth.Answer(ch))+"." {
			t.Error(mode, said, last(out))
		}
	}
}

func TestAuthSilence(t *testing.T) {
	e, out, now := authPilot(t, model.AuthTable)
	e.HearSide(station.Jtac, "Warrior, Colt 1-1, checking in")
	for range 3 {
		*now = now.Add(31 * time.Second)
		e.Pilots["own"].LastAt = *now
		e.Codes.AuthTick()
	}
	if !strings.Contains(last(out), "authentication failed") {
		t.Error(*out)
	}
	if why := e.HearSide(station.Jtac, "Warrior, Colt 1-1, ready for nine line"); !strings.Contains(why, "ignore") {
		t.Error(why)
	}
	*now = now.Add(4 * time.Minute)
	e.HearSide(station.Jtac, "Warrior, Colt 1-1, ready for nine line")
	if !strings.Contains(last(out), "authenticate ") {
		t.Error(last(out))
	}
	e.HearSide(station.Jtac, "Colt 1-1, unable, no table")
	if e.Codes.AuthState.Wait != nil || !strings.Contains(last(out), "remain clear") {
		t.Error(last(out))
	}
}

func TestAuthMilitary(t *testing.T) {
	e, out, now := authPilot(t, model.AuthTable)
	p := e.Pilots["own"]
	p.Svc = station.Military
	e.Hear(p, "Georgia Military, Colt 1-1, request tactical")
	if !strings.Contains(last(out), "authenticate ") {
		t.Fatal(*out)
	}
	*now = now.Add(4 * time.Second)
	e.Hear(p, "I authenticate "+e.Codes.Auth.SaidAs(e.Codes.AuthState.Wait.Want))
	if !strings.Contains(last(out), "authentication correct, ") || strings.Contains(last(out), "say again") {
		t.Error(last(out))
	}
	e.French = true
	e.Codes.AuthState = model.AuthState{}
	*now = now.Add(40 * time.Second)
	e.Hear(p, e.English("Colt 1-1, demande retour"))
	t.Log(last(out))
}
