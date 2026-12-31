package atc

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Preset channels of the aircraft. DCS does not export them: they come from the
// loaded mission file, read by OgmaHook.lua. A military controller then sends the
// pilot to a channel rather than a frequency.

type PresetBook struct {
	At     time.Time
	Types  map[string][][]float64 // by aircraft type, when they all have the same ones; radio, then channel
	Own    [][]float64            // those of the aircraft of the player on this PC, 0 if the channel is empty
	Type   string
	Src    string
	Busy   []float64 // frequencies used by the mission's other flights and ships
	Side   map[string]float64
	Mil    map[*geo.Zone]float64
	dealt  string // situation at the last allocation
	Logged string
}

// NoPresets: aircraft whose cockpit numbering is not confirmed.
var NoPresets = map[string]bool{"MiG-21Bis": true} // selector from 0 to 19, mission from 1 to 20

func GoodPresets(l [][]float64) bool {
	return slices.ContainsFunc(l, func(r []float64) bool { return slices.ContainsFunc(r, func(f float64) bool { return f > 0 }) })
}

// DtcPresets reads the channels of the cartridge loaded at the start, stored in
// the mission file. Nothing if several cartridges fit.
func DtcPresets(file, plane string, names []string) (out [][]float64) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil
	}
	defer z.Close()
	n := 0
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, "DTC/") || f.UncompressedSize64 > 20<<20 {
			continue
		}
		r, err := f.Open()
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(r, 20<<20))
		r.Close()
		var d struct {
			Type, Name string
			Data       struct {
				COMM map[string]map[string]struct{ Freq, Frequency float64 }
			}
		}
		if err != nil || json.Unmarshal(b, &d) != nil || d.Type != plane {
			continue
		}
		if !slices.Contains(names, d.Name) && !slices.Contains(names, strings.TrimSuffix(path.Base(f.Name), ".dtc")) {
			continue
		}
		l := [][]float64{nil, nil}
		for i := range l {
			for k, c := range d.Data.COMM[fmt.Sprintf("COMM%d", i+1)] {
				ch, err := strconv.Atoi(strings.TrimPrefix(k, "Channel_"))
				if err != nil || ch < 1 || ch > 99 {
					continue
				}
				for len(l[i]) < ch {
					l[i] = append(l[i], 0)
				}
				l[i][ch-1] = max(c.Freq, c.Frequency)
			}
		}
		if GoodPresets(l) {
			out = l
			n++
		}
	}
	if n != 1 {
		return nil
	}
	return out
}

// Channels returns the channels of the pilot's aircraft; nil if they are not known.
func (e *Engine) Channels() [][]float64 {
	b, o := e.Presets, e.Tr.Own
	if b == nil || o == nil {
		return nil
	}
	if !e.Guest && b.Own != nil && b.Type == o.Type {
		return b.Own
	}
	return b.Types[o.Type]
}

func sameFreq(a, b float64) bool { return math.Abs(a-b) < 0.012 }

// channelOf looks for a channel set to one of the frequencies.
func channelOf(pre [][]float64, freqs []float64, bad map[float64]bool) (radio, ch int, f float64) {
	for r, l := range pre {
		for i, x := range l {
			if x > 0 && !bad[x] && slices.ContainsFunc(freqs, func(v float64) bool { return sameFreq(v, x) }) {
				return r + 1, i + 1, x
			}
		}
	}
	return 0, 0, 0
}

