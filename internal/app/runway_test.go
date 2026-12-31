package app

import (
	"testing"
)

// On 27/12: with the copilot off, it still announced the transition.
func TestCopilotMute(t *testing.T) {
	for _, mode := range []string{"", copAll} {
		a := &App{}
		a.cfg.Copilot, a.cfg.Transit = mode, true
		if got := a.remindsTransition(); got != (mode != "") {
			t.Errorf("copilot %q: reminder %v", mode, got)
		}
	}
}
