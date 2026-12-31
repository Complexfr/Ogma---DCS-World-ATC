package model

import (
	"regexp"
	"slices"
	"strings"

	"ogma/internal/domain/phrase"
)

// School mode: the next phrase to say, then the grade for what was said.

// reItem picks out what a pilot must read back from an instruction.
var reItem = regexp.MustCompile(`start-up approved|taxi to (?:holding point \w+|parking|\w+)|hold short|hold position|line up and wait|cross runway|` +
	`cleared (?:for takeoff|to land|touch and go|low approach|(?:for the )?option|[\w ]+ approach|to [A-Z][\w-]+(?: [A-Z][\w-]+)*)|go around|` +
	`runway (?:in use )?\d\d[LRC]?|(?:turn (?:left|right) )?(?:fly )?heading \d{3}|(?:climb and maintain|descend and maintain|climb|descend|maintain|altitude) (?:\d+ feet|flight level \d+)|` +
	`squawk (?:\d{4}(?: ident)?|ident)|(?:QNH|QFE|altimeter) [\d.]+|contact .+? on [\d.]+\d|report [\w ]+`)

var rePressItem = regexp.MustCompile(`^(?:QNH|QFE|altimeter) `)

// ReadbackText is the readback expected for an ATC message.
func ReadbackText(last string) string {
	var l []string
	rwy, press := false, false
	for _, x := range reItem.FindAllString(StripAgain(last), -1) {
		if strings.HasPrefix(x, "report ") {
			continue // a "wilco" is enough
		}
		if strings.HasPrefix(x, "contact ") {
			x = strings.TrimPrefix(x, "contact ")
		}
		if rePressItem.MatchString(x) { // a single unit is enough
			if press {
				continue
			}
			press = true
		}
		if strings.HasPrefix(x, "runway ") {
			if rwy {
				continue
			}
			rwy = true
		}
		if !slices.Contains(l, x) {
			l = append(l, x)
		}
	}
	return strings.Join(l, ", ")
}

// Hint is the phrase prompted to the pilot.
type Hint struct {
	Say string `json:"say"` // in English, empty if there is nothing to say
	Why string `json:"why"` // in French
}

// Common words to replace. Reference: ICAO Manual of Radiotelephony.
var looseWords = []struct {
	re  *regexp.Regexp
	tip string
}{
	{phrase.RegexpMust(`\b(ok|okay|yeah|yep|yes)\b`), "Dis « affirm », « roger » ou « wilco », pas « yes » ni « OK »."},
	{phrase.RegexpMust(`\b(no|nope)\b`), "Dis « negative », pas « no »."},
	{phrase.RegexpMust(`\bover and out\b|\bten four\b|\b10 4\b`), "« Over and out » ne se dit pas : ton indicatif suffit."},
	{phrase.RegexpMust(`\b(i want|i would like|i d like|can i|could i|may i|can you|could you|i need|i wanna)\b`), "Dis « request », suivi de ta demande."},
	{phrase.RegexpMust(`\b(please|hello|hi|hey|thanks|thank you|bye)\b`), "Pas de formule de politesse, la fréquence est partagée."},
	{phrase.RegexpMust(`\b(um+|uh+|euh|er)\b`), "Prépare ta phrase avant d'appuyer sur le bouton."},
}

// digitsOf keeps the items whose readback is mandatory.
var reMust = regexp.MustCompile(`runway (\d\d[LRC]?)|heading (\d{3})|(?:climb and maintain|descend and maintain|climb|descend|maintain|altitude) (?:flight level )?(\d+)|squawk (\d{4})`)

var reTen = strings.NewReplacer("runway ", "piste ", "heading ", "cap ", "squawk ", "code ", "climb ", "altitude ", "descend ", "altitude ", "maintain ", "altitude ", "flight level", "niveau")
