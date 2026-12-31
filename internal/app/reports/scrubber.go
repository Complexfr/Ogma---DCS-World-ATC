package reports

import (
	"regexp"
)

// scrubber replaces everything that identifies someone.
type scrubber struct{ re *regexp.Regexp }

func (s scrubber) clean(t string) string {
	t = reHost.ReplaceAllString(t, "[address]")
	t = rePath.ReplaceAllString(t, "[folder]")
	t = reEmail.ReplaceAllString(t, "[address]")
	t = reIP.ReplaceAllString(t, "[address]")
	if s.re != nil {
		t = s.re.ReplaceAllString(t, "[name]")
	}
	return t
}
