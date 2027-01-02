package app

import (
	"reflect"
	"strings"
	"testing"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/geo"
)

// A new session keeps every way out of the engine: none may be forgotten when it is made again.
func TestResetKeepsPorts(t *testing.T) {
	a := newApp(t.TempDir())
	ports, deaf := reflect.ValueOf(a.E.Ports), reflect.ValueOf(atc.New(geo.Batumi).Ports)
	a.Under(a.Settings.Reset)
	after := reflect.ValueOf(a.E.Ports)
	for i := range ports.NumField() {
		n, f := ports.Type().Field(i).Name, ports.Field(i)
		if f.IsNil() || n != "Now" && f.Pointer() == deaf.Field(i).Pointer() { // Open answers for a port left nil
			t.Errorf("nobody listens to %s", n)
		}
		if f.Pointer() != after.Field(i).Pointer() {
			t.Errorf("%s is lost by a new session", n)
		}
	}
}

// Out of radio range, the window still says why nothing is heard after a new session.
func TestLostAfterReset(t *testing.T) {
	a := newApp(t.TempDir())
	a.Under(a.Settings.Reset)
	if a.E.Lost == nil {
		t.Fatal("nobody is told that the pilot is out of range")
	}
	a.Under(func() { a.E.Lost(a.Own()) })
	if n := len(a.Log); n == 0 || !strings.Contains(a.Log[n-1].Text, "t'a répondu") {
		t.Errorf("no word about the range: %v", a.Log)
	}
}
