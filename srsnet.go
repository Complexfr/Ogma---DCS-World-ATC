package main

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kazzmir/opus-go/opus"
)

// SRS client: Ogma connects to the server like a player, listens to the ATC
// frequencies and answers on them. The exchange format is the one the SRS server
// expects (TCP for state, UDP for Opus voice).

const (
	srsRate   = 16000
	srsFrame  = srsRate * 40 / 1000 // 40 ms
	srsRadios = 11                  // the first one is the intercom
	srsProto  = "2.1.0.0"           // announced version, minimum 1.9
	msgUpdate = 0
	msgSync   = 2
	msgRadio  = 3
	msgSet    = 4
	msgLeave  = 5
	msgBadVer = 6
	modOff    = 3
)

type srsRadio struct {
	Enc  bool    `json:"enc"`
	Key  int     `json:"encKey"`
	Freq float64 `json:"freq"` // Hz
	Mod  int     `json:"modulation"`
	Sec  float64 `json:"secFreq"`
	Rt   bool    `json:"retransmit"`
}

type srsIFF struct {
	Control int `json:"control"`
	Mode1   int `json:"mode1"`
	Mode3   int `json:"mode3"`
	Status  int `json:"status"`
}

type srsInfo struct {
	Radios []srsRadio     `json:"radios"`
	Unit   string         `json:"unit"`
	UnitID uint32         `json:"unitId"`
	IFF    *srsIFF        `json:"iff,omitempty"`
	Amb    map[string]any `json:"ambient,omitempty"`
}

type srsPeer struct {
	ClientGuid  string
	Name        string
	Coalition   int
	Seat        int
	AllowRecord bool
	RadioInfo   *srsInfo
	Pos         map[string]float64 `json:"LatLngPosition"`
}

type srsMsg struct {
	Client         *srsPeer   `json:",omitempty"`
	Clients        []*srsPeer `json:",omitempty"`
	MsgType        int
	ServerSettings map[string]string `json:",omitempty"`
	Version        string
}

// tuning is a frequency and its modulation (0: AM, 1: FM).
type tuning struct {
	Hz  float64
	Mod int
}

func (t tuning) MHz() float64 { return math.Round(t.Hz/1000) / 1000 }

// talk is a voice message received in full.
type talk struct {
	guid string
	pcm  []float32
	on   []tuning
	at   time.Time // first packet
}

type rxTalk struct {
	dec  *opus.Decoder
	pcm  []float32
	on   []tuning
	num  uint64
	at   time.Time
	last time.Time
}

// srsConn is a connection to the server, for one side and ten frequencies at most.
type srsConn struct {
	net    *srsNet
	guid   string
	name   string
	side   int
	unit   uint32 // aircraft, for tests only
	tuned  []tuning
	sent   []tuning
	tcp    net.Conn
	udp    *net.UDPConn
	out    chan []byte // messages for write to send
	num    uint64
	closed bool
	ready  bool
	text   string             // link between Ogmas: "unit" field
	pos    map[string]float64 // link: our aircraft
	beat   int
	beatAt time.Time
	busy   bool // transmitting: SRS does not separate two messages from the same client
}

type srsNet struct {
	mu    sync.Mutex
	addr  string
	conns []*srsConn // listening, and transmitting if they are free
	extra []*srsConn // transmitting only
	link  *srsConn   // link between Ogmas, no radio
	peers map[string]*srsPeer
	seen  map[string]time.Time
	rx    map[string]*rxTalk
	err   string
	stop  chan struct{}
	onMsg func(talk)
	all   bool // tests: also hear the voice of an Ogma
	queue map[float64]chan func()
	kick  chan struct{} // with friends mode: something new to read
}

func newGuid() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b) // 22 characters, like SRS
}

func newSRSNet(addr string, on func(talk)) *srsNet {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(strings.Trim(addr, "[]"), "5002")
	}
	n := &srsNet{addr: addr, peers: map[string]*srsPeer{}, seen: map[string]time.Time{}, rx: map[string]*rxTalk{}, stop: make(chan struct{}), onMsg: on, queue: map[float64]chan func(){}}
	n.mu.Lock() // the first connection is already running
	n.add(0)
	n.link = &srsConn{net: n, guid: newGuid(), name: "Ogma, liaison", text: linkText(version, roleBusy, "", "", "")}
	n.mu.Unlock()
	go n.link.run()
	go n.watch()
	return n
}

// newGroupNet only opens the link connection: no listening, no voice.
func newGroupNet(addr string) *srsNet {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(strings.Trim(addr, "[]"), "5002")
	}
	n := &srsNet{addr: addr, peers: map[string]*srsPeer{}, seen: map[string]time.Time{}, stop: make(chan struct{}), kick: make(chan struct{}, 1)}
	n.link = &srsConn{net: n, guid: newGuid(), name: groupName, text: groupTag + "|1|"}
	go n.link.run()
	return n
}

