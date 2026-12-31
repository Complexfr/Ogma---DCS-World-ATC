// Package desktop talks to Windows: sound, keys, joysticks, windows, tray.
package desktop

import (
	"math"
	"math/rand"
	"sync"

	"ogma/internal/domain/geo"
)

const MicRate = 16000

// Mic keeps 0.4 s of lead-in so the first word is not cut.
type Mic struct {
	mu    sync.Mutex
	ring  []float32
	rec   []float32
	on    bool
	level float64
	sys   any
	quit  chan struct{}
	done  chan struct{}
}

func (m *Mic) push(b []int16) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := 0.0
	for _, v := range b {
		f := float32(v) / 32768
		s += float64(f * f)
		if m.on {
			if len(m.rec) < 30*MicRate {
				m.rec = append(m.rec, f)
			}
		} else {
			m.ring = append(m.ring, f)
		}
	}
	if n := len(m.ring) - MicRate*4/10; n > 0 {
		m.ring = append(m.ring[:0], m.ring[n:]...)
	}
	if len(b) > 0 {
		m.level = math.Sqrt(s / float64(len(b)))
	}
}

func (m *Mic) Start() {
	m.mu.Lock()
	m.on, m.rec = true, append([]float32(nil), m.ring...)
	m.mu.Unlock()
}

func (m *Mic) Stop() []float32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rec
	m.on, m.rec, m.ring = false, nil, nil
	// Normalised level: headset microphones are often weak.
	pk := float32(0)
	for _, v := range r {
		pk = max(pk, v, -v)
	}
	if pk > 0.005 && pk < 0.5 {
		for i := range r {
			r[i] *= 0.5 / pk
		}
	}
	return r
}

func (m *Mic) Level() float64 { m.mu.Lock(); defer m.mu.Unlock(); return m.level }

// Radio gives the sound a VHF colour: narrow band, slight saturation, hiss.
func Radio(x []float32, rate int, vol float64, fx bool) []float32 {
	if !fx {
		o := make([]float32, len(x))
		for i, v := range x {
			o[i] = float32(geo.Clamp(float64(v)*vol, -1, 1))
		}
		return o
	}
	pad := rate * 12 / 100
	in := make([]float64, len(x)+2*pad)
	for i, v := range x {
		in[pad+i] = float64(v)
	}
	bq := func(kind int, f float64) {
		w := 2 * math.Pi * f / float64(rate)
		c, al := math.Cos(w), math.Sin(w)/(2*0.707)
		b0, b1 := (1-c)/2, 1-c
		if kind == 1 {
			b0, b1 = (1+c)/2, -(1 + c)
		}
		a0, a1, a2, b2 := 1+al, -2*c, 1-al, b0
		var x1, x2, y1, y2 float64
		for i, v := range in {
			y := (b0*v + b1*x1 + b2*x2 - a1*y1 - a2*y2) / a0
			x2, x1, y2, y1 = x1, v, y1, y
			in[i] = y
		}
	}
	for i := range in {
		in[i] = math.Tanh(in[i]*3) / 2
	}
	bq(1, 350)
	bq(1, 350)
	bq(0, 3000)
	bq(0, 3000)
	o := make([]float32, len(in))
	for i, v := range in {
		n := (rand.Float64()*2 - 1) * 0.012
		if i > len(in)-pad/2 { // squelch closing
			n *= 4
		}
		o[i] = float32(geo.Clamp((v*1.3+n)*vol, -1, 1))
	}
	return o
}

// PTT describes the transmit key or button.
type PTT struct {
	Key int `json:"key"` // Windows key code
	Joy int `json:"joy"` // controller number + 1
	Btn int `json:"btn"`
	// HID controller (all buttons); Joy is only a fallback.
	Dev  string `json:"dev,omitempty"`
	Name string `json:"name,omitempty"`
}
