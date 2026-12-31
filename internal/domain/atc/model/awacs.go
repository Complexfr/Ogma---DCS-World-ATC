package model

import (
	"fmt"
	"regexp"
	"strings"

	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// AWACS: "bogey dope", "picture", "declare", headings home and alerts. Formats:
// ALSSA Brevity and ACC, distances in nautical miles, magnetic headings.

// group gathers nearby aircraft of the same side.
type Group struct {
	Lead *traffic.Track
	N    int
	Side string // "hostile", "bogey" or "friendly"
	Dist float64
}

func Thousands(ft float64) string {
	if ft < 950 {
		return fmt.Sprintf("%d feet", max(100, phrase.Round(ft, 100)))
	}
	return fmt.Sprintf("%d thousand", max(1, phrase.Round(ft, 1000)/1000))
}

var ReExact = regexp.MustCompile(`(?i)^(mig|su|tu|f|jf|a|av|il|j|h|l)[-_ ]?(\d{1,3})`)

// exactType names the aircraft with its number when the type gives it.
func ExactType(t string) string {
	m := ReExact.FindStringSubmatch(t)
	if m == nil {
		return traffic.SpokenType(t)
	}
	n := strings.ToUpper(m[1])
	switch n {
	case "MIG":
		n = "MiG"
	case "SU", "TU", "IL":
		n = n[:1] + strings.ToLower(n[1:])
	}
	return n + "-" + m[2]
}

var (
	ReTanker = regexp.MustCompile(`(?i)kc-?130|kc-?135|kc_?10|il-?78|tanker|a330`)
)
