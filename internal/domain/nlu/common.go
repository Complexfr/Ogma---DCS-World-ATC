package nlu

import (
	"strings"

	"ogma/internal/domain/phrase"
)

// commonWords change nothing to what a request asks for. A word that may turn it round, delay it or
// put a condition on it is left out on purpose: not, no, cannot, without, unless, after, until, when, if, but,
// instead, later, before, only, except. Nothing is lost by forgetting a word here: ATC asks.
// The last line is the French that the translation leaves: ne, pas, plus, sans, apres, avant, quand and si stay out too.
var commonWords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`
 a an the this our my your we i us me you it im ive id were weve
 gonna am are is be been have has had will would could can may shall should do lets let
 to for of on in at from via with by into over and then out up as
 please thanks thank sir hello hi good morning evening afternoon day uh um er okay ok roger copy copied now also here there just again
 request requesting requests like want wanting wish need ask asking looking permission get take go going proceed ready report reporting able
 runway active engine engines stand ships due turning expedite expedited cleared practice training towards taxiway holding hold point position parking ramp field airfield airport base zone control tower ground approach radar departure arrival military
 traffic pattern circuit final flight ship aircraft jet jets plane heading direct altitude level feet foot miles mile km degrees knots thousand hundred angels
 left right center north south east west northeast northwest southeast southwest northern southern eastern western side
 land landing takeoff taxi startup touchandgo lowpass full stop straightin downwind overhead break initial inbound outbound short long
 information use vfr ifr visual ils altimeter squawk mode
 alpha bravo charlie delta echo foxtrot golf hotel india juliet juliett kilo lima mike november oscar papa quebec romeo sierra tango uniform victor whiskey xray yankee zulu
 hornet viper eagle falcon tomcat harrier warthog hog mirage threshold
 ai se sera vers passe passer pouvez arrive retourne instructions`) {
		m[w] = true
	}
	return m
}()

// reValue: a number, a runway, a reporting point, a type of aircraft ("f16").
var reValue = phrase.RegexpMust(`^(?:[a-z]{0,2}\d+[a-z]?|point_\w+|[a-z])$`)

func common(w string) bool {
	if commonWords[w] || reValue.MatchString(w) || stationWords[w] {
		return true
	}
	_, place := placeNames[w]
	return place || FieldKeys()[w] != nil
}
