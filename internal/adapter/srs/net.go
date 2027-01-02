// Package srs talks to SimpleRadio Standalone.
package srs

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kazzmir/opus-go/opus"

	"ogma/internal/adapter/online"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
)

// SRS client: Ogma connects to the server like a player, listens to the ATC
// frequencies and answers on them. The exchange format is the one the SRS server
// expects (TCP for state, UDP for Opus voice).

const (
	Rate      = 16000
	srsFrame  = Rate * 40 / 1000 // 40 ms
	srsRadios = 11               // the first one is the intercom
	srsProto  = "2.1.0.0"        // announced version, minimum 1.9
	msgUpdate = 0
	msgSync   = 2
	msgRadio  = 3
	msgSet    = 4
	msgLeave  = 5
	msgBadVer = 6
	ModOff    = 3
)

type Radio struct {
	Enc  bool    `json:"enc"`
	Key  int     `json:"encKey"`
	Freq float64 `json:"freq"` // Hz
	Mod  int     `json:"modulation"`
	Sec  float64 `json:"secFreq"`
	Rt   bool    `json:"retransmit"`
}

type SrsIFF struct {
	Control int `json:"control"`
	Mode1   int `json:"mode1"`
	Mode3   int `json:"mode3"`
	Status  int `json:"status"`
}

type Info struct {
	Radios []Radio        `json:"radios"`
	Unit   string         `json:"unit"`
	UnitID uint32         `json:"unitId"`
	IFF    *SrsIFF        `json:"iff,omitempty"`
	Amb    map[string]any `json:"ambient,omitempty"`
}

type srsMsg struct {
	Client         *Peer   `json:",omitempty"`
	Clients        []*Peer `json:",omitempty"`
	MsgType        int
	ServerSettings map[string]string `json:",omitempty"`
	Version        string
}

// Talk is a voice message received in full.
type Talk struct {
	Guid string
	Pcm  []float32
	On   []Tuning
	At   time.Time // first packet
}

type Net struct {
	Mu      sync.Mutex
	addr    string
	conns   []*srsConn // listening, and transmitting if they are free
	extra   []*srsConn // transmitting only
	link    *srsConn   // link between Ogmas, no radio
	Clients map[string]*Peer
	seen    map[string]time.Time
	rx      map[string]*rxTalk
	past    map[string][]Spoken // the last messages of each player that are over
	err     string
	Stop    chan struct{}
	onMsg   func(Talk)
	All     bool // tests: also hear the voice of an Ogma
	Queue   map[float64]chan func()
	Kick    chan struct{} // with friends mode: something new to read
}

func newGuid() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b) // 22 characters, like SRS
}

// withPort adds the usual port of SRS to an address without one.
func withPort(addr string) string {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return net.JoinHostPort(strings.Trim(addr, "[]"), strconv.Itoa(config.Ports.Srs))
	}
	return addr
}

func NewNet(addr string, on func(Talk)) *Net {
	addr = withPort(addr)
	n := &Net{addr: addr, Clients: map[string]*Peer{}, seen: map[string]time.Time{}, rx: map[string]*rxTalk{}, past: map[string][]Spoken{}, Stop: make(chan struct{}), onMsg: on, Queue: map[float64]chan func(){}}
	n.Mu.Lock() // the first connection is already running
	n.add(0)
	n.link = &srsConn{net: n, guid: newGuid(), name: "Ogma, liaison", text: LinkText(online.Version, RoleBusy, "", "", "")}
	n.Mu.Unlock()
	go n.link.run()
	go n.watch()
	return n
}

// NewGroupNet only opens the link connection: no listening, no voice.
func NewGroupNet(addr string) *Net {
	addr = withPort(addr)
	n := &Net{addr: addr, Clients: map[string]*Peer{}, seen: map[string]time.Time{}, Stop: make(chan struct{}), Kick: make(chan struct{}, 1)}
	n.link = &srsConn{net: n, guid: newGuid(), name: GroupName, text: GroupTag + "|1|"}
	go n.link.run()
	return n
}

func (n *Net) Close() {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	select {
	case <-n.Stop:
		return
	default:
		close(n.Stop)
	}
	for _, c := range slices.Concat(n.conns, n.extra) {
		c.shut()
	}
	if n.link != nil {
		n.link.shut()
	}
}

func (n *Net) stopped() bool {
	select {
	case <-n.Stop:
		return true
	default:
		return false
	}
}

func (n *Net) add(side int) *srsConn {
	c := n.dial(side)
	n.conns = append(n.conns, c)
	return c
}

func (n *Net) dial(side int) *srsConn {
	name := "Ogma ATC"
	if k := len(n.conns) + len(n.extra); k > 0 {
		name = fmt.Sprintf("Ogma ATC %d", k+1)
	}
	c := &srsConn{net: n, guid: newGuid(), name: name, side: side}
	go c.run()
	return c
}

