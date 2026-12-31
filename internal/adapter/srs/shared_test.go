package srs

import (
	"testing"
)

func TestVoicePacket(t *testing.T) {
	g := newGuid()
	if len(g) != 22 {
		t.Fatal(g)
	}
	v := voicePacket{audio: []byte{1, 2, 3}, on: []Tuning{{131e6, 0}, {260.2e6, 0}}, unit: 7, num: 42, guid: g}
	x, ok := decodeVoice(encodeVoice(v))
	if !ok || x.guid != g || x.num != 42 || x.unit != 7 || len(x.on) != 2 || x.on[1].Hz != 260.2e6 || len(x.audio) != 3 || x.enc {
		t.Fatalf("%+v", x)
	}
	if _, ok := decodeVoice(make([]byte, 80)); ok {
		t.Fatal("bad packet accepted")
	}
}