// DealChannels gives military stations the aircraft's free channels: their
// frequencies are chosen by Ogma, a mission cannot plan for them. The channels of
// the nearest airfields stay with the towers.
func (e *Engine) DealChannels() {
	b := e.Presets
	if b == nil || e.Guest {
		return
	}
	pre := e.Channels()
	key := fmt.Sprint(e.F.Map, pre, b.Busy)
	if key == b.dealt {
		return
	}
	e.BadCh = nil
	b.dealt, b.Side, b.Mil = key, map[string]float64{}, map[*geo.Zone]float64{}
	if pre == nil || geo.SideFreqs[e.F.Map] == nil {
		return
	}
	type free struct{ f, d float64 }
	var l []free
	for _, r := range pre {
	next:
		for _, x := range r {
			// AM, aviation VHF or UHF; never guard
			if x < 118 || x > 156 && x < 225 || x > 400 || math.Abs(x-121.5) < 0.1 || math.Abs(x-243) < 0.1 {
				continue
			}
			for _, v := range b.Busy {
				if math.Abs(v-x) < 0.05 {
					continue next
				}
			}
			if slices.ContainsFunc(l, func(v free) bool { return sameFreq(v.f, x) }) {
				continue
			}
			d := math.Inf(1)
			for _, f := range geo.Fields {
				if f.Map != e.F.Map {
					continue
				}
				for _, svc := range []string{station.Tower, station.Ground, station.Approach} {
					if slices.ContainsFunc(f.Freqs(svc), func(v float64) bool { return math.Abs(v-x) < 0.05 }) {
						d = min(d, f.Local(e.F.Geo(e.Tr.Own.Pos)).Len())
					}
				}
			}
			if d > 60*geo.Nm {
				l = append(l, free{x, d})
			}
		}
	}
	slices.SortStableFunc(l, func(a, b free) int {
		switch {
		case a.d > b.d:
			return -1
		case a.d < b.d:
			return 1
		}
		return 0
	})
	take := func() float64 {
		f := l[0].f
		l = l[1:]
		return f
	}
	// Essentials first: free channels may run out.
	home := geo.ZoneOf[e.F]
	if len(l) > 0 && !home.Old {
		b.Mil[home] = take()
	}
	for _, svc := range station.Sides {
		if len(l) > 0 {
			b.Side[svc] = take()
		}
	}
	for _, z := range geo.Zones {
		if z.Map == e.F.Map && z != home && !z.Old && len(l) > 0 {
			b.Mil[z] = take()
		}
	}
}

// ZoneFreqs and StationFreqs: frequencies listened to, including the aircraft's channel.
func (e *Engine) ZoneFreqs(z *geo.Zone, svc string) []float64 {
	l := z.Freqs(svc)
	if e.Presets != nil && svc == station.Military && e.Presets.Mil[z] > 0 {
		l = append(slices.Clip(l), e.Presets.Mil[z])
	}
	return l
}

func (e *Engine) StationFreqs(svc string) []float64 {
	l := geo.SideFreqs[e.F.Map][svc]
	if e.Presets != nil && e.Presets.Side[svc] > 0 {
		l = append(slices.Clip(l), e.Presets.Side[svc])
	}
	return l
}

// pushed is the last frequency change requested.
type pushed struct {
	Name      string
	At        time.Time
	freq      string
	Mhz       float64 // frequency of the channel
	Radio, Ch int     // 0: given as a frequency
}

func FreqWords(f float64) string {
	s := strings.TrimRight(fmt.Sprintf("%.3f", f), "0")
	if strings.HasSuffix(s, ".") {
		s += "0"
	}
	return s
}

func (c *pushed) Channel() string {
	if c.Radio > 1 {
		return fmt.Sprintf("radio %d channel %d", c.Radio, c.Ch)
	}
	return fmt.Sprintf("channel %d", c.Ch)
}

// contact says to switch to another position: by channel if a military controller
// is speaking and the aircraft has one, otherwise by frequency.
func (e *Engine) contact(p *Pilot, name string, freqs []float64) string {
	c := pushed{Name: name, At: e.Now(), freq: FreqWords(freqs[0])}
	if p.Svc == station.Military || station.IsSide(p.Svc) && p.Svc != station.Guard {
		c.Radio, c.Ch, c.Mhz = channelOf(e.Channels(), freqs, e.BadCh)
	}
	e.Push = c
	if c.Ch > 0 {
		return "contact " + name + ", push " + c.Channel()
	}
	return "contact " + name + " on " + c.freq
}

// dial tells the pilot, in French, what to set to follow the last handoff.
func (e *Engine) dial(name, freq string) string {
	if c := &e.Push; c.Ch > 0 && c.Name == name {
		s := fmt.Sprintf("le canal %d (%s)", c.Ch, FreqWords(c.Mhz))
		if c.Radio > 1 {
			s += fmt.Sprintf(" de la radio %d", c.Radio)
		}
		return s
	}
	return freq
}

