package phrase

import (
	"regexp"
	"strings"

	"ogma/internal/domain/geo"
)

// Heard is a position that hears the pilot.
type Heard struct {
	F    *geo.Airfield
	Svc  string
	Zone *geo.Zone // en route unit only
}

var ReSvcWord = regexp.MustCompile(`(?i)\b(?:ground|tower|approach)\b`)

var reTag = RegexpMust(`\[[^\]]*\]|\([^)]*\)|\{[^}]*\}|<[^>]*>|=[^=]*=`)

// RadioName makes a nickname pronounceable: no squadron tag or symbols.
func RadioName(s string) string {
	t := reTag.ReplaceAllString(s, " ")
	if i := strings.LastIndexAny(t, "|/"); i >= 0 && len(strings.TrimSpace(t[i+1:])) > 2 {
		t = t[i+1:]
	}
	t = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		if x, ok := plain[r]; ok {
			return x
		}
		if r == '\'' {
			return -1
		}
		return ' '
	}, t)
	return strings.Trim(strings.Join(strings.Fields(t), " "), "- ")
}

var plain = map[rune]rune{'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e', 'à': 'a', 'â': 'a', 'ä': 'a', 'ç': 'c', 'î': 'i', 'ï': 'i', 'ô': 'o', 'ö': 'o', 'ù': 'u', 'û': 'u', 'ü': 'u', 'É': 'E', 'È': 'E', 'À': 'A', 'Ç': 'C'}

var (
	ReAskMil  = RegexpMust(`\b(?:military|tactical|oat|cam)\b`)
	ReAskCiv  = RegexpMust(`\b(?:civil|civilian|control|radar|center|gat|cag)\b`)
	ReAskInfo = RegexpMust(`\b(?:flight information|information service|fis|siv)\b`)
	ReAskAuto = RegexpMust(`\b(?:self ?announce|self ?information|auto ?info(?:rmation)?)\b`)
	ReAskSide = RegexpMust(`\b(?:awacs|magic|overlord|darkstar|wizard|focus|picture)\b`)
)
