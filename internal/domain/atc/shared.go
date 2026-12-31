package atc

import (
	"regexp"
	"slices"
	"strings"

	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
)

var dcsCallsigns = strings.Fields("enfield springfield uzi colt dodge ford chevy pontiac hawg boar pig tusk viper venom lobo cowboy python rattler panther wolf weasel wild ninja jedi hornet squid ragin roman sting jury joker ram hawk devil check snake dude thud gunny trek sniper sled best jazz rage tahoe bone dark vader buff dump kenworth heavy trash cargo ascot texaco arco shell overlord magic wizard focus darkstar axeman darknight warrior pointer eyeball moonbeam whiplash finger pinpoint ferret shaba playboy hammer jaguar deathstar anvil firefly mantis badger apache crow sioux gatling gunslinger hammerhead bootleg palehorse carnivor saber mirage rafale cobra ghost raven falcon eagle bandit maverick iceman")

var reSpokenCall = regexp.MustCompile(`\b([a-z]{3,12}) (\d)[ .]?(\d)?\b`)

// LearnCall remembers a DCS callsign said on the radio by another player.
func LearnCall(text string) string {
	var q nlu.Parsed
	t := nlu.Normalize(text, "", nil, &q)
	for _, m := range reSpokenCall.FindAllStringSubmatch(t, -1) {
		if slices.Contains(dcsCallsigns, m[1]) {
			c := strings.ToUpper(m[1][:1]) + m[1][1:] + " " + m[2]
			if m[3] != "" {
				c += "-" + m[3]
			}
			return c
		}
	}
	return ""
}

// SvcFreqs returns all the frequencies of the station in contact.
func (e *Engine) SvcFreqs(p *Pilot) []float64 {
	switch {
	case station.IsSide(p.Svc):
		return e.StationFreqs(p.Svc)
	case station.EnRoute(p.Svc):
		return e.ZoneFreqs(e.Zone(p), p.Svc)
	case p.Svc == "":
		return e.F.Freqs(station.Tower)
	}
	return e.F.Freqs(p.Svc)
}