func (n *srsNet) Close() {
	n.mu.Lock()
	defer n.mu.Unlock()
	select {
	case <-n.stop:
		return
	default:
		close(n.stop)
	}
	for _, c := range slices.Concat(n.conns, n.extra) {
		c.shut()
	}
	if n.link != nil {
		n.link.shut()
	}
}

func (n *srsNet) stopped() bool {
	select {
	case <-n.stop:
		return true
	default:
		return false
	}
}

func (c *srsConn) shut() {
	c.closed = true
	if c.tcp != nil {
		c.tcp.Close()
	}
	if c.udp != nil {
		c.udp.Close()
	}
}

func (n *srsNet) add(side int) *srsConn {
	c := n.dial(side)
	n.conns = append(n.conns, c)
	return c
}

func (n *srsNet) dial(side int) *srsConn {
	name := "Ogma ATC"
	if k := len(n.conns) + len(n.extra); k > 0 {
		name = fmt.Sprintf("Ogma ATC %d", k+1)
	}
	c := &srsConn{net: n, guid: newGuid(), name: name, side: side}
	go c.run()
	return c
}

const maxExtra = 6

// sender reserves a free connection of the right side, or opens one (nil: wait).
func (n *srsNet) sender(side int) *srsConn {
	n.mu.Lock()
	defer n.mu.Unlock()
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
	if !coming && len(n.extra) < maxExtra {
		n.extra = append(n.extra, n.dial(side))
	}
	return nil
}

func (n *srsNet) mine(guid string) bool {
	is := func(c *srsConn) bool { return c.guid == guid }
	return n.link != nil && is(n.link) || slices.ContainsFunc(n.conns, is) || slices.ContainsFunc(n.extra, is)
}

// Peers copies the list of players connected to the SRS server.
func (n *srsNet) Peers() []srsPeer {
	n.mu.Lock()
	defer n.mu.Unlock()
	var l []srsPeer
	for g, p := range n.peers {
		if !n.mine(g) && !p.ogma() { // another Ogma is not a player
			l = append(l, *p)
		}
	}
	slices.SortFunc(l, func(a, b srsPeer) int { return strings.Compare(a.ClientGuid, b.ClientGuid) })
	return l
}

func (n *srsNet) State() (ok bool, err string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.kick != nil {
		return n.link.ready, n.err
	}
	return len(n.conns) > 0 && n.conns[0].ready, n.err
}

