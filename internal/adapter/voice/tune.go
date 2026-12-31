package voice

import (
	"encoding/binary"
	"math"

	"ogma/internal/domain/geo"
)

// Tune is what recognition adapts to a voice.
type Tune struct {
	Model string  `json:"model"` // model it applies to
	Blank float64 `json:"blank"` // silence penalty: higher, fewer swallowed words
	Tempo float64 `json:"tempo"` // listening speed, below 1: slowed-down voice
	Level bool    `json:"level"` // volume brought to the same level
}

var PlainTune = Tune{Blank: 1, Tempo: 1}

// Prepare applies the speed and the level to a recording.
func (t Tune) Prepare(pcm []float32, rate int) []float32 {
	if t.Level {
		s := 0.0
		for _, x := range pcm {
			s += float64(x) * float64(x)
		}
		if r := math.Sqrt(s / float64(max(len(pcm), 1))); r > 0.001 {
			g := float32(geo.Clamp(0.08/r, 0.3, 8))
			o := make([]float32, len(pcm))
			for i, x := range pcm {
				o[i] = max(-1, min(1, x*g))
			}
			pcm = o
		}
	}
	if t.Tempo > 0.5 && t.Tempo < 2 && math.Abs(t.Tempo-1) > 0.01 {
		pcm = Resample(pcm, int(float64(rate)*t.Tempo), rate)
	}
	return pcm
}

// Unwav reads back a recording made by wav.
func Unwav(b []byte) ([]float32, int) {
	if len(b) < 46 || string(b[:4]) != "RIFF" || string(b[36:40]) != "data" {
		return nil, 0
	}
	rate := int(binary.LittleEndian.Uint32(b[24:]))
	b = b[44:]
	o := make([]float32, len(b)/2)
	for i := range o {
		o[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32767
	}
	return o, rate
}

// Resample changes the sample rate of a sound, with a low-pass filter.
func Resample(x []float32, from, to int) []float32 {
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
