package mission

import "slices"

var mizStarts = []string{"froid", "chaud", "piste", "vol", "bateau"}

// AI traffic aircraft: none needs a paid module.
var mizKinds = map[string][]string{
	"mixte":     {"C-130", "F-16C_50", "Yak-40", "Tornado GR4", "An-26B", "F-15C", "C-17A", "Su-27"},
	"transport": {"C-130", "Yak-40", "An-26B", "C-17A", "IL-76MD"},
	"chasse":    {"F-16C_50", "F-15C", "Tornado GR4", "Mirage 2000-5", "Su-27", "MiG-29S"},
	"helico":    {"UH-1H", "Mi-8MT", "Mi-24P"},
	"ancien":    {"P-51D", "TF-51D", "SpitfireLFMkIX", "FW-190D9"},
}

const (
	r73, r27 = "{FBC29BFE-3D24-4C64-B81D-941239D12249}", "{9B25D316-0434-4954-868F-D51DB1A38DF0}"
	r60l     = "{B0DBC591-0F52-4F7D-AD7B-51E67725FB81}"
	r60r     = "{275A2855-4A79-4B2D-B082-91EA2ADF4691}"
	r24, r33 = "{CCF898C9-5BC7-49A4-9D1E-C3ED3D5166A1}", "{F1243568-8EF0-49D4-9CB5-4DA90D92BC1D}"
	r40r     = "{4EDBA993-2E34-444C-95FB-549300BF7CAF}"
	r40t     = "{5F26DBC2-FB43-4153-92DE-6BBCE26CB0FF}"
	aim9m    = "{6CEB49FC-DED8-4DED-B053-E1F033FF72D3}"
	aim9mx2  = "{9DDF5297-94B9-42FC-A45E-6E316121CD85}"
	aim7m    = "{8D399DDA-FF81-4F14-904D-099B34FE7918}"
	aim120c  = "{40EF17B7-F508-45de-8566-6FFECC0C1AB8}"
	mica     = "{6D778860-7BB8-4ACB-9E95-BA772C6BBC2C}"
	magic2   = "{FC23864E-3B80-48E3-9C03-4DA8B1D7497B}"
)

// Opponents and their missiles, by pylon.
var mizFoes = map[string]map[int]string{
	"MiG-21Bis":     {1: "{R-13M1}", 2: "{R-3R}", 4: "{R-3R}", 5: "{R-13M1}"},
	"MiG-23MLD":     {2: r24, 3: r60l, 5: r60r, 6: r24},
	"MiG-25PD":      {1: r40t, 2: r40r, 3: r40r, 4: r40t},
	"MiG-29S":       {1: r73, 2: r73, 3: r27, 5: r27, 6: r73, 7: r73},
	"MiG-31":        {1: r60l, 2: r33, 3: r33, 4: r33, 5: r33, 6: r60r},
	"Su-27":         {1: r73, 2: r73, 4: r27, 7: r27, 9: r73, 10: r73},
	"F-4E":          {2: aim9mx2, 3: aim7m, 4: aim7m, 6: aim7m, 7: aim7m, 8: aim9mx2},
	"F-5E-3":        {1: "{AIM-9P5}", 7: "{AIM-9P5}"},
	"F-15C":         {1: aim9m, 3: aim9m, 4: aim120c, 5: aim120c, 7: aim120c, 8: aim120c, 9: aim9m, 11: aim9m},
	"F-16C_50":      {1: aim9m, 2: aim9m, 8: aim9m, 9: aim9m},
	"Mirage 2000-5": {1: magic2, 3: mica, 4: mica, 6: mica, 7: mica, 9: magic2},
	"Bf-109K-4":     {},
	"P-51D":         {},
}

// The groups that a campaign recognises in flight by the start of their name.
const (
	FoeName    = "Hostile "
	TargetName = "Target "
)

// mizShip is an aircraft carrier. icls: it has the American landing system; link: it can
// also guide the landing by data link (Link 4, ACLS).
type mizShip struct {
	ID, Name, Module string
	icls, link       bool
}

var mizBoats = []mizShip{
	{"Stennis", "CVN-74 John C. Stennis", "", true, true},
	{"CVN_71", "CVN-71 Theodore Roosevelt", "Supercarrier", true, true},
	{"CVN_72", "CVN-72 Abraham Lincoln", "Supercarrier", true, true},
	{"CVN_73", "CVN-73 George Washington", "Supercarrier", true, true},
	{"CVN_75", "CVN-75 Harry S. Truman", "Supercarrier", true, true},
	{"LHA_Tarawa", "LHA-1 Tarawa", "", true, false},
	{"KUZNECOW", "Admiral Kuznetsov", "", false, false},
}

// boatOf returns a ship, or an empty one.
func boatOf(id string) mizShip {
	i := slices.IndexFunc(mizBoats, func(b mizShip) bool { return b.ID == id })
	if i < 0 {
		return mizShip{}
	}
	return mizBoats[i]
}

var (
	mizCalls  = []string{"Enfield", "Springfield", "Uzi", "Colt", "Dodge", "Ford", "Chevy", "Pontiac"}
	mizAwacs  = []string{"Overlord", "Magic", "Wizard", "Focus", "Darkstar"}
	mizTanks  = []string{"KC-135", "KC135MPRS", "KC130", "S-3B Tanker", "IL-78M"}
	mizTCall  = []string{"Texaco", "Arco", "Shell"}
	MizSkills = []string{"Average", "Good", "High", "Excellent"}
)

// ---- Writing Lua -----------------------------------------------------------

type tb = map[string]any

type tl = []any // Lua list, numbered from 1

// DCS coalitions, as the editor writes them.
var mizSides = map[string][]int{
	"blue": {21, 11, 8, 80, 28, 26, 13, 5, 16, 6, 15, 20, 12, 40, 45, 9, 46, 10, 3, 4, 1, 2},
	"red":  {18, 24, 27, 81, 34, 37, 19, 38, 0, 43, 47, 68},
}
