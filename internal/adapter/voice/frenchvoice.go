package voice

import (
	"fmt"
	"regexp"
	"strings"

	"ogma/internal/domain/phrase"
)

// French text to IPA phonemes, by rules: radio vocabulary is small and French
// spelling is regular. Exceptions are in frWords.

var frUnits = strings.Fields("zéro un deux trois quatre cinq six sept huit neuf dix onze douze treize quatorze quinze seize dix-sept dix-huit dix-neuf")
var frTens = strings.Fields("- - vingt trente quarante cinquante soixante soixante quatre-vingt quatre-vingt")

// frNumber writes an integer in words.
func frNumber(n int) string {
	switch {
	case n < 0:
		return "moins " + frNumber(-n)
	case n < 20:
		return frUnits[n]
	case n < 100:
		t, u := n/10, n%10
		if t == 7 || t == 9 {
			u += 10
		}
		switch {
		case u == 0:
			return frTens[t]
		case (u == 1 || u == 11) && t < 8:
			return frTens[t] + " et " + frUnits[u]
		}
		return frTens[t] + "-" + frUnits[u]
	case n < 1000:
		s := "cent"
		if n >= 200 {
			s = frUnits[n/100] + " cent"
		}
		if n%100 > 0 {
			s += " " + frNumber(n%100)
		}
		return s
	case n < 1000000:
		s := "mille"
		if n >= 2000 {
			s = frNumber(n/1000) + " mille"
		}
		if n%1000 > 0 {
			s += " " + frNumber(n%1000)
		}
		return s
	}
	return frDigits(fmt.Sprint(n))
}

func frDigits(s string) string {
	var o []string
	for _, r := range s {
		if r >= '0' && r <= '9' {
			o = append(o, frUnits[r-'0'])
		}
	}
	return strings.Join(o, " ")
}

var (
	reFrFreq   = regexp.MustCompile(`\b(\d+)\.(\d+)\b`)
	reFrDigits = regexp.MustCompile(`\b(transpondez|code|affichez|affiche|lis|reçois) (\d{4})\b`)
	reFrCall   = regexp.MustCompile(`\b(\d+)-(\d+)\b`)
	reFrType   = regexp.MustCompile(`\b([A-Z][A-Za-z]{0,3})-(\d+)[A-Z]?\b`)
	reFrNum    = regexp.MustCompile(`\d+`)
	reFrAcr    = regexp.MustCompile(`\b[A-Z]{1,4}\b`)
)

// frLetters spells out an acronym.
var frLetters = strings.Fields("a bé cé dé e effe gé ache i ji ka elle emme enne o pé cu erre esse té u vé doublevé ixe igrec zède")

// frCodes: English code words, written the way a French pilot says them.
var frCodes = map[string]string{
	"braa": "bra", "hot": "hotte", "flank": "flanque", "beam": "bime", "drag": "drague", "bogey": "bogui", "tally": "tali", "shack": "chaque",
	"clean": "cline", "angels": "énjeulse", "ball": "bôle", "bolter": "bolteur", "paddles": "padeulse", "marshal": "marchal", "warrior": "ouarior", "case": "quéïsse",
	"charlie": "charli", "platform": "platforme", "break": "bréque", "parrot": "parotte", "sweet": "souite", "sour": "saoueur", "declare": "dicleur", "dope": "dope", "magic": "madjique", "overlord": "oveurlorde", "wizard": "ouizarde", "darkstar": "darkstar",
}

var frCode = regexp.MustCompile(`(?i)\b(braa|hot|flank|beam|drag|bogey|tally|shack|clean|angels|ball|bolter|paddles|marshal|warrior|case|charlie|platform|parrot|sweet|sour|declare|magic|overlord|wizard|darkstar)\b`)

