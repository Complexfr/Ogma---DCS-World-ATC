package desk

import (
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
)

// ATIS: recorded airfield message, played in a loop when a radio is tuned to its
// frequency. The letter changes when conditions change.

type Atis struct {
	f      *geo.Airfield
	letter int
	at     time.Time // time of the recording
	key    string    // runway, pressure and weather
	dir    float64
	kt     float64
	windOK bool
}

func (a *Atis) name() string {
	w := phrase.Alphabet[a.letter]
	return strings.ToUpper(w[:1]) + w[1:]
}
