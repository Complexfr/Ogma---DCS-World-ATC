package app

import (
	"testing"

	"ogma/internal/app/radio"
)

// On 27/12: with the copilot off, it still announced the transition.
func TestCopilotMute(t *testing.T) {
	for _, mode := range []string{"", radio.CopAll} {
		a := emptyApp()
		a.Cfg.Copilot, a.Cfg.Transit = mode, true
		if got := a.Crew.RemindsTransition(); got != (mode != "") {
			t.Errorf("copilot %q: reminder %v", mode, got)
		}
	}
}