// spokenFr turns the displayed French text into text to pronounce.
func spokenFr(s string) string {
	num := func(m string) string {
		if len(m) > 1 && m[0] == '0' {
			return frDigits(m)
		}
		n := 0
		fmt.Sscan(m, &n)
		return frNumber(n)
	}
	s = phrase.ReSide.ReplaceAllStringFunc(s, func(m string) string {
		return m[:2] + map[byte]string{'L': " gauche", 'R': " droite", 'C': " centrale"}[m[2]]
	})
	s = reFrDigits.ReplaceAllStringFunc(s, func(m string) string {
		p := reFrDigits.FindStringSubmatch(m)
		return p[1] + " " + frDigits(p[2])
	})
	s = reFrFreq.ReplaceAllStringFunc(s, func(m string) string {
		p := reFrFreq.FindStringSubmatch(m)
		return num(p[1]) + " décimale " + frDigits(p[2])
	})
	s = reFrType.ReplaceAllString(s, "$1 $2")
	s = reFrCall.ReplaceAllStringFunc(s, func(m string) string { return strings.ReplaceAll(m, "-", " ") })
	s = reFrNum.ReplaceAllStringFunc(s, func(m string) string { return " " + num(m) + " " })
	s = phrase.LocalSpoken.Replace(s)
	s = frCode.ReplaceAllStringFunc(s, func(m string) string { return frCodes[strings.ToLower(m)] })
	s = strings.ReplaceAll(s, "TACAN", "Tacane")
	s = reFrAcr.ReplaceAllStringFunc(s, func(m string) string {
		if m == "A" || m == "À" {
			return "à"
		}
		var o []string
		for _, r := range m {
			o = append(o, frLetters[r-'A'])
		}
		return strings.Join(o, " ")
	})
	return strings.Join(strings.Fields(strings.ReplaceAll(s, " ,", ",")), " ")
}

// frWords gives the words the rules would misread.
var frWords = map[string]string{
	"un": "œ̃", "deux": "dø", "trois": "tʁwɑ", "quatre": "katʁ", "cinq": "sɛ̃k", "six": "sis", "sept": "sɛt", "huit": "ɥit", "neuf": "nœf", "dix": "dis",
	"onze": "ɔ̃z", "douze": "duz", "vingt": "vɛ̃", "cent": "sɑ̃", "mille": "mil", "milles": "mil", "et": "e", "est": "ɛst", "ouest": "wɛst", "sud": "syd", "nord": "nɔʁ",
	"les": "le", "des": "de", "mes": "me", "tes": "te", "ses": "se", "de": "də", "le": "lə", "ne": "nə", "que": "kə", "ce": "sə", "se": "sə", "je": "ʒə", "te": "tə", "me": "mə",
	"piste": "pist", "vent": "vɑ̃", "pieds": "pje", "pied": "pje", "nœuds": "nø", "nœud": "nø", "êtes": "ɛt", "es": "ɛ", "ident": "idɑ̃", "fuel": "fjul", "qnh": "kyɛnaʃ",
	"alfa": "alfa", "alpha": "alfa", "charlie": "ʃaʁli", "écho": "eko", "echo": "eko", "foxtrot": "fɔkstʁɔt", "golf": "ɡɔlf", "hotel": "otɛl", "india": "india", "juliett": "ʒyljɛt",
	"mike": "majk", "november": "novɛmbɛʁ", "oscar": "ɔskaʁ", "quebec": "kebɛk", "romeo": "ʁomeo", "sierra": "sjɛʁa", "uniform": "ynifɔʁm", "victor": "viktɔʁ", "whiskey": "wiski",
	"x-ray": "iksʁɛ", "yankee": "jɑ̃ki", "zulu": "zulu", "bravo": "bʁavo", "delta": "dɛlta", "kilo": "kilo", "lima": "lima", "papa": "papa", "tango": "tɑ̃ɡo",
	"tour": "tuʁ", "sol": "sɔl", "radar": "ʁadaʁ", "cap": "kap", "ils": "il", "monsieur": "məsjø", "affirm": "afɛʁm", "finale": "final", "parking": "paʁkiŋ", "train": "tʁɛ̃",
	"trafic": "tʁafik", "hélicoptère": "elikɔptɛʁ", "relief": "ʁəljɛf", "secours": "səkuʁ", "gaz": "ɡaz", "vers": "vɛʁ", "plus": "ply", "tous": "tus", "avec": "avɛk", "hors": "ɔʁ",
	"maintenez": "mɛ̃təne", "appareil": "apaʁɛj", "seuil": "sœj", "soleil": "sɔlɛj", "œil": "œj", "second": "səɡɔ̃", "seconde": "səɡɔ̃d", "secondes": "səɡɔ̃d", "break": "bʁɛk", "leader": "lidœʁ",
	"bienvenue": "bjɛ̃vəny", "bien": "bjɛ̃", "rien": "ʁjɛ̃", "point": "pwɛ̃", "suspend": "syspɑ̃", "alignez-vous": "aliɲe vu", "équipier": "ekipje", "ravitailleur": "ʁavitajœʁ", "ailier": "elje",
	"mirage": "miʁaʒ", "hornet": "ɔʁnɛt", "viper": "vajpœʁ", "eagle": "iɡœl", "tomcat": "tɔmkat", "warthog": "waʁtɔɡ", "falcon": "falkɔn", "mig": "miɡ", "sukhoi": "sukɔj", "harrier": "aʁje",
	"growler": "ɡʁolœʁ", "super": "sypɛʁ", "starfighter": "staʁfajtœʁ", "skyhawk": "skajok", "goshawk": "ɡɔsok", "hawk": "ok", "intruder": "intʁudœʁ", "viggen": "viɡɛn", "mustang": "mystɑ̃ɡ",
	"thunderbolt": "tœndœʁbɔlt", "spitfire": "spitfajœʁ", "wulf": "vulf", "hercules": "ɛʁkylɛs", "tucano": "tukano", "pucara": "pukaʁa", "christen": "kʁistɛn", "lavochkin": "lavɔtʃkin", "emme": "ɛm", "tacane": "takan",
	"center": "sɑ̃tɛʁ", "kingpin": "kiŋpin", "faut": "fo", "tient": "tjɛ̃", "aux": "o", "os": "ɔs", "gendarme": "ʒɑ̃daʁm", "colt": "kɔlt", "visuel": "vizɥɛl", "actuelle": "aktɥɛl", "actuel": "aktɥɛl",
	"batoumi": "batumi", "koutaïssi": "kutaisi", "tbilissi": "tbilisi", "sotchi": "sɔtʃi", "senaki": "senaki", "ident.": "idɑ̃", "attente": "atɑ̃t", "touch": "tœtʃ", "go": "ɡo", "and": "and",
}

