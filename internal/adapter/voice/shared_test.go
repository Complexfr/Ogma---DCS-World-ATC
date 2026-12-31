package voice

import (
	"math"
	"testing"
)

func TestResample(t *testing.T) {
	x := make([]float32, 22050)
	for i := range x {
		x[i] = float32(math.Sin(2 * math.Pi * 1000 * float64(i) / 22050))
	}
	y := Resample(x, 22050, 16000)
	e := 0.0
	for i := 200; i < len(y)-200; i++ {
		e = math.Max(e, math.Abs(float64(y[i])-math.Sin(2*math.Pi*1000*float64(i)/16000)))
	}
	if len(y) != 16000 || e > 0.02 {
		t.Fatal(len(y), e)
	}
}
