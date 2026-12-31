package srs

import (
	"encoding/json"
	"testing"
)

func TestSRSTransponder(t *testing.T) {
	var s State
	if err := json.Unmarshal([]byte(`{"RadioInfo":{"iff":{"control":0,"status":2,"mode1":-1,"mode2":-1,"mode3":4521,"mode4":true,"mic":-1},"unit":"FA-18C_hornet"}}`), &s); err != nil {
		t.Fatal(err)
	}
	if x := s.RadioInfo.IFF; x == nil || x.Mode3 != 4521 || x.Status != 2 {
		t.Error("SRS transponder:", x)
	}
}
