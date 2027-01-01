package aircraft

import (
	"strings"
	"testing"
)

// The longest spelling wins, line by line: an exception only says what is different.
func TestOf(t *testing.T) {
	for typ, want := range map[string]Type{
		"FA-18C_hornet": {Name: "F/A-18C Hornet", Spoken: "Hornet", Pressure: "inhg", Hook: true, Deck: true, Transponder: "1234", Srs: true, Channels: true},
		"MiG-29A":       {Name: "MiG-29A", Spoken: "MiG", Pressure: "mmhg", Channels: true},
		"MiG-29G":       {Name: "MiG-29G", Spoken: "MiG", Pressure: "hpa", Transponder: "3", Channels: true},
		"MiG-21Bis":     {Name: "MiG-21bis", Spoken: "MiG", Pressure: "mmhg"},
		"Su-33":         {Name: "Su-33", Spoken: "Sukhoi", Pressure: "mmhg", Hook: true, Deck: true, Channels: true},
		"A-10C_2":       {Name: "A-10C II", Spoken: "A-10", Pressure: "inhg", Ils: true, Transponder: "1234", Srs: true, Channels: true},
		"KC135MPRS":     {Name: "KC135MPRS", Spoken: "tanker", Heavy: true, Ils: true, Hook: true, Tanker: true, Transponder: "3", Channels: true},
		"Tu-22M3":       {Name: "Tu-22M3", Spoken: "aircraft", Ils: true, Hook: true, Transponder: "3", Channels: true},
		"Tu-95MS":       {Name: "Tu-95MS", Spoken: "aircraft", Heavy: true, Ils: true, Hook: true, Transponder: "3", Channels: true},
		"Nobody_knows":  {Name: "Nobody knows", Spoken: "aircraft", Ils: true, Hook: true, Transponder: "3", Channels: true},
		"":              {Spoken: "aircraft", Ils: true, Hook: true, Transponder: "3", Channels: true},
	} {
		if got := Of(typ); got != want {
			t.Errorf("%s\n got %+v\nwant %+v", typ, got, want)
		}
		if got := Of(strings.ToLower(typ)); got.Spoken != want.Spoken {
			t.Errorf("%s in small letters: %s", typ, got.Spoken)
		}
	}
}

// The old lists forgot most helicopters: Ogma gave them runways and radar vectors, and sent
// them to the cable.
func TestHelicopters(t *testing.T) {
	for _, typ := range strings.Fields("UH-1H UH-60A UH-60L MH-60R SH-60B SH-3W AH-1W AH-64D_BLK_II AH-6J MH-6J OH-6A OH-58D OH58D CH-47Fbl1 CH-53E SA342L Ka-27 Ka-50_3 Mi-8MT Mi-24P Mi-26 Mi-28N") {
		if x := Of(typ); !x.Helicopter || x.Spoken != "helicopter" || x.Hook || !x.Deck {
			t.Errorf("%s: %+v", typ, x)
		}
	}
}

func TestReadRefuses(t *testing.T) {
	for _, text := range []string{"[Su-]\nils = maybe\n", "[Su-]\nwings = 2\n", "ils = no\n"} {
		if _, err := read(text); err == nil {
			t.Errorf("%q should be refused", text)
		}
	}
}

// A word of the file must be one that the code understands.
func TestWords(t *testing.T) {
	for _, x := range prefixes {
		p := Of(x.text)
		if !strings.Contains(" inhg mmhg hpa  ", " "+p.Pressure+" ") || strings.Trim(p.Transponder, "1234") != "" {
			t.Errorf("[%s] %+v", x.text, p)
		}
	}
}

// The names may come from the network: they must not fill the memory.
func TestManyTypes(t *testing.T) {
	for i := range 5000 {
		Of(strings.Repeat("x", i))
	}
	if len(known) > 1001 {
		t.Error(len(known), "types kept")
	}
}
