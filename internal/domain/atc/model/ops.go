package model

import (
	"regexp"

	"ogma/internal/domain/geo"
)

// ---- Forward air controller ---------------------------------------------------

// Cas is the attack in progress with the forward air controller.
type Cas struct {
	Ids  []string // targeted vehicles
	Pos  geo.Vec
	Desc string
	N    int
	Hot  bool
}

var landKinds = []struct{ re, name string }{
	{`(?i)sa-|s-300|s-75|s-125|kub|buk|osa|tor |tor_|strela|tunguska|2s6|igla|patriot|hawk|roland|rapier|nasams`, "air defense missile"},
	{`(?i)zsu|zu-?23|shilka|vulcan|gepard|flak|s-60|aaa|bofors|ks-19`, "anti-aircraft gun"},
	{`(?i)t-?(34|55|62|72|80|90)|leopard|abrams|m-?1a|challenger|leclerc|merkava|m-?60|chieftain|ztz|tiger|pz`, "tank"},
	{`(?i)bmp|btr|bmd|brdm|mtlb|mt-lb|bradley|m-?113|marder|warrior|lav|stryker|aav|zbd|boman|cobra|hmmwv|hummer`, "armored vehicle"},
	{`(?i)2s|sau|msta|akatsia|gvozd|paladin|m-?109|grad|smerch|uragan|mlrs|dana|howitzer|m-?12|plz`, "artillery"},
	{`(?i)soldier|infantry|paratroop|insurgent|manpad|stinger`, "troops"},
	{`(?i)ural|kamaz|zil|gaz|truck|tr[_ ]|kraz|uaz|atz|atmz|m-?818|land_?rover|bus|bedford|blitz`, "truck"},
}

var landRe = func() (l []*regexp.Regexp) {
	for _, x := range landKinds {
		l = append(l, regexp.MustCompile(x.re))
	}
	return
}()

func landName(t string) string {
	for i, r := range landRe {
		if r.MatchString(t) {
			return landKinds[i].name
		}
	}
	return "vehicle"
}