const (
	frVowels = "aeiouyàâäéèêëîïôöùûüœæ"
	frFront  = "eiyéèêëîï"
)

type frRule struct {
	in, out string
	next    string // "": always; "C": consonant or end; "$": end; "V": vowel; "F": front vowel; "A": back vowel; "P": p or b
	prevV   bool   // only after a vowel
}

// Order matters: the first rule that applies wins.
var frRules = []frRule{
	{"eaux", "o", "$", false}, {"eau", "o", "", false}, {"aux", "o", "$", false}, {"au", "o", "", false},
	{"ouill", "uj", "", false}, {"euill", "œj", "", false}, {"eill", "ɛj", "", false}, {"aill", "aj", "", false}, {"eil", "ɛj", "$", false}, {"ail", "aj", "$", false}, {"euil", "œj", "$", false},
	{"oin", "wɛ̃", "C", false}, {"ien", "jɛ̃", "C", false}, {"ein", "ɛ̃", "C", false}, {"ain", "ɛ̃", "C", false}, {"aim", "ɛ̃", "C", false}, {"yen", "jɛ̃", "C", false},
	{"tion", "sjɔ̃", "C", false}, {"tionn", "sjɔn", "", false}, {"ssion", "sjɔ̃", "C", false},
	{"oî", "wa", "", false}, {"oi", "wa", "", false}, {"oy", "waj", "V", false}, {"ay", "ɛj", "V", false}, {"ay", "ɛ", "", false}, {"ey", "ɛ", "", false},
	{"œu", "œ", "", false}, {"œ", "œ", "", false}, {"eux", "ø", "$", false}, {"euse", "øz", "", false}, {"eu", "ø", "$", false}, {"eur", "œʁ", "", false}, {"eu", "ø", "", false},
	{"oui", "wi", "", false}, {"ou", "u", "", false}, {"où", "u", "", false}, {"oû", "u", "", false},
	{"ail", "aj", "$", false}, {"aî", "ɛ", "", false}, {"ai", "ɛ", "", false}, {"ei", "ɛ", "", false},
	{"emm", "am", "", false}, {"enn", "ɛn", "", false}, {"ann", "an", "", false}, {"onn", "ɔn", "", false}, {"omm", "ɔm", "", false}, {"amm", "am", "", false}, {"imm", "im", "", false}, {"inn", "in", "", false},
	{"an", "ɑ̃", "C", false}, {"am", "ɑ̃", "P", false}, {"en", "ɑ̃", "C", false}, {"em", "ɑ̃", "P", false}, {"in", "ɛ̃", "C", false}, {"im", "ɛ̃", "P", false}, {"yn", "ɛ̃", "C", false},
	{"on", "ɔ̃", "C", false}, {"om", "ɔ̃", "P", false}, {"un", "œ̃", "C", false}, {"um", "œ̃", "P", false},
	{"sch", "ʃ", "", false}, {"chr", "kʁ", "", false}, {"ch", "ʃ", "", false}, {"ph", "f", "", false}, {"gn", "ɲ", "", false}, {"th", "t", "", false}, {"rh", "ʁ", "", false}, {"kh", "k", "", false}, {"dj", "dʒ", "", false}, {"sh", "ʃ", "", false},
	{"cqu", "k", "", false}, {"qu", "k", "", false}, {"q", "k", "", false}, {"gu", "ɡ", "F", false}, {"ge", "ʒ", "A", false}, {"g", "ʒ", "F", false}, {"gg", "ɡ", "", false}, {"g", "ɡ", "", false},
	{"ccè", "ksɛ", "", false}, {"cc", "k", "", false}, {"sc", "s", "F", false}, {"c", "s", "F", false}, {"ck", "k", "", false}, {"c", "k", "", false}, {"ç", "s", "", false},
	{"ss", "s", "", false}, {"s", "z", "V", true}, {"s", "s", "", false}, {"ill", "ij", "V", false}, {"ll", "l", "", false}, {"tt", "t", "", false}, {"pp", "p", "", false}, {"ff", "f", "", false}, {"rr", "ʁ", "", false}, {"nn", "n", "", false}, {"mm", "m", "", false}, {"bb", "b", "", false}, {"dd", "d", "", false},
	{"er", "e", "$", false}, {"ez", "e", "$", false}, {"et", "ɛ", "$", false},
	{"é", "e", "", false}, {"è", "ɛ", "", false}, {"ê", "ɛ", "", false}, {"ë", "ɛ", "", false}, {"à", "a", "", false}, {"â", "ɑ", "", false}, {"î", "i", "", false}, {"ï", "i", "", false}, {"ô", "o", "", false}, {"û", "y", "", false}, {"ù", "y", "", false},
	{"ui", "ɥi", "", false}, {"i", "j", "V", false}, {"y", "j", "V", false}, {"i", "i", "", false}, {"y", "i", "", false}, {"u", "y", "", false}, {"a", "a", "", false},
	{"o", "o", "$", false}, {"o", "ɔ", "", false}, {"x", "ɡz", "V", false}, {"x", "ks", "", false}, {"j", "ʒ", "", false}, {"r", "ʁ", "", false}, {"w", "w", "", false}, {"h", "", "", false},
}

