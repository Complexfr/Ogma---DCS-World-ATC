package voice

import (
	"math"
	"testing"
)

func TestTunePrepare(t *testing.T) {
	x := make([]float32, 16000)
	for i := range x {
		x[i] = float32(0.01 * math.Sin(float64(i)/8))
	}
	if y := (Tune{}).Prepare(x, 16000); &y[0] != &x[0] {
		t.Error("without tuning, the sound does not change")
	}
	y := Tune{Tempo: 0.9, Level: true}.Prepare(x, 16000)
	if r := float64(len(y)) / 16000; math.Abs(r-1/0.9) > 0.01 {
		t.Error("speed:", r)
	}
	if z, rate := Unwav(Wav(x, 16000)); rate != 16000 || len(z) != len(x) || math.Abs(float64(z[9]-x[9])) > 1e-3 {
		t.Error("read back:", rate, len(z))
	}
}
