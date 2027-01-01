// Command basemap makes the background map of the zone editor, assets/basemap.json.gz, from
// the GeoJSON files of Natural Earth (public domain, naturalearthdata.com):
//
//	go run ./tools/basemap <folder with ne_10m_land.geojson and the others>
//
// They are at github.com/nvkelso/natural-earth-vector, folder geojson. Each map of DCS keeps
// only what is around its airfields, rounded to a thousandth of a degree.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ogma/internal/domain/geo"
)

const (
	margin = 2.5   // degrees kept around the airfields
	detail = 0.004 // points closer than this to a straight line are dropped
	grain  = 1000  // steps in one degree
)

// box is south, west, north, east.
type box [4]float64

// plate is the background of one map. Each line is latitude, longitude, then the steps to
// the next points.
type plate struct {
	Box     box      `json:"box"`
	Land    [][]int  `json:"land"`
	Lakes   [][]int  `json:"lakes"`
	Rivers  [][]int  `json:"rivers"`
	Borders [][]int  `json:"borders"`
	Roads   [][]int  `json:"roads"`
	Towns   [][4]any `json:"towns"` // name, latitude, longitude, 1 for the largest
}

type feature struct {
	Properties map[string]any
	Geometry   struct {
		Type        string
		Coordinates json.RawMessage
	}
}

type point = [2]float64 // longitude, latitude, as in GeoJSON

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/basemap <folder>")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(dir string) error {
	plates := map[string]*plate{}
	for _, l := range geo.Lands {
		plates[l.Name] = &plate{Box: around(l.Name)}
	}
	all := func(feature) bool { return true }
	rank := func(key string, most float64) func(feature) bool {
		return func(f feature) bool {
			v, ok := f.Properties[key].(float64)
			return ok && v <= most
		}
	}
	for _, x := range []struct {
		file string
		area bool
		keep func(feature) bool
		to   func(*plate) *[][]int
	}{
		{"ne_10m_land", true, all, func(p *plate) *[][]int { return &p.Land }},
		{"ne_10m_minor_islands", true, all, func(p *plate) *[][]int { return &p.Land }},
		{"ne_10m_lakes", true, rank("scalerank", 8), func(p *plate) *[][]int { return &p.Lakes }},
		{"ne_10m_rivers_lake_centerlines", false, rank("scalerank", 8), func(p *plate) *[][]int { return &p.Rivers }},
		{"ne_10m_admin_0_boundary_lines_land", false, all, func(p *plate) *[][]int { return &p.Borders }},
		{"ne_10m_roads", false, onLand(rank("scalerank", 7)), func(p *plate) *[][]int { return &p.Roads }},
	} {
		l, err := read(dir, x.file)
		if err != nil {
			return err
		}
		for _, f := range l {
			if x.keep(f) {
				for _, p := range plates {
					to := x.to(p)
					*to = append(*to, shapes(f, x.area, p.Box)...)
				}
			}
		}
	}
	if err := towns(dir, plates); err != nil {
		return err
	}
	return write(plates)
}

// onLand leaves the ferries out of the roads.
func onLand(keep func(feature) bool) func(feature) bool {
	return func(f feature) bool {
		kind, _ := f.Properties["featurecla"].(string)
		return keep(f) && !strings.Contains(kind, "Ferry")
	}
}

// around gives the limits of a map: its airfields, and the margin.
func around(name string) box {
	b := box{90, 180, -90, -180}
	for _, f := range geo.Fields {
		if f.Map == name {
			b = box{min(b[0], f.Lat-margin), min(b[1], f.Lon-margin*1.4), max(b[2], f.Lat+margin), max(b[3], f.Lon+margin*1.4)}
		}
	}
	return b
}

func read(dir, name string) ([]feature, error) {
	b, err := os.ReadFile(filepath.Join(dir, name+".geojson"))
	if err != nil {
		return nil, err
	}
	var c struct{ Features []feature }
	err = json.Unmarshal(b, &c)
	return c.Features, err
}

// shapes cuts a feature to a box. area: closed outlines, otherwise lines.
func shapes(f feature, area bool, b box) (out [][]int) {
	for _, l := range lines(f) {
		if area {
			l = simple(clipArea(l, b))
			if len(l) > 3 {
				out = append(out, pack(l))
			}
			continue
		}
		for _, x := range clipLine(l, b) {
			out = append(out, pack(simple(x)))
		}
	}
	return
}

