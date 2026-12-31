package srs

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"math"
	"strings"
	"time"

	"ogma/internal/domain/atc/model"
)

// "Friends only" mode: shared control for those who have Ogma and the same code,
// on someone else's server. No voice goes through SRS: each Ogma understands and
// speaks on its own PC, and only exchanges text. The SRS server is only a relay;
// it sees one connection without a radio per Ogma, and data encrypted with the
// code.

const (
	GroupTag  = "Ogma-groupe"
	GroupName = "Ogma, sans voix"
	GroupKeep = 9 * time.Second // a message is repeated for this long
	GroupBeat = 2 * time.Second // position in flight
	groupMin  = 8               // code length
)

// Kinds of messages.
const (
	SaidPilot = "p" // a pilot talks to ATC
	SaidATC   = "a" // ATC talks
	SaidNote  = "n" // ATC did not receive, and why
)

type GroupMsg struct {
	N     int64     `json:"n"`
	T     string    `json:"t"`
	To    string    `json:"to,omitempty"` // target connection
	Crew  []string  `json:"cr,omitempty"` // other members of the same crew
	Name  string    `json:"nm,omitempty"` // target pilot, for display
	F     []float64 `json:"f,omitempty"`  // frequencies; empty: all
	On    bool      `json:"on,omitempty"` // frequencies matter
	Text  string    `json:"x"`
	Who   string    `json:"w,omitempty"`
	Svc   string    `json:"s,omitempty"`
	Voice int       `json:"v,omitempty"`
	Mood  float32   `json:"m,omitempty"`
	Ref   int       `json:"r,omitempty"` // line in the sender's log

	At time.Time `json:"-"`
}

type GroupWind struct {
	Dir, Kt, QNH float64
	Wx           model.Weather
}

type GroupState struct {
	Ver   string      `json:"v,omitempty"`
	Role  string      `json:"role"`
	Type  string      `json:"type,omitempty"`
	Pilot string      `json:"pilot,omitempty"`
	ID    string      `json:"id,omitempty"`
	Side  string      `json:"side,omitempty"`
	Call  string      `json:"call,omitempty"`
	Pos   *[4]float64 `json:"pos,omitempty"` // latitude, longitude, altitude, height
	F     []float64   `json:"f,omitempty"`   // tuned frequencies
	XP    *[2]int     `json:"xp,omitempty"`  // transponder code, ident
	Ask   []string    `json:"ask,omitempty"` // ATC wants to read these transponders
	Wind  *GroupWind  `json:"wind,omitempty"`
	Plans string      `json:"plans,omitempty"`
	Card  string      `json:"card,omitempty"` // squadron record, if shared
	Out   []GroupMsg  `json:"out,omitempty"`
}

type GroupPeer struct {
	Unit string
	St   GroupState
	At   time.Time
	Last int64 // last message handled
}

// GroupCode formats a code: letters and digits, split in two.
func GroupCode(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToUpper(s))
	if s = s[:min(len(s), 40)]; len(s) == 10 {
		return s[:5] + "-" + s[5:]
	}
	return s
}

func GroupReady(code string) bool { return len(strings.ReplaceAll(code, "-", "")) >= groupMin }

func NewGroup(code string) (*Friends, error) {
	key, err := pbkdf2.Key(sha256.New, GroupCode(code), []byte("Ogma, groupe d'amis"), 200000, 32)
	if err != nil {
		return nil, err
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	s, err := cipher.NewGCM(b)
	return &Friends{seal: s, N: time.Now().UnixMilli(), Got: map[string]*GroupPeer{}}, err
}

func (p *GroupPeer) Name() string {
	if p.St.Pilot != "" {
		return p.St.Pilot
	}
	return p.St.Call
}

// Peer presents a friend as a Shared mode player.
func (p *GroupPeer) Peer(guid string) Peer {
	i := &Info{Unit: p.St.Type}
	for _, c := range p.St.ID {
		if c < '0' || c > '9' {
			i.UnitID = 0
			break
		}
		i.UnitID = i.UnitID*10 + uint32(c-'0')
	}
	for _, f := range p.St.F {
		i.Radios = append(i.Radios, Radio{Freq: math.Round(f * 1e6)})
	}
	if x := p.St.XP; x != nil {
		i.IFF = &SrsIFF{Mode3: x[0], Status: 1 + x[1]}
		if x[0] < 0 {
			i.IFF.Status = 0
		}
	}
	return Peer{ClientGuid: guid, Name: p.Name(), RadioInfo: i}
}

const HostKey = "\x00ici"
