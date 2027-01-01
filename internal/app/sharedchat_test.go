package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/app/multi"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/station"
)

// A chat message arrives while the channels are being dealt: the player's radios are
// compared with the frequencies once dealt, not with those being written.
func TestChatWaitsForLock(t *testing.T) {
	const mhz = 399.975 // no ATC position has it before the channels are dealt
	a := newApp(t.TempDir())
	stop := make(chan struct{})
	close(stop) // nothing is transmitted
	n := &srs.Net{Stop: stop, Queue: map[float64]chan func(){}, Clients: map[string]*srs.Peer{
		"bob": {ClientGuid: "bob", Name: "Bob", Coalition: 2, RadioInfo: &srs.Info{Radios: []srs.Radio{{Freq: mhz * 1e6}}}},
	}}
	s := &multi.Shared{A: a.Sharing, Net: n, Seats: map[string]*multi.Seat{}, Vote: srs.Election{Role: srs.RoleATC}}
	if multi.AtcFreq(a.E, mhz) {
		t.Fatal("frequency already used by ATC")
	}
	done := make(chan struct{})
	a.Under(func() {
		go func() {
			defer close(done)
			s.Chat("Bob", "1", "radio check")
		}()
		time.Sleep(100 * time.Millisecond) // enough to read the frequencies without the lock
		a.E.Presets = &desk.PresetBook{Side: map[string]float64{station.Awacs: mhz}}
		if !multi.AtcFreq(a.E, mhz) {
			t.Error("channel not dealt")
		}
	})
	<-done
	// On the channel of the AWACS, it is the AWACS that answers, not the tower.
	for _, x := range a.Log {
		if x.Who == "atc" {
			if !strings.Contains(x.Text, "Magic") {
				t.Error("the radios were read before the channels were dealt:", x.Text)
			}
			return
		}
	}
	t.Error("no answer:", a.Log)
}