// lines lists the outlines or the lines of a feature.
func lines(f feature) (l [][]point) {
	c := f.Geometry.Coordinates
	switch f.Geometry.Type {
	case "LineString":
		var x []point
		json.Unmarshal(c, &x)
		l = [][]point{x}
	case "MultiLineString", "Polygon":
		json.Unmarshal(c, &l)
	case "MultiPolygon":
		var x [][][]point
		json.Unmarshal(c, &x)
		l = slices.Concat(x...)
	}
	return
}

// clipArea cuts an outline along the four sides of the box, one after the other.
func clipArea(l []point, b box) []point {
	for _, s := range []struct {
		axis  int
		at    float64
		above bool
	}{{0, b[1], true}, {0, b[3], false}, {1, b[0], true}, {1, b[2], false}} {
		var out []point
		in := func(p point) bool { return (p[s.axis] >= s.at) == s.above }
		for i, p := range l {
			q := l[(i+len(l)-1)%len(l)]
			if in(p) != in(q) {
				k := (s.at - q[s.axis]) / (p[s.axis] - q[s.axis])
				out = append(out, point{q[0] + (p[0]-q[0])*k, q[1] + (p[1]-q[1])*k})
			}
			if in(p) {
				out = append(out, p)
			}
		}
		if l = out; len(l) == 0 {
			break
		}
	}
	return l
}

// clipLine keeps the parts of a line in the box, with the point before and after.
func clipLine(l []point, b box) (out [][]point) {
	in := func(p point) bool { return p[0] >= b[1] && p[0] <= b[3] && p[1] >= b[0] && p[1] <= b[2] }
	var x []point
	for i, p := range l {
		near := in(p) || i > 0 && in(l[i-1]) || i+1 < len(l) && in(l[i+1])
		if near {
			x = append(x, p)
		}
		if (!near || i == len(l)-1) && len(x) > 1 {
			out = append(out, x)
		}
		if !near {
			x = nil
		}
	}
	return
}

// simple drops the points that hardly change a line.
func simple(l []point) []point {
	if len(l) < 3 {
		return l
	}
	a, z := l[0], l[len(l)-1]
	far, at := 0.0, 0
	for i := 1; i < len(l)-1; i++ {
		d := math.Hypot(l[i][0]-a[0], l[i][1]-a[1])
		if n := math.Hypot(z[0]-a[0], z[1]-a[1]); n > 0 {
			d = math.Abs((z[0]-a[0])*(a[1]-l[i][1])-(a[0]-l[i][0])*(z[1]-a[1])) / n
		}
		if d > far {
			far, at = d, i
		}
	}
	if far < detail {
		return []point{a, z}
	}
	return append(simple(l[:at+1:at+1]), simple(l[at:])[1:]...)
}

func pack(l []point) []int {
	var out []int
	lat, lon := 0, 0
	for _, p := range l {
		y, x := int(math.Round(p[1]*grain)), int(math.Round(p[0]*grain))
		if len(out) > 0 && y == lat && x == lon {
			continue
		}
		out = append(out, y-lat, x-lon)
		lat, lon = y, x
	}
	return out
}

func towns(dir string, plates map[string]*plate) error {
	l, err := read(dir, "ne_10m_populated_places_simple")
	if err != nil {
		return err
	}
	for _, f := range l {
		lat, _ := f.Properties["latitude"].(float64)
		lon, _ := f.Properties["longitude"].(float64)
		people, _ := f.Properties["pop_max"].(float64)
		size := 3
		if people > 1e6 {
			size = 1
		} else if people > 1e5 {
			size = 2
		}
		for _, p := range plates {
			if b := p.Box; lat > b[0] && lat < b[2] && lon > b[1] && lon < b[3] {
				p.Towns = append(p.Towns, [4]any{f.Properties["name"], math.Round(lat*grain) / grain, math.Round(lon*grain) / grain, size})
			}
		}
	}
	return nil
}

func write(plates map[string]*plate) error {
	var out bytes.Buffer
	z, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err := json.NewEncoder(z).Encode(plates); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	for n, p := range plates {
		fmt.Println(n, p.Box, len(p.Land), len(p.Lakes), len(p.Rivers), len(p.Borders), len(p.Roads), len(p.Towns))
	}
	fmt.Println(out.Len()/1024, "KB")
	return os.WriteFile(filepath.Join("assets", "basemap.json.gz"), out.Bytes(), 0o644)
}
