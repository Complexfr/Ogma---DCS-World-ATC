package desktop

import (
	"math"
	"testing"
	"time"

	"ogma/internal/domain/analysis"
)

func TestMeasureVoice(t *testing.T) {
	press := time.Now()
	var pcm []float32
	add := func(sec float64, amp float64) {
		for i := range int(sec * MicRate) {
			pcm = append(pcm, float32(amp*math.Sin(float64(i)*0.2)+0.001*math.Sin(float64(i)*0.9)))
		}
	}
	add(0.5, 0)
	add(1, 0.2)
	add(0.1, 0) // articulation: not a pause
	add(0.9, 0.2)
	add(1, 0)
	add(1, 0.2)
	add(0.4, 0)
	m := analysis.MeasureVoice(pcm, MicRate, press)
	if d := m.At.Sub(press).Seconds(); math.Abs(d-0.5) > 0.05 {
		t.Errorf("start at %.2f s", d)
	}
	if math.Abs(m.Dur-4) > 0.08 || math.Abs(m.Gap-0.25) > 0.03 {
		t.Errorf("duration %.2f, pauses %.2f", m.Dur, m.Gap)
	}
	for _, x := range [][]float32{nil, make([]float32, 100), make([]float32, 16000)} {
		if m := analysis.MeasureVoice(x, MicRate, press); m.Dur != 0 || math.IsNaN(m.Gap) {
			t.Errorf("silence: %+v", m)
		}
	}
}
