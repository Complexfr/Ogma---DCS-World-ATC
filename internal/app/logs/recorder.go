package logs

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ogma/internal/app/core"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/geo"
)

// Recorder records the flights to replay them with a newer version.
type Recorder struct {
	*core.Base
	Session *Session
}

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

// Replay prepares the replay: everything in miles around the first point.
func (a *Recorder) Replay(id string) map[string]any {
	a.Mu.Lock()
	a.Session.SaveFlight()
	a.Mu.Unlock()
	none := map[string]any{"error": "Aucune trajectoire gardée pour ce vol."}
	if id != filepath.Base(id) || strings.ContainsAny(id, `/\`) {
		return none
	}
	var r analysis.Trail
	b, err := os.ReadFile(TrailPath(a.Dir, id))
	if err != nil || json.Unmarshal(b, &r) != nil || len(r.Own) == 0 {
		return none
	}
	f, _ := NearestOn(r.Map, r.Own[0][1], r.Own[0][2])
	if f == nil {
		return none
	}
	xy := func(lat, lon float64) (float64, float64) {
		v := f.Local(lat, lon)
		return math.Round(v.X/geo.Nm*1000) / 1000, math.Round(v.Y/geo.Nm*1000) / 1000
	}
	own := make([][6]float64, len(r.Own))
	for i, p := range r.Own {
		x, y := xy(p[1], p[2])
		own[i] = [6]float64{p[0], x, y, p[3], p[4], p[5]}
	}
	oth := []map[string]any{}
	for _, m := range r.Oth {
		if m == nil || len(m.P) < 2 {
			continue
		}
		l := make([][4]float64, len(m.P))
		for i, p := range m.P {
			x, y := xy(p[1], p[2])
			l[i] = [4]float64{p[0], x, y, p[3]}
		}
		oth = append(oth, map[string]any{"type": m.Type, "p": l})
	}
	fl := []map[string]any{}
	for _, x := range geo.Fields {
		if x.Map != r.Map {
			continue
		}
		for _, s := range x.Strips {
			d := geo.DirVec(s.Course).Mul(s.Length)
			ax, ay := xy(s.Lat, s.Lon)
			bx, by := xy(s.Geo(d))
			if math.Hypot(ax, ay) < 400 {
				fl = append(fl, map[string]any{"name": x.Name, "a": [2]float64{ax, ay}, "b": [2]float64{bx, by}})
			}
		}
	}
	return map[string]any{"t0": r.T0, "own": own, "oth": oth, "fields": fl}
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
