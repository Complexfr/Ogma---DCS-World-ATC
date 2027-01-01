package srs

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"time"

	"ogma/internal/config"
)

// srsConn is a connection to the server, for one side and ten frequencies at most.
type srsConn struct {
	net    *Net
	guid   string
	name   string
	side   int
	unit   uint32 // aircraft, for tests only
	tuned  []Tuning
	sent   []Tuning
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

func (c *srsConn) shut() {
	c.closed = true
	if c.tcp != nil {
		c.tcp.Close()
	}
	if c.udp != nil {
		c.udp.Close()
	}
}

// peer describes this connection to the server (lock held).
func (c *srsConn) peer() *Peer {
	r := make([]Radio, srsRadios)
	for i := range r {
		r[i] = Radio{Freq: 1, Sec: 1, Mod: ModOff}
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
	return &Peer{ClientGuid: c.guid, Name: c.name, Coalition: c.side, Seat: c.beat, Pos: pos,
		RadioInfo: &Info{Radios: r, Unit: unit, UnitID: c.unit, IFF: &SrsIFF{Control: 2, Mode1: -1, Mode3: -1}, Amb: map[string]any{"vol": 0, "abType": ""}}}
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
			tcp.SetWriteDeadline(time.Now().Add(config.Srs.Write))
			if _, err := tcp.Write(b); err != nil {
				tcp.Close()
				return
			}
		}
	}
}

func (c *srsConn) run() {
	n := c.net
	for wait := config.Srs.Retry; ; wait = min(wait*2, config.Srs.RetryMax) {
		start := time.Now()
		err := c.session()
		n.Mu.Lock()
		c.ready = false
		done := c.closed || n.stopped()
		if err != nil && !done {
			n.err = err.Error()
		}
		n.Mu.Unlock()
		if done {
			return
		}
		if time.Since(start) > config.Srs.Stable {
			wait = config.Srs.Retry
		}
		select {
		case <-n.Stop:
			return
		case <-time.After(wait):
		}
	}
}

func (c *srsConn) session() error {
	n := c.net
	if n.stopped() {
		return nil
	}
	tcp, err := net.DialTimeout("tcp", n.addr, config.Srs.Connect)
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
	n.Mu.Lock()
	if c.closed || n.stopped() {
		n.Mu.Unlock()
		return nil
	}
	out, quit := make(chan []byte, 64), make(chan struct{})
	defer close(quit)
	c.tcp, c.udp, c.out = tcp, udp, out
	c.send(msgSync)
	n.Mu.Unlock()
	go c.write(tcp, out, quit)
	go c.voice(udp, quit)
	sc := bufio.NewScanner(tcp)
	sc.Buffer(make([]byte, 1<<16), 1<<24)
	for sc.Scan() {
		c.receive(sc.Bytes())
	}
	return errors.New("connexion au serveur SRS perdue")
}

// receive handles a message from the server. Anything may come: the server and the
// other players are not known.
func (c *srsConn) receive(b []byte) {
	var m srsMsg
	if json.Unmarshal(b, &m) != nil {
		return
	}
	n := c.net
	n.Mu.Lock()
	defer n.Mu.Unlock()
	switch m.MsgType {
	case msgSync:
		c.welcome(m.Clients)
	case msgRadio, msgUpdate:
		if m.Client == nil {
			break
		}
		if old := n.Clients[m.Client.ClientGuid]; old != nil && m.Client.RadioInfo == nil {
			m.Client.RadioInfo = old.RadioInfo
		}
		n.Clients[m.Client.ClientGuid], n.seen[m.Client.ClientGuid] = m.Client, time.Now()
	case msgLeave:
		if m.Client != nil {
			delete(n.Clients, m.Client.ClientGuid)
			delete(n.seen, m.Client.ClientGuid)
		}
	case msgBadVer:
		n.err = "version du serveur SRS incompatible"
	}
	if n.Kick != nil {
		select {
		case n.Kick <- struct{}{}:
		default:
		}
	}
}

// welcome handles the list of the players, sent on connection (lock held).
func (c *srsConn) welcome(l []*Peer) {
	n := c.net
	c.ready, n.err = true, ""
	if n.Kick != nil || c == n.conns[0] {
		n.Clients = map[string]*Peer{}
	}
	for _, p := range l {
		if p != nil {
			n.Clients[p.ClientGuid], n.seen[p.ClientGuid] = p, time.Now()
		}
	}
	if !slices.Equal(c.tuned, c.sent) {
		c.send(msgRadio)
	}
}

// voice receives the voice and keeps the UDP link alive.
func (c *srsConn) voice(udp *net.UDPConn, quit chan struct{}) {
	go func() {
		t := time.NewTicker(config.Srs.VoicePing)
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
		t := time.NewTicker(config.Srs.Resend)
		defer t.Stop()
		for {
			select {
			case <-quit:
				return
			case <-t.C:
				c.net.Mu.Lock()
				if c.ready && !c.closed {
					c.send(msgRadio)
				}
				c.net.Mu.Unlock()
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
			case <-time.After(config.Srs.ReadAgain):
			}
			continue
		}
		if k > 22 {
			c.net.voicePacket(b[:k])
		}
	}
}
