package nlu

import (
	"strings"
	"testing"
)

// The names of aircraft that the dictionary does not have: spelled by guess, they were not
// understandable.
func TestAircraftNames(t *testing.T) {
	for _, w := range strings.Fields("hornet growler tomcat phantom sabre super starfighter skyhawk intruder harrier goshawk mirage viggen hawk mig sukhoi mustang thunderbolt corsair spitfire mosquito messerschmitt focke wulf yak hercules tucano pucara lavochkin christen eagle helicopter tanker") {
		if Cmu()[w] == "" {
			t.Error("no pronunciation:", w)
		}
	}
}