// sender reserves a free connection of the right side, or opens one (nil: wait).
func (n *Net) sender(side int) *srsConn {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	if n.stopped() { // nobody would close a new connection
		return nil
	}
	coming := false
	for _, c := range slices.Concat(n.conns, n.extra) {
		if c.side != side || c.closed {
			continue
		}
		if c.ready && !c.busy {
			c.busy = true
			return c
		}
		coming = coming || !c.ready
	}
	if !coming && len(n.extra) < config.Srs.Voices {
		n.extra = append(n.extra, n.dial(side))
	}
	return nil
}

// Pose presents this client as a player that hears everything (tests on a real server).
func (n *Net) Pose(name string, side int, unit uint32) {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	c := n.conns[0]
	c.name, c.side, c.unit, n.All = name, side, unit, true
}

func (n *Net) mine(guid string) bool {
	is := func(c *srsConn) bool { return c.guid == guid }
	return n.link != nil && is(n.link) || slices.ContainsFunc(n.conns, is) || slices.ContainsFunc(n.extra, is)
}

// Peers copies the list of players connected to the SRS server.
func (n *Net) Peers() []Peer {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	var l []Peer
	for g, p := range n.Clients {
		if !n.mine(g) && !p.ogma() { // another Ogma is not a player
			l = append(l, *p)
		}
	}
	slices.SortFunc(l, func(a, b Peer) int { return strings.Compare(a.ClientGuid, b.ClientGuid) })
	return l
}

func (n *Net) State() (ok bool, err string) {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	if n.Kick != nil {
		return n.link.ready, n.err
	}
	return len(n.conns) > 0 && n.conns[0].ready, n.err
}

// Listen sets the frequencies listened to, per side.
func (n *Net) Listen(want map[int][]Tuning) {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	if n.stopped() {
		return
	}
	i := 0
	for _, side := range []int{2, 1, 0} {
		l := want[side]
		for len(l) > 0 {
			k := min(len(l), srsRadios-1)
			if i == len(n.conns) {
				n.add(side)
			}
			c := n.conns[i]
			c.side, c.tuned = side, slices.Clone(l[:k])
			l = l[k:]
			i++
		}
	}
	for j := max(i, 1); j < len(n.conns); j++ {
		n.conns[j].shut()
	}
	n.conns = n.conns[:max(i, 1)]
	if i == 0 {
		n.conns[0].tuned = nil
	}
	for _, c := range n.conns {
		if c.ready && !slices.Equal(c.tuned, c.sent) {
			c.send(msgRadio)
		}
	}
}

type voicePacket struct {
	audio []byte
	on    []Tuning
	enc   bool
	unit  uint32
	num   uint64
	guid  string
}

func decodeVoice(b []byte) (v voicePacket, ok bool) {
	if len(b) < 6+13+44 || int(binary.LittleEndian.Uint16(b)) != len(b) {
		return v, false
	}
	a, f := int(binary.LittleEndian.Uint16(b[2:])), int(binary.LittleEndian.Uint16(b[4:]))
	if 6+a+f+13+44 != len(b) || f%10 != 0 {
		return v, false
	}
	v.audio = b[6 : 6+a]
	for i := 6 + a; i < 6+a+f; i += 10 {
		v.on = append(v.on, Tuning{math.Float64frombits(binary.LittleEndian.Uint64(b[i:])), int(b[i+8])})
		v.enc = v.enc || b[i+9] != 0
	}
	x := b[6+a+f:]
	v.unit, v.num = binary.LittleEndian.Uint32(x), binary.LittleEndian.Uint64(x[4:])
	v.guid = string(b[len(b)-22:])
	return v, true
}

func encodeVoice(v voicePacket) []byte {
	f := len(v.on) * 10
	b := make([]byte, 0, 6+len(v.audio)+f+13+44)
	b = binary.LittleEndian.AppendUint16(b, uint16(cap(b)))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(v.audio)))
	b = binary.LittleEndian.AppendUint16(b, uint16(f))
	b = append(b, v.audio...)
	for _, t := range v.on {
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(t.Hz))
		b = append(b, byte(t.Mod), 0)
	}
	b = binary.LittleEndian.AppendUint32(b, v.unit)
	b = binary.LittleEndian.AppendUint64(b, v.num)
	b = append(b, 0)
	return append(append(b, v.guid...), v.guid...)
}

func (n *Net) voicePacket(b []byte) {
	v, ok := decodeVoice(b)
	if !ok || v.enc { // encrypted: ATC does not have the key
		return
	}
	n.Mu.Lock()
	defer n.Mu.Unlock()
	if n.rx == nil { // link between friends: no voice is expected, but one may come
		return
	}
	if p := n.Clients[v.guid]; n.mine(v.guid) || p != nil && p.ogma() && !n.All {
		return
	}
	r := n.rx[v.guid]
	if r == nil {
		d, err := opus.NewDecoder(Rate, 1)
		if err != nil {
			return
		}
		r = &rxTalk{dec: d, at: time.Now()}
		n.rx[v.guid] = r
	} else if v.num <= r.num && r.num-v.num < 500 {
		return // already received by another of our connections, or late
	}
	r.add(v)
}

