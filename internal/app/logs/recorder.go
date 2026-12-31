package logs

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"time"

	"ogma/internal/domain/geo"
)

type recorder struct {
	t0    time.Time
	pre   []RecEvent // the last seconds before the first message
	buf   bytes.Buffer
	Out   []byte // compressed, not yet on the disk
	env   string
	size  int
	flush time.Time
	far   map[string]time.Time
	Id    string // flight being written
}

func (r *recorder) at(now time.Time) float64 {
	return math.Round(now.Sub(r.t0).Seconds()*10) / 10
}

func (r *recorder) Put(x RecEvent) {
	b, err := json.Marshal(x)
	if err != nil {
		return
	}
	r.size += len(b) + 1
	r.buf.Write(append(b, '\n'))
}

// Send writes the compressed blocks. If only a part could be written, the next call
// continues from there: an interruption only loses the last block.
func (r *recorder) Send(w io.Writer) {
	n, _ := w.Write(r.Out)
	r.Out = r.Out[n:]
}

// NearestOn finds the nearest airfield on a theatre.
func NearestOn(m string, lat, lon float64) (*geo.Airfield, float64) {
	var b *geo.Airfield
	bd := math.Inf(1)
	for _, f := range geo.Fields {
		if f.Map == m {
			if d := f.Local(lat, lon).Len(); d < bd {
				b, bd = f, d
			}
		}
	}
	return b, bd
}
