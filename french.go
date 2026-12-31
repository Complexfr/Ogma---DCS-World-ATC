package main

import (
	_ "embed"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Optional French: airfield and en-route controllers speak French, and so do the
// AWACS, the JTAC, the carrier and the range, with NATO code words in English.

//go:embed assets/french.txt
var frTable string

//go:embed assets/french-tactical.txt
var frTactical string

type frLine struct {
	re *regexp.Regexp
	to []string // pieces of text; a group goes between two of them
	in []byte   // kind of each group: # $ @
}

var frLines = sync.OnceValue(func() []frLine {
	var out []frLine
	first, last, _ := strings.Cut(frTactical, "\n####")
	for _, l := range strings.Split(first+"\n"+frTable+"\n"+last, "\n") {
		en, fr, ok := strings.Cut(l, " | ")
		if !ok || strings.HasPrefix(l, "# ") && strings.Contains(l, "anglais | fr") {
			continue
		}
		x := frLine{to: regexpMust(`[#$@]`).Split(fr, -1)}
		b := "(?i)^"
		for _, r := range en {
			switch r {
			case '#':
				b += `([\d.]+[LRC]?|\d+-\d+)`
			case '$', '@':
				b += `(.+?)`
			default:
				b += regexp.QuoteMeta(string(r))
				continue
			}
			x.in = append(x.in, byte(r))
		}
		x.re = regexp.MustCompile(b + "$")
		out = append(out, x)
	}
	return out
})

// frTerms translates the single words of a $ group.
var frTerms = map[string]string{
	"north": "nord", "south": "sud", "east": "est", "west": "ouest", "or": "ou", "and": "et", "left": "gauche", "right": "droite", "ahead": "devant",
	"tower": "Tour", "ground": "Sol", "approach": "Approche", "control": "Contrôle", "military": "Militaire", "center": "Centre", "radar": "Radar",
	"visual": "à vue", "precision": "de précision", "aircraft": "avion", "helicopter": "hélicoptère", "two": "deux", "three": "trois", "four": "quatre", "unknown": "inconnu",
	"lake": "Lac", "bridge": "Pont", "sea": "Mer", "black": "Noire", "river": "Rivière", "tactical": "tactique", "x-ray": "X-ray",
}

// frNames: French names of airfields and countries, when they differ.
var frNames = []struct{ en, fr string }{
	{"Batumi", "Batoumi"}, {"Kutaisi", "Koutaïssi"}, {"Kobuleti", "Kobouleti"}, {"Sukhumi", "Soukhoumi"}, {"Gudauta", "Goudaouta"}, {"Sochi", "Sotchi"}, {"Tbilisi", "Tbilissi"},
	{"Nalchik", "Naltchik"}, {"Gelendzhik", "Guelendjik"}, {"Damascus", "Damas"}, {"Cairo", "Le Caire"}, {"Georgia", "Géorgie"}, {"Dunkirk", "Dunkerque"},
}

var frPhrases = strings.NewReplacer("Carrier Tower", "Tour porte-avions", "Carrier Approach", "Approche porte-avions", "Range Control", "Champ de tir", "Black Sea", "Mer Noire", "North East", "Nord-Est", "North West", "Nord-Ouest", "South East", "Sud-Est", "South West", "Sud-Ouest",
	"north east", "nord-est", "north west", "nord-ouest", "south east", "sud-est", "south west", "sud-ouest", "River West", "Rivière Ouest", "I L S", "ILS", "V F R", "VFR", "I F R", "IFR", "V M C", "VMC", " x-ray", " X", " X-ray", " X", " yankee", " Y")

func frPlace(s string) string {
	for _, n := range frNames {
		s = strings.ReplaceAll(s, n.en, n.fr)
	}
	return s
}

// frWordsOf translates a name or a short list word for word.
func frWordsOf(s string) string {
	l := strings.Fields(frPhrases.Replace(frPlace(s)))
	for i, w := range l {
		if t := frTerms[strings.ToLower(w)]; t != "" {
			if unicode.IsUpper(rune(w[0])) {
				r, n := utf8.DecodeRuneInString(t)
				t = string(unicode.ToUpper(r)) + t[n:]
			}
			l[i] = t
		}
	}
	return strings.Join(l, " ")
}

// frPart translates a fragment; ok is false if the table does not know it.
func frPart(s string) (string, bool) {
	for _, x := range frLines() {
		m := x.re.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		o, ok := x.to[0], true
		for i, k := range x.in {
			v := m[i+1]
			switch k {
			case '$':
				if y, good := frPart(v); good {
					v = y
				} else {
					v = frWordsOf(v)
				}
			case '@':
				v = frPlace(v)
			}
			if i+1 < len(x.to) {
				o += v + x.to[i+1]
			}
		}
		return o, ok
	}
	return "", false
}

var reAwacsName = regexp.MustCompile(`^(Magic|Overlord|Wizard|Focus|Darkstar)$`)

// Rest of a list of taxiways: "via Papa, Uniform 2, Tango and Juliett".
var reWays = regexp.MustCompile(`^(?:(?:Alpha|Bravo|Charlie|Delta|Echo|Foxtrot|Golf|Hotel|India|Juliett|Kilo|Lima|Mike|November|Oscar|Papa|Quebec|Romeo|Sierra|Tango|Uniform|Victor|Whiskey|Xray|X-ray|Yankee|Zulu|\d+|and)(?: |$))+$`)

var reStationName = regexp.MustCompile(`^(.+) (Tower|Ground|Approach|Control|Military|Center|Radar)$`)

// toFrench translates an ATC message. missed receives the unknown fragments.
func toFrench(text, callsign string, missed func(string)) string {
	var sentences []string
	for _, s := range strings.Split(strings.TrimSuffix(text, "."), ". ") {
		var l []string
		for _, x := range strings.Split(s, ", ") {
			if x == "" {
				continue
			}
			if strings.EqualFold(x, callsign) {
				l = append(l, x)
				continue
			}
			if reWays.MatchString(x) || reStationName.MatchString(x) || reAwacsName.MatchString(x) {
				l = append(l, frWordsOf(x))
				continue
			}
			y, ok := frPart(x)
			if !ok {
				y = frWordsOf(x)
				if missed != nil {
					missed(x)
				}
			}
			l = append(l, y)
		}
		o := frTidy(strings.Join(l, ", "))
		if r, n := utf8.DecodeRuneInString(o); n > 0 {
			o = string(unicode.ToUpper(r)) + o[n:]
		}
		sentences = append(sentences, o)
	}
	return strings.Join(sentences, ". ") + "."
}

var frElide = regexp.MustCompile(`\b([dD]e|[jJ]e|[lL]e) ([AEIOUÉaeiouéH])`)

// frTidy handles elisions and the meanings of « bonjour ».
func frTidy(s string) string {
	s = strings.NewReplacer("de Le Caire", "du Caire", " au ouest", " à l'ouest", " au est", " à l'est").Replace(s)
	s = frElide.ReplaceAllStringFunc(s, func(m string) string {
		if strings.HasSuffix(m, "H") {
			return m
		}
		return m[:1] + "'" + m[3:]
	})
	if strings.HasSuffix(s, ", bonjour") {
		s = strings.TrimSuffix(s, "bonjour") + "au revoir"
	}
	return s
}

// speaksFrench tells whether a position speaks French.
func (e *Engine) speaksFrench(svc string) bool { return e.French }

// french translates a message when the position speaks French.
func (e *Engine) french(svc, text, callsign string) string {
	if !e.speaksFrench(svc) {
		return text
	}
	return toFrench(text, callsign, nil)
}

// english turns what the pilot says back into English.
func (e *Engine) english(text string) string {
	e.said = ""
	if !e.French {
		return text
	}
	e.said = text
	return fromFrench(text)
}

// shown is the displayed name of a position.
func (e *Engine) shown(p *Pilot, svc string) string {
	if e.speaksFrench(svc) {
		return frWordsOf(e.station(p, svc))
	}
	return e.station(p, svc)
}

var frTips = strings.NewReplacer("« request »", "« demande »", "« negative »", "« négatif »", "« Over and out »", "« Terminé »", "« yes » ni « OK »", "« oui » ni « OK »", "« no »", "« non »", ", going around »", ", remise de gaz »", "« affirm », « roger » ou « wilco »", "« affirm », « reçu » ou « wilco »")

// frFirst puts what ATC orders into the first person.
var frFirst = strings.NewReplacer("alignez-vous et attendez", "je m'aligne et j'attends", "descendez", "je descends", "montez", "je monte", "maintenez avant piste", "je maintiens avant piste", "maintenez position", "je maintiens position", "maintenez", "je maintiens",
	"virez à", "je vire à", "roulez", "je roule", "transpondez", "je transponde", "remettez les gaz", "je remets les gaz", "traversez la", "je traverse la", "mise en route approuvée", "mise en route")

// frSay translates a pilot phrase.
func frSay(s, callsign string) string {
	if s == "" {
		return ""
	}
	o := strings.TrimSuffix(toFrench(s, callsign, nil), ".")
	r, n := utf8.DecodeRuneInString(o)
	o = frFirst.Replace(string(unicode.ToLower(r)) + o[n:])
	r, n = utf8.DecodeRuneInString(o)
	return string(unicode.ToUpper(r)) + o[n:]
}