// Listen sets the frequencies listened to, per side.
func (n *srsNet) Listen(want map[int][]tuning) {
	n.mu.Lock()
	defer n.mu.Unlock()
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

// peer describes this connection to the server (lock held).
func (c *srsConn) peer() *srsPeer {
	r := make([]srsRadio, srsRadios)
	for i := range r {
		r[i] = srsRadio{Freq: 1, Sec: 1, Mod: modOff}
		if i > 0 && i <= len(c.tuned) {
			r[i].Freq, r[i].Mod = c.tuned[i-1].Hz, c.tuned[i-1].Mod
		}
	}
	unit, pos := atcTag, map[string]float64{"lat": 0, "lng": 0, "alt": 0}
	if c.unit > 0 {
		unit = "essai"
	}
	if c.text != "" {
		unit = c.text
	}
	if c.pos != nil {
		pos = c.pos
	}
	return &srsPeer{ClientGuid: c.guid, Name: c.name, Coalition: c.side, Seat: c.beat, Pos: pos,
		RadioInfo: &srsInfo{Radios: r, Unit: unit, UnitID: c.unit, IFF: &srsIFF{Control: 2, Mode1: -1, Mode3: -1}, Amb: map[string]any{"vol": 0, "abType": ""}}}
}

// send hands a message to write, without waiting: the lock is held, and a slow
// server would freeze all of Ogma (lock held).
func (c *srsConn) send(typ int) {
	b, _ := json.Marshal(srsMsg{Client: c.peer(), MsgType: typ, Version: srsProto})
	c.sent = slices.Clone(c.tuned)
	select {
	case c.out <- append(b, '\n'):
	default: // the server no longer reads anything: reconnect
		c.tcp.Close()
	}
}

// write sends the messages in order, until the connection ends.
func (c *srsConn) write(tcp net.Conn, out <-chan []byte, quit <-chan struct{}) {
	for {
		select {
		case <-quit:
			return
		case b := <-out:
			tcp.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if _, err := tcp.Write(b); err != nil {
				tcp.Close()
				return
			}
		}
	}
}

func (c *srsConn) run() {
	n := c.net
	for wait := time.Second; ; wait = min(wait*2, 20*time.Second) {
		start := time.Now()
		err := c.session()
		n.mu.Lock()
		c.ready = false
		done := c.closed || n.stopped()
		if err != nil && !done {
			n.err = err.Error()
		}
		n.mu.Unlock()
		if done {
			return
		}
		if time.Since(start) > time.Minute {
			wait = time.Second
		}
		select {
		case <-n.stop:
			return
		case <-time.After(wait):
		}
	}
}

func (c *srsConn) session() error {
	n := c.net
	tcp, err := net.DialTimeout("tcp", n.addr, 8*time.Second)
	if err != nil {
		return errors.New("serveur SRS injoignable à " + n.addr)
	}
	defer tcp.Close()
	ua, err := net.ResolveUDPAddr("udp", tcp.RemoteAddr().String())
	if err != nil {
		return err
	}
	udp, err := net.DialUDP("udp", nil, ua)
	if err != nil {
		return err
	}
	defer udp.Close()
	n.mu.Lock()
	if c.closed {
		n.mu.Unlock()
		return nil
	}
	out, quit := make(chan []byte, 64), make(chan struct{})
	defer close(quit)
	c.tcp, c.udp, c.out = tcp, udp, out
	c.send(msgSync)
	n.mu.Unlock()
	go c.write(tcp, out, quit)
	go c.voice(udp, quit)
	sc := bufio.NewScanner(tcp)
	sc.Buffer(make([]byte, 1<<16), 1<<24)
	for sc.Scan() {
		var m srsMsg
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		n.mu.Lock()
		switch m.MsgType {
		case msgSync:
			c.ready, n.err = true, ""
			if n.kick != nil || c == n.conns[0] {
				n.peers = map[string]*srsPeer{}
			}
			for _, p := range m.Clients {
				if p != nil {
					n.peers[p.ClientGuid], n.seen[p.ClientGuid] = p, time.Now()
				}
			}
			if !slices.Equal(c.tuned, c.sent) {
				c.send(msgRadio)
			}
		case msgRadio, msgUpdate:
			if m.Client == nil {
				break
			}
			if old := n.peers[m.Client.ClientGuid]; old != nil && m.Client.RadioInfo == nil {
				m.Client.RadioInfo = old.RadioInfo
			}
			n.peers[m.Client.ClientGuid], n.seen[m.Client.ClientGuid] = m.Client, time.Now()
		case msgLeave:
			if m.Client != nil {
				delete(n.peers, m.Client.ClientGuid)
				delete(n.seen, m.Client.ClientGuid)
			}
		case msgBadVer:
			n.err = "version du serveur SRS incompatible"
		}
		if n.kick != nil {
			select {
			case n.kick <- struct{}{}:
			default:
			}
		}
		n.mu.Unlock()
	}
	return errors.New("connexion au serveur SRS perdue")
}

// voice receives the voice and keeps the UDP link alive.
func (c *srsConn) voice(udp *net.UDPConn, quit chan struct{}) {
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			udp.Write([]byte(c.guid))
			select {
			case <-quit:
				return
			case <-t.C:
			}
		}
	}()
	go func() { // reports the radios regularly, even when nothing changed
		t := time.NewTicker(45 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-quit:
				return
			case <-t.C:
				c.net.mu.Lock()
				if c.ready && !c.closed {
					c.send(msgRadio)
				}
				c.net.mu.Unlock()
			}
		}
	}()
	b := make([]byte, 65536)
	for {
		k, err := udp.Read(b)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			select {
			case <-quit:
				return
			case <-time.After(200 * time.Millisecond):
			}
			continue
		}
		if k > 22 {
			c.net.voicePacket(b[:k])
		}
	}
}

