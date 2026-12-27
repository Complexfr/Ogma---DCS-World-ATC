package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Texte français vers phonèmes IPA, par règles : le vocabulaire de la radio est
// court et le français s'écrit régulièrement. Les exceptions sont dans frWords.

var frUnits = strings.Fields("zéro un deux trois quatre cinq six sept huit neuf dix onze douze treize quatorze quinze seize dix-sept dix-huit dix-neuf")
var frTens = strings.Fields("- - vingt trente quarante cinquante soixante soixante quatre-vingt quatre-vingt")

// frNumber écrit un nombre entier en toutes lettres.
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

// frLetters épelle un sigle.
var frLetters = strings.Fields("a bé cé dé e effe gé ache i ji ka elle emme enne o pé cu erre esse té u vé doublevé ixe igrec zède")

// frCodes : mots de code anglais, écrits comme un pilote français les dit.
var frCodes = map[string]string{
	"braa": "bra", "hot": "hotte", "flank": "flanque", "beam": "bime", "drag": "drague", "bogey": "bogui", "tally": "tali", "shack": "chaque",
	"clean": "cline", "angels": "énjeulse", "ball": "bôle", "bolter": "bolteur", "paddles": "padeulse", "marshal": "marchal", "warrior": "ouarior", "case": "quéïsse",
	"charlie": "charli", "platform": "platforme", "break": "bréque", "parrot": "parotte", "sweet": "souite", "sour": "saoueur", "declare": "dicleur", "dope": "dope", "magic": "madjique", "overlord": "oveurlorde", "wizard": "ouizarde", "darkstar": "darkstar",
}

var frCode = regexp.MustCompile(`(?i)\b(braa|hot|flank|beam|drag|bogey|tally|shack|clean|angels|ball|bolter|paddles|marshal|warrior|case|charlie|platform|parrot|sweet|sour|declare|magic|overlord|wizard|darkstar)\b`)