func isIn(set string, r rune) bool { return strings.ContainsRune(set, r) }

func hasVowel(r []rune) bool {
	for _, x := range r {
		if isIn(frVowels, x) {
			return true
		}
	}
	return false
}

// frVerbs: the -ent ending of these words is silent.
var frVerbs = map[string]bool{"restent": true, "roulent": true, "suivent": true, "arrivent": true, "atterrissent": true, "prennent": true}

const frNuclei = "aeiouyɑɔɛœøəɥɪ"

// stressFr puts the stress on the last full vowel.
func stressFr(p string) string {
	r := []rune(p)
	for i := len(r) - 1; i >= 0; i-- {
		if isIn("aeiouyɑɔɛœø", r[i]) {
			return string(r[:i]) + "ˈ" + string(r[i:])
		}
	}
	return p
}

// Small words attached to the next one: unstressed.
var frWeak = map[string]bool{"de": true, "le": true, "la": true, "les": true, "des": true, "du": true, "à": true, "au": true, "aux": true, "en": true, "et": true, "ou": true, "un": true, "une": true, "sur": true, "par": true, "pour": true, "votre": true, "vous": true, "dans": true, "ne": true, "que": true, "se": true, "il": true, "ce": true}

// Liaisons and elisions useful on the radio.
var frLiaison = map[string]string{"les": "z", "des": "z", "vous": "z", "en": "n", "deux": "z", "trois": "z", "aux": "z", "dans": "z", "un": "n", "vingt": "t"}

// frPlain: common words written with a capital in a station name.
var frPlain = map[string]bool{"approche": true, "tour": true, "sol": true, "radar": true, "contrôle": true, "piste": true, "nord": true, "sud": true, "est": true, "ouest": true, "pont": true, "lac": true, "mer": true, "noire": true, "militaire": true, "centre": true, "entrée": true, "pilote": true}

// sayFr speaks a French text. The model only has two voices: a slight pitch shift
// makes six of them.
func (s *Synth) sayFr(text string, voice int, speed float32) ([]float32, int) {
	var cps, lens []int32
	for _, x := range phonemizeFr(spokenFr(text)) {
		cps, lens = append(cps, x...), append(lens, int32(len(x)))
	}
	if len(lens) == 0 {
		return nil, 0
	}
	k := []float32{1, 0.94, 1.06}[voice/2%3]
	pcm, rate := s.SayPhonemes(cps, lens, voice%2, speed/k)
	return pcm, int(float32(rate) * k)
}