const (
	chWords  = `(?:presets?|pre sets?|present|percent|deprecate|channels?|buttons?|canal|canaux|prereglages?)`
	badWords = `(?:wrong|bad|incorrect|invalid|no good|not (?:good|right|correct|set|programmed|valid|working)|isn ?t|doesn ?t|does not|unable|negative|don ?t have|do not have|no|mauvais\w*|faux|fausse|pas (?:le )?bons?|pas (?:la )?bonne|incorrecte?s?|n ?est pas|n ?ai pas|errone)`
)

var (
	reBadPreset = phrase.RegexpMust(`\b` + badWords + `\b(?: \w+){0,3} ` + chWords + `\b|\b` + chWords + `\b(?: \w+){0,4} ` + badWords + `\b`)
	reSayFreq   = phrase.RegexpMust(`\b(?:say|save|safe|say again|what is|what s|whats|confirm|give me|request|need|which|what) (?:me )?(?:the |your |that |his |their )?(?:radio |preset )?(?:frequency|freq)\b|\b(?:donne\w*|quelle|confirme\w*|repete\w*|demande|besoin de)(?: moi)?(?: est)?(?: la| de la| votre| ta)? frequence\b`)
	reChannel   = phrase.RegexpMust(`\b(?:` + chWords + `|push|pushing|passe|je passe)$`)
)

// SaidChannel reads the channel number said by the pilot, 0 if there is none. The
// normalised text will not do: the callsign takes the neighbouring digits with it.
func SaidChannel(text string) int {
	w := strings.Fields(strings.NewReplacer(",", " , ", ".", " , ", "-", " ").Replace(strings.ToLower(text)))
	for i := 1; i < len(w); i++ {
		if !reChannel.MatchString(w[i-1]) {
			continue
		}
		s := ""
		for _, x := range w[i:] {
			if v, ok := nlu.NumWords[x]; ok {
				x = v
			}
			if _, err := strconv.Atoi(x); err != nil || len(s)+len(x) > 2 {
				break
			}
			s += x
		}
		if n, _ := strconv.Atoi(s); n > 0 {
			return n
		}
	}
	return 0
}

// PresetTalk handles replies to a channel change: readback, wrong channel, request
// for the frequency. True if the message ends there.
func (e *Engine) PresetTalk(p *Pilot, norm, text, raw string) bool {
	c := &e.Push
	if c.Name == "" || e.Now().Sub(c.At) > 3*time.Minute {
		return false
	}
	t := norm + " . " + strings.Join(strings.Fields(strings.NewReplacer("'", " ", "’", " ", "-", " ", ",", " ", ".", " ").Replace(strings.ToLower(phrase.NoAccents(raw)))), " ")
	if strings.Contains(t, "tacan") {
		return false
	}
	bad := c.Ch > 0 && (reBadPreset.MatchString(t) || norm == "negative")
	if bad || reSayFreq.MatchString(t) {
		f := c.freq
		if c.Ch > 0 {
			f = FreqWords(c.Mhz)
		}
		if bad {
			if e.BadCh == nil {
				e.BadCh = map[float64]bool{}
			}
			e.BadCh[c.Mhz] = true
			c.Ch, c.freq = 0, f
		}
		c.At = e.Now()
		e.say(p, "contact", "", "roger, contact %s on %s", c.Name, f)
		return true
	}
	if n := SaidChannel(text); n > 0 && c.Ch > 0 && e.Now().Sub(c.At) < time.Minute {
		if n != c.Ch {
			e.say(p, "contact", "", "negative, contact %s, push %s", c.Name, c.Channel())
		}
		return true
	}
	return false
}

// ChannelList shows in the window the channels where a station is listening.
func (e *Engine) ChannelList() []map[string]any {
	out, pre := []map[string]any{}, e.Channels()
	if pre == nil {
		return out
	}
	for r, l := range pre {
		for i, x := range l {
			if x <= 0 {
				continue
			}
			who := ""
			for _, h := range e.Listeners([]float64{x}) {
				if who != "" {
					who += ", "
				}
				who += e.HeardName(h)
			}
			out = append(out, map[string]any{"radio": r + 1, "ch": i + 1, "freq": fmt.Sprintf("%.3f", x), "heard": who, "bad": e.BadCh[x]})
		}
	}
	return out
}