type voicePacket struct {
	audio []byte
	on    []tuning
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
		v.on = append(v.on, tuning{math.Float64frombits(binary.LittleEndian.Uint64(b[i:])), int(b[i+8])})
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

func (n *srsNet) voicePacket(b []byte) {
	v, ok := decodeVoice(b)
	if !ok || v.enc { // encrypted: ATC does not have the key
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if p := n.peers[v.guid]; n.mine(v.guid) || p != nil && p.ogma() && !n.all {
		return
	}
	r := n.rx[v.guid]
	if r == nil {
		d, err := opus.NewDecoder(srsRate, 1)
		if err != nil {
			return
		}
		r = &rxTalk{dec: d, at: time.Now()}
		n.rx[v.guid] = r
	} else if v.num <= r.num && r.num-v.num < 500 {
		return // already received by another of our connections, or late
	}
	if len(r.pcm) > srsRate*40 {
		r.last = time.Now()
		return
	}
	for lost := v.num - r.num - 1; r.num > 0 && lost > 0 && lost < 6; lost-- {
		r.pcm = append(r.pcm, make([]float32, srsFrame)...)
	}
	pcm := make([]float32, srsRate*120/1000)
	if k, err := r.dec.DecodeF32(v.audio, pcm, len(pcm), false); err == nil {
		r.pcm = append(r.pcm, pcm[:k]...)
	}
	r.num, r.last = v.num, time.Now()
	for _, t := range v.on {
		if !slices.Contains(r.on, t) {
			r.on = append(r.on, t)
		}
	}
}

// watch returns each message once the key is released.
func (n *srsNet) watch() {
	t := time.NewTicker(40 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-n.stop:
			return
		case <-t.C:
		}
		var l []talk
		n.mu.Lock()
		for g, r := range n.rx {
			if time.Since(r.last) > 350*time.Millisecond {
				l = append(l, talk{g, r.pcm, r.on, r.at})
				r.dec.Close()
				delete(n.rx, g)
			}
		}
		n.mu.Unlock()
		for _, x := range l {
			n.onMsg(x)
		}
	}
}

func near1k(a, b float64) bool { return math.Abs(a-b) < 12000 }

// busy tells whether a player is talking on this frequency.
func (n *srsNet) busy(hz float64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, r := range n.rx {
		if slices.ContainsFunc(r.on, func(t tuning) bool { return near1k(t.Hz, hz) }) {
			return true
		}
	}
	return false
}

// Say transmits a message, after those already waiting on the same frequency. make
// builds the 16 kHz sound at the last moment; done is called at the end.
func (n *srsNet) Say(side int, on tuning, make16k func() []float32, done func()) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.stopped() {
		return
	}
	k := on.MHz()
	q := n.queue[k]
	if q == nil {
		q = make(chan func(), 12)
		n.queue[k] = q
		go func() {
			for {
				select {
				case <-n.stop:
					return
				case f := <-q:
					f()
				}
			}
		}()
	}
	select {
	case q <- func() { n.transmit(side, on, make16k()); done() }:
	default: // queue full: the message is no longer of interest
	}
}

func (n *srsNet) Queued(on tuning) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.queue[on.MHz()])
}

func (n *srsNet) transmit(side int, on tuning, pcm []float32) {
	if len(pcm) == 0 {
		return
	}
	for end := time.Now().Add(20 * time.Second); n.busy(on.Hz) && time.Now().Before(end); {
		time.Sleep(60 * time.Millisecond)
	}
	c := n.sender(side)
	for end := time.Now().Add(8 * time.Second); c == nil && time.Now().Before(end) && !n.stopped(); c = n.sender(side) {
		time.Sleep(100 * time.Millisecond)
	}
	if c == nil {
		return
	}
	defer func() {
		n.mu.Lock()
		c.busy = false
		n.mu.Unlock()
	}()
	enc, err := opus.NewEncoder(srsRate, 1, opus.ApplicationVoIP)
	if err != nil {
		return
	}
	defer enc.Close()
	enc.SetBitrate(24000)
	pcm = append(pcm, make([]float32, srsFrame*2)...)
	frame, out := make([]int16, srsFrame), make([]byte, 1500)
	next := time.Now()
	for len(pcm) > 0 && !n.stopped() {
		clear(frame)
		for i := range min(srsFrame, len(pcm)) {
			frame[i] = int16(clamp(float64(pcm[i]), -1, 1) * 32000)
		}
		pcm = pcm[min(srsFrame, len(pcm)):]
		k, err := enc.Encode(frame, srsFrame, out)
		if err != nil {
			return
		}
		n.mu.Lock()
		c.num++
		b := encodeVoice(voicePacket{audio: out[:k], on: []tuning{on}, num: c.num, guid: c.guid})
		udp := c.udp
		n.mu.Unlock()
		udp.Write(b)
		next = next.Add(40 * time.Millisecond)
		if d := time.Until(next) - 60*time.Millisecond; d > 0 { // slightly ahead
			time.Sleep(d)
		}
	}
}

// resample changes the sample rate of a sound, with a low-pass filter.
func resample(x []float32, from, to int) []float32 {
	if from == to || len(x) == 0 {
		return x
	}
	step := float64(from) / float64(to)
	cut := min(1, 1/step) * 0.95
	const half = 16
	w := float64(half) / cut
	y := make([]float32, int(float64(len(x))/step))
	for i := range y {
		c := float64(i) * step
		s := 0.0
		for j := max(0, int(math.Ceil(c-w))); j <= min(len(x)-1, int(c+w)); j++ {
			d := float64(j) - c
			v := cut
			if d != 0 {
				v = math.Sin(math.Pi*d*cut) / (math.Pi * d)
			}
			s += float64(x[j]) * v * (0.5 + 0.5*math.Cos(math.Pi*d/w))
		}
		y[i] = float32(s)
	}
	return y
}
