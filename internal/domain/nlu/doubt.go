package nlu

import (
	"slices"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/phrase"
)

var (
	// reRefuses: one missed "not" reverses the request, so nothing is guessed from such a message. Both
	// languages are read: a French message is only partly translated.
	reRefuses = phrase.RegexpMust(`\b(?:not|no|nope|never|negative|unable|cannot|without|cancel\w*|disregard|abort\w*)\b|\b\w+n['’]t\b|\b(?:dont|cant|wont|isnt|arent|wasnt|didnt|doesnt|havent|hasnt|couldnt|wouldnt|shouldnt)\b` +
		`|\bn['’]|\b(?:ne|pas|non|negatif|impossible|sans|jamais|aucun\w*|annul\w*|abandon\w*|plus de)\b`)

	// reDistress: what may be an emergency is said again, never guessed. "engine" alone is not one: it is also
	// how pilots ask to start up.
	reDistress = phrase.RegexpMust(`\b(?:may ?day|pan|emergenc\w*|distress|fire|smoke|flame ?out|fail\w*|lost|fuel|bingo|hydraulic\w*|eject\w*|bail\w*|crash\w*|injur\w*|wounded|damage\w*|going down` +
		`|ditch\w*|collision|collided|mid ?air|leak\w*|gliding|malfunction\w*|problem\w*|trouble|vibrat\w*|(?:been|got|are|were|took a) hit|hit by` +
		`|(?:engines?|motors?)(?: \w+){0,2} (?:out|quit|dead|died|stopped|gone|seized)|dead engines?|no (?:engines?|power|thrust)|loss of \w+|(?:power|thrust|control) loss)\b` +
		`|\b(?:urgence\w*|detresse|feu|fumee|incendie|panne|perdu\w*|perte|carburant|petrole|hydraulique\w*|bless\w*|endommag\w*|touche par|probleme\w*|avarie\w*|fuite\w*|amerri\w*|vibr\w*|(?:ete|sommes|suis) touches?|moteurs?(?: [\w'’]+){0,2} (?:coupe|arrete|eteint|mort|lache)s?)\b`)
)

// MayAsk tells whether the meaning of a message that is not sure may be looked for elsewhere
// than in the rules. norm is the message once normalised, without the station and the callsign; said,
// what the pilot said.
func MayAsk(norm, said string) bool {
	n := len(strings.Fields(norm))
	if n < config.Aid.WordsMin || n > config.Aid.WordsMax {
		return false
	}
	t := strings.ToLower(norm + " . " + phrase.NoAccents(strings.ToLower(said)))
	return !reRefuses.MatchString(t) && !reDistress.MatchString(t)
}

// Refuses tells whether a message, once normalised, says no or takes something back.
func Refuses(norm string) bool { return reRefuses.MatchString(norm) }

// Examples gives sentences that ask for a request in plain words, none if the rules are enough.
func Examples(intent string) []string { return slices.Clone(examples[intent]) }