// spokenFr transforme le texte français affiché en texte à prononcer.
func spokenFr(s string) string {
	num := func(m string) string {
		if len(m) > 1 && m[0] == '0' {
			return frDigits(m)
		}
		n := 0
		fmt.Sscan(m, &n)
		return frNumber(n)
	}
	s = reSide.ReplaceAllStringFunc(s, func(m string) string {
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
	s = localSpoken.Replace(s)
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

// frWords donne les mots que les règles liraient mal.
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
	"mirage": "miʁaʒ", "hornet": "ɔʁnɛt", "viper": "vajpœʁ", "eagle": "iɡœl", "tomcat": "tɔmkat", "warthog": "waʁtɔɡ", "falcon": "falkɔn", "mig": "miɡ", "sukhoi": "sukɔj", "harrier": "aʁje", "tacane": "takan",
	"center": "sɑ̃tɛʁ", "kingpin": "kiŋpin", "faut": "fo", "tient": "tjɛ̃", "aux": "o", "os": "ɔs", "gendarme": "ʒɑ̃daʁm", "colt": "kɔlt", "visuel": "vizɥɛl", "actuelle": "aktɥɛl", "actuel": "aktɥɛl",
	"batoumi": "batumi", "koutaïssi": "kutaisi", "tbilissi": "tbilisi", "sotchi": "sɔtʃi", "senaki": "senaki", "ident.": "idɑ̃", "attente": "atɑ̃t", "touch": "tœtʃ", "go": "ɡo", "and": "and",
}

const (
	frVowels = "aeiouyàâäéèêëîïôöùûüœæ"
	frFront  = "eiyéèêëîï"
)

type frRule struct {
	in, out string
	next    string // "" : toujours ; "C" : consonne ou fin ; "$" : fin ; "V" : voyelle ; "F" : voyelle avant
	prevV   bool   // seulement après une voyelle
}

// L'ordre compte : la première règle qui s'applique gagne.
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

// frPhones donne les phonèmes d'un mot. name : nom propre, dont on prononce la fin.
func frPhones(w string, name bool) string {
	if p, ok := frWords[w]; ok {
		return p
	}
	r := []rune(w)
	if !name {
		// Lettres finales muettes.
		if n := len(r); n > 3 && strings.HasSuffix(w, "ent") && !strings.HasSuffix(w, "ment") && frVerbs[w] {
			r = r[:n-3]
			r = append(r, 'e')
		}
		if n := len(r); n > 2 && r[n-1] == 's' {
			r = r[:n-1]
		}
		if n := len(r); n > 2 && isIn("tdpsx", r[n-1]) && !strings.HasSuffix(string(r), "et") && !strings.HasSuffix(string(r), "ct") {
			r = r[:n-1]
		}
	}
	var b strings.Builder
	for i := 0; i < len(r); {
		rest := string(r[i:])
		// e muet ou sourd
		if r[i] == 'e' && !strings.HasPrefix(rest, "eau") {
			end := i == len(r)-1
			switch {
			case end && name && len(r) < 4:
				b.WriteString("e")
				i++
				continue
			case end:
				if i > 1 && len([]rune(b.String())) > 0 && !hasVowel(r[:i]) {
					b.WriteString("ə")
				}
				i++
				continue
			}
		}
		done := false
		for _, k := range frRules {
			if !strings.HasPrefix(rest, k.in) {
				continue
			}
			n := len([]rune(k.in))
			var x rune
			if i+n < len(r) {
				x = r[i+n]
			}
			ok := true
			switch k.next {
			case "$":
				ok = x == 0
			case "C":
				ok = x == 0 || !isIn(frVowels, x) && x != 'h' && x != rune(k.in[len(k.in)-1])
			case "P":
				ok = x == 'p' || x == 'b'
			case "V":
				ok = x != 0 && isIn(frVowels, x)
			case "F":
				ok = x != 0 && isIn(frFront, x)
			case "A":
				ok = x != 0 && isIn("aoâôu", x)
			}
			if k.prevV && (i == 0 || !isIn(frVowels, r[i-1])) {
				ok = false
			}
			if name && k.next == "$" && (k.in == "er" || k.in == "et" || k.in == "ez") {
				b.WriteString("ɛ" + map[string]string{"er": "ʁ", "et": "t", "ez": "z"}[k.in])
				i += n
				done = true
				break
			}
			if ok {
				b.WriteString(k.out)
				i += n
				done = true
				break
			}
		}
		if done {
			continue
		}
		if r[i] == 'e' {
			// Devant deux consonnes ou une consonne finale : ouvert ; sinon sourd.
			c := 0
			for j := i + 1; j < len(r) && !isIn(frVowels, r[j]); j++ {
				c++
			}
			tail := i+1+c == len(r)
			pair := c == 2 && isIn("rl", r[min(i+2, len(r)-1)]) && r[i+1] != r[min(i+2, len(r)-1)]
			switch {
			case name && !tail && c == 1:
				b.WriteString("e")
			case tail || c >= 2 && !pair:
				b.WriteString("ɛ")
			default:
				b.WriteString("ə")
			}
			i++
			continue
		}
		if unicode.IsLetter(r[i]) {
			b.WriteRune(r[i])
		}
		i++
	}
	return b.String()
}

func hasVowel(r []rune) bool {
	for _, x := range r {
		if isIn(frVowels, x) {
			return true
		}
	}
	return false
}

// frVerbs : la finale -ent de ces mots est muette.
var frVerbs = map[string]bool{"restent": true, "roulent": true, "suivent": true, "arrivent": true, "atterrissent": true, "prennent": true}

const frNuclei = "aeiouyɑɔɛœøəɥɪ"

// stressFr place l'accent sur la dernière voyelle pleine.
func stressFr(p string) string {
	r := []rune(p)
	for i := len(r) - 1; i >= 0; i-- {
		if isIn("aeiouyɑɔɛœø", r[i]) {
			return string(r[:i]) + "ˈ" + string(r[i:])
		}
	}
	return p
}

// Petits mots collés au suivant : sans accent.
var frWeak = map[string]bool{"de": true, "le": true, "la": true, "les": true, "des": true, "du": true, "à": true, "au": true, "aux": true, "en": true, "et": true, "ou": true, "un": true, "une": true, "sur": true, "par": true, "pour": true, "votre": true, "vous": true, "dans": true, "ne": true, "que": true, "se": true, "il": true, "ce": true}

// Liaisons et élisions utiles à la radio.
var frLiaison = map[string]string{"les": "z", "des": "z", "vous": "z", "en": "n", "deux": "z", "trois": "z", "aux": "z", "dans": "z", "un": "n", "vingt": "t"}

// phonemizeFr renvoie une suite de points de code par phrase.
func phonemizeFr(text string) [][]int32 {
	var out [][]int32
	var cur strings.Builder
	liaison := ""
	flush := func(end string) {
		s := strings.Trim(cur.String(), " ,")
		cur.Reset()
		liaison = ""
		if s == "" {
			return
		}
		var cp []int32
		for _, r := range s + end {
			cp = append(cp, int32(r))
		}
		out = append(out, cp)
	}
	word := func(w string) {
		w = strings.Trim(w, "'-’")
		if w == "" {
			return
		}
		name := unicode.IsUpper([]rune(w)[0]) && cur.Len() > 0 || strings.ContainsAny(w, "wk")
		w = strings.ToLower(w)
		if frPlain[w] {
			name = false
		}
		parts := []string{w}
		if _, ok := frWords[w]; !ok {
			parts = strings.FieldsFunc(w, func(r rune) bool { return r == '-' || r == '\'' || r == '’' })
		}
		for i, x := range parts {
			apos := i > 0 && len([]rune(parts[i-1])) <= 2 && strings.Contains(w, parts[i-1]+"'")
			if cur.Len() > 0 && !apos {
				cur.WriteByte(' ')
			}
			p := frPhones(x, name)
			if len([]rune(x)) == 1 && i < len(parts)-1 && strings.Contains(w, "'") { // l', d', n'
				p = map[string]string{"c": "s", "j": "ʒ", "r": "ʁ"}[x]
				if p == "" {
					p = x
				}
				cur.WriteString(p)
				liaison = ""
				continue
			}
			if x0 := []rune(x)[0]; liaison != "" && isIn("aeiouéèêàîïœh", x0) && x != "onze" && x != "huit" && x != "et" && x != "ouest" && !name && !apos {
				cur.WriteString(liaison)
			}
			if !frWeak[x] {
				p = stressFr(p)
			}
			cur.WriteString(p)
			liaison = frLiaison[x]
		}
	}
	w := ""
	for _, r := range text + " " {
		if unicode.IsLetter(r) || r == '\'' || r == '-' || r == '’' {
			w += string(r)
			continue
		}
		word(w)
		w = ""
		switch r {
		case '.', '!', '?', ';':
			flush(strings.ReplaceAll(string(r), ";", "."))
		case ',', ':':
			if cur.Len() > 0 {
				cur.WriteString(",")
				liaison = ""
			}
		}
	}
	flush(".")
	return out
}

// frPlain : mots courants écrits avec une majuscule dans un nom de station.
var frPlain = map[string]bool{"approche": true, "tour": true, "sol": true, "radar": true, "contrôle": true, "piste": true, "nord": true, "sud": true, "est": true, "ouest": true, "pont": true, "lac": true, "mer": true, "noire": true, "militaire": true, "centre": true, "entrée": true, "pilote": true}

// sayFr dit un texte français. Le modèle n'a que deux voix : une légère
// transposition en tire six.
func (s *Synth) sayFr(text string, voice int, speed float32) ([]float32, int) {
	var cps, lens []int32
	for _, x := range phonemizeFr(spokenFr(text)) {
		cps, lens = append(cps, x...), append(lens, int32(len(x)))
	}
	if len(lens) == 0 {
		return nil, 0
	}
	k := []float32{1, 0.94, 1.06}[voice/2%3]
	pcm, rate := s.sayPhonemes(cps, lens, voice%2, speed/k)
	return pcm, int(float32(rate) * k)
}
