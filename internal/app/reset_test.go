package app

import (
	"reflect"
	"strings"
	"testing"
)

// A new session keeps every way out of the engine: none may be forgotten when it is made again.
func TestResetKeepsPorts(t *testing.T) {
	a := newApp(t.TempDir())
	missing := func(when string) {
		v := reflect.ValueOf(a.E.Ports)
		for i := range v.NumField() {
			if n := v.Type().Field(i).Name; v.Field(i).IsNil() && n != "Order" && n != "Camp" && n != "Human" {
				t.Errorf("%s: nobody listens to %s", when, n)
			}
		}
	}
	missing("at start-up")
	a.Under(a.Settings.Reset)
	missing("after a new session")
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
