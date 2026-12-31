package model

import (
	"slices"
	"strings"
)

// Transponder of each aircraft: modes present and, with *, settings that SRS reads
// in the cockpit. Aircraft marked *: taken from the SRS scripts. The others:
// equipment of the real aircraft. "-": no code to set, including Soviet aircraft,
// whose IFF does not have modes 1 to 4.
var PlaneModes = func() (l []planeMode) {
	for _, s := range strings.Split(strings.TrimSpace(`
1234*: FA-18, EA-18G, F-15E, F-4E, M-2000, Mirage-F1, AH-64, F-16, A-10C, F-14
134*: C-101, F-100D, F-5E, JF-17, MB-339, SA342, UH-1H
34*: AJS37
123*: VSN_F104C
1234: AV8B, C-130J, CH-47, OH58D, UH-60, MH-60, SH-60, F-15C, A-10A, VSN_F4, T-45
123: F-104G, F-86F, A-4E, OH-6A, AH-6J, MH-6J, Hercules
3: MiG-29G, A-29B, Hawk, PUCARA, SK-60, SK60
-: MiG-15, MiG-19, MiG-21, MiG-29, Su-, J-11, Ka-50, Mi-8, Mi-24, L-39, Yak-52, Christen, P-47, P-51, TF-51, F4U, Bf-109, FW-190, Spitfire, Mosquito, La-7, I-16
`), "\n") {
		m, types, _ := strings.Cut(s, ": ")
		for _, t := range strings.Split(types, ", ") {
			l = append(l, planeMode{strings.ToUpper(t), strings.Trim(m, "*-"), strings.HasSuffix(m, "*")})
		}
	}
	// The most specific name first: MiG-29G before MiG-29.
	slices.SortStableFunc(l, func(a, b planeMode) int { return len(b.Key) - len(a.Key) })
	return
}()

type planeMode struct {
	Key, modes string
	read       bool
}

// ModesOf gives the modes of an aircraft. Unknown type: mode 3 only, the most common.
func ModesOf(typ string) (modes string, read bool) {
	u := strings.ToUpper(typ)
	for _, x := range PlaneModes {
		if strings.HasPrefix(u, x.Key) {
			return x.modes, x.read
		}
	}
	return "3", false
}