// watch returns each message once the key is released.
func (n *Net) watch() {
	t := time.NewTicker(config.Srs.Frame)
	defer t.Stop()
	for {
		select {
		case <-n.Stop:
			return
		case <-t.C:
		}
		var l []Talk
		n.Mu.Lock()
		for g, r := range n.rx {
			if time.Since(r.last) > config.Srs.VoiceEnd {
				l = append(l, Talk{g, r.pcm, r.on, r.at})
				n.past[g] = append(n.past[g], r.spoken(true))
				r.dec.Close()
				delete(n.rx, g)
			}
		}
		n.forget(time.Now().Add(-config.Bridge.Slow))
		n.Mu.Unlock()
		for _, x := range l {
			n.onMsg(x)
		}
	}
}

// Spoken is a voice message of a player.
type Spoken struct {
	On       []Tuning
	From, To time.Time // first and last packet
	Over     bool
}

// forget drops the messages that ended before then: no transcription of them will come (lock held).
func (n *Net) forget(then time.Time) {
	for g, l := range n.past {
		if l = slices.DeleteFunc(l, func(x Spoken) bool { return x.To.Before(then) }); len(l) == 0 {
			delete(n.past, g)
		} else {
			n.past[g] = l
		}
	}
}

// Spoke lists the last messages of a player, the oldest first. The one being said is the last.
func (n *Net) Spoke(guid string) []Spoken {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	l := slices.Clone(n.past[guid])
	if r := n.rx[guid]; r != nil {
		l = append(l, r.spoken(false))
	}
	return l
}

func near1k(a, b float64) bool { return math.Abs(a-b) < 12000 }

// Busy tells whether a player is talking on this frequency.
func (n *Net) Busy(hz float64) bool {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	for _, r := range n.rx {
		if slices.ContainsFunc(r.on, func(t Tuning) bool { return near1k(t.Hz, hz) }) {
			return true
		}
	}
	return false
}

// Say transmits a message, after those already waiting on the same frequency. make
// builds the 16 kHz sound at the last moment; begin is called when the first of it leaves, not at all if
// nothing does; done is called at the end in any case.
func (n *Net) Say(side int, on Tuning, make16k func() []float32, begin, done func()) {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	if n.stopped() {
		return
	}
	k := on.MHz()
	q := n.Queue[k]
	if q == nil {
		q = make(chan func(), 12)
		n.Queue[k] = q
		go func() {
			for {
				select {
				case <-n.Stop:
					return
				case f := <-q:
					f()
				}
			}
		}()
	}
	select {
	case q <- func() { n.transmit(side, on, make16k(), begin); done() }:
	default: // queue full: the message is no longer of interest
	}
}

func (n *Net) Queued(on Tuning) int {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	return len(n.Queue[on.MHz()])
}

// freeSender waits for the frequency to be quiet, then for a connection of this side; nil if none comes.
func (n *Net) freeSender(side int, on Tuning) *srsConn {
	for end := time.Now().Add(config.Srs.BusyMax); n.Busy(on.Hz) && time.Now().Before(end) && !n.stopped(); {
		time.Sleep(config.Srs.BusyPoll)
	}
	c := n.sender(side)
	for end := time.Now().Add(config.Srs.SenderWait); c == nil && time.Now().Before(end) && !n.stopped(); c = n.sender(side) {
		time.Sleep(config.Srs.SenderPoll)
	}
	return c
}

func (n *Net) transmit(side int, on Tuning, pcm []float32, begin func()) {
	if len(pcm) == 0 {
		return
	}
	c := n.freeSender(side, on)
	if c == nil {
		return
	}
	defer func() {
		n.Mu.Lock()
		c.busy = false
		n.Mu.Unlock()
	}()
	enc, err := opus.NewEncoder(Rate, 1, opus.ApplicationVoIP)
	if err != nil {
		return
	}
	defer enc.Close()
	enc.SetBitrate(24000)
	pcm = append(pcm, make([]float32, srsFrame*2)...)
	frame, out := make([]int16, srsFrame), make([]byte, 1500)
	if n.stopped() {
		return
	}
	begin()
	next := time.Now()
	for len(pcm) > 0 && !n.stopped() {
		clear(frame)
		for i := range min(srsFrame, len(pcm)) {
			frame[i] = int16(geo.Clamp(float64(pcm[i]), -1, 1) * 32000)
		}
		pcm = pcm[min(srsFrame, len(pcm)):]
		k, err := enc.Encode(frame, srsFrame, out)
		if err != nil {
			return
		}
		n.Mu.Lock()
		c.num++
		b := encodeVoice(voicePacket{audio: out[:k], on: []Tuning{on}, num: c.num, guid: c.guid})
		udp := c.udp
		n.Mu.Unlock()
		udp.Write(b)
		next = next.Add(config.Srs.Frame)
		if d := time.Until(next) - config.Srs.Ahead; d > 0 { // slightly ahead
			time.Sleep(d)
		}
	}
}
