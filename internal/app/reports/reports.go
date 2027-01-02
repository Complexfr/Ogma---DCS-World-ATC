package reports

import (
	"strings"

	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/multi"
	"ogma/internal/app/radio"
	"ogma/internal/app/voices"
)

// Reports writes the reports and the diagnosis.
type Reports struct {
	*core.Base
	Session *logs.Session
	Defects *logs.Defects
	Rights  *cockpit.Rights
	Sharing *multi.Sharing
	Voices  *voices.Voices
	Aid     *radio.Aid
}

// TechEnglish translates what follows the prefix of a line of ogma.log, such as the reason
// after "not received: ".
func TechEnglish(line string) string {
	line = strings.Replace(line, "cartouche DTC", "DTC cartridge", 1)
	if head, text, ok := strings.Cut(line, ": "); ok {
		return head + ": " + logs.StatusEnglish(text)
	}
	return line
}

// whoEnglish names who speaks in the report.
func whoEnglish(who string) string {
	switch who {
	case "moi":
		return "pilot"
	case "vol":
		return "flight"
	case "bord":
		return "crew"
	}
	return who
}
