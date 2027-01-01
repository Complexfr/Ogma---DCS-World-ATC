package aircraft

import (
	"strings"
	"testing"
)

// The longest spelling wins, line by line: an exception only says what is different.
func TestOf(t *testing.T) {
	for typ, want := range map[string]Type{
		"FA-18C_hornet": {Name: "F/A-18C Hornet", Spoken: "Hornet", Pressure: "inhg", Hook: true, Deck: true, Transponder: "1234", Srs: true, Channels: true},
		"C-130J-30":     {Name: "C-130J-30", Spoken: "Hercules", Heavy: true, Pressure: "inhg", Ils: true, Transponder: "1234", Channels: true},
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

// What was wrong or missing, checked in the manuals of the modules, their files or the scripts of
// SimpleRadio: the landing system, the scale of the altimeter, the hook that DCS simulates.
func TestCockpits(t *testing.T) {
	type cockpit struct {
		ils      bool
		pressure string
		hook     bool
	}
	for typ, want := range map[string]cockpit{
		"F-4E-45MC":         {true, "inhg", true},
		"VSN_F4B":           {false, "inhg", true},
		"JF-17":             {true, "inhg", false},
		"UH-1H":             {true, "inhg", false},
		"UH-60L_DAP":        {true, "inhg", false},
		"UH-60A":            {false, "inhg", false},
		"F-100D":            {false, "inhg", true},
		"F-15C":             {true, "inhg", false},
		"F-15ESE":           {true, "inhg", true},
		"F-86F Sabre":       {false, "inhg", false},
		"M-2000C":           {true, "hpa", false},
		"Mirage-F1EE":       {true, "hpa", false},
		"AJS37":             {false, "hpa", false},
		"C-101CC":           {true, "hpa", false},
		"SA342M":            {false, "hpa", false},
		"SpitfireLFMkIX":    {false, "hpa", false},
		"MosquitoFBMkVI":    {false, "hpa", false},
		"Bf-109K-4":         {false, "hpa", false},
		"FW-190D9":          {false, "hpa", false},
		"L-39ZA":            {false, "mmhg", false},
		"Christen Eagle II": {true, "", false},
		"A-6E":              {true, "inhg", true},
	} {
		x := Of(typ)
		if got := (cockpit{x.Ils, x.Pressure, x.Hook}); got != want {
			t.Errorf("%s: got %v, want %v", typ, got, want)
		}
	}
	for _, typ := range []string{"KJ-2000", "An-26B", "An-30M", "A-50", "C-130", "C-130J-30"} {
		if !Of(typ).Heavy {
			t.Error(typ, "is not heavy")
		}
	}
}

// Two types with the same word are taken for the same aircraft in a formation (desk/state.go): an
// aircraft that a player can fly needs its own.
func TestSpoken(t *testing.T) {
	for _, typ := range strings.Split("A-4E-C,AJS37,AV8BNA,Bf-109K-4,C-101CC,EA-18G,F-100D,F-104G,F-4E-45MC,F-5E-3,F-86F Sabre,F4U-1D,FW-190A8,Hawk,J-11A,JF-17,L-39C,M-2000C,MosquitoFBMkVI,P-47D-40,P-51D,SpitfireLFMkIX,T-45", ",") {
		if x := Of(typ); x.Spoken == "aircraft" {
			t.Error(typ, "has no name on the radio")
		}
	}
}

// The old lists forgot most helicopters: Ogma gave them runways and radar vectors, and sent
// them to the cable.
func TestHelicopters(t *testing.T) {
	for _, typ := range strings.Fields("UH-1H UH-60A UH-60L MH-60R SH-60B SH60B SH-3W AH-1W AH-64D_BLK_II AH-6J MH-6J OH-6A OH-58D OH58D CH-47Fbl1 CH-53E SA342L Ka-27 Ka-50_3 Mi-8MT Mi-24P Mi-26 Mi-28N") {
		if x := Of(typ); !x.Helicopter || x.Spoken != "helicopter" || x.Hook || !x.Deck {
			t.Errorf("%s: %+v", typ, x)
		}
	}
}

// A new mod is not in the file: DCS says whether it is a helicopter. What the file says wins.
func TestRotor(t *testing.T) {
	if x := Of("New mod"); x.Helicopter || !x.Hook {
		t.Errorf("before: %+v", x)
	}
	for _, typ := range []string{"New mod", "Su-27", ""} {
		Rotor(typ)
	}
	if x, want := Of("New mod"), (Type{Name: "New mod", Spoken: "helicopter", Helicopter: true, Deck: true, Transponder: "3", Channels: true}); x != want {
		t.Errorf("\n got %+v\nwant %+v", x, want)
	}
	if Of("Su-27").Helicopter || Of("").Helicopter || Of("New").Helicopter {
		t.Error("another type became a helicopter")
	}
	for i := range 5000 { // the names may come from the network
		Rotor(strings.Repeat("y", i))
	}
	if len(rotors) > 1000 {
		t.Error(len(rotors), "types kept")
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
