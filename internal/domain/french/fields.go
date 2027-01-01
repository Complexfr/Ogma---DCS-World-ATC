package french

import (
	"regexp"
	"strings"

	"ogma/internal/domain/geo"
)

// fieldNames matches the airfields of every map, as in "directe Gudauta", and the French
// spellings that the list below puts back in the name of DCS.
func fieldNames() string {
	l := []string{"batoumi", "koutais+i", "kobouleti", "soukhoumi", "goudaouta", "sotchi", "tbilissi", "naltchik", "guelendjik"}
	for _, f := range geo.Fields {
		if n := strings.TrimSpace(ReFrSpace.ReplaceAllString(FrPlainText.Replace(strings.ToLower(f.Name)), " ")); len(n) > 3 {
			l = append(l, regexp.QuoteMeta(n))
		}
	}
	return strings.Join(l, "|")
}
