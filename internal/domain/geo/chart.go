package geo

import (
	"bytes"
	"compress/gzip"

	"ogma/assets"
)

// Chart is the ground chart of an airfield, in metres around Origin (x to the east, y to the
// north), as assets/taxiways.json.gz and assets/taxiways-osm.json.gz give it.
type Chart struct {
	Map    string     `json:"m"`
	Name   string     `json:"n"`
	Origin [2]float64 `json:"o"` // latitude, longitude
	Nodes  []float64  `json:"p"` // x, y, x, y...
	Names  []string   `json:"v"` // names of the taxiways; the first is empty
	Edges  []int      `json:"e"` // segments: node, node, name...
	Holds  [][4]any   `json:"h"` // signs of the holding points: taxiway, x, y, runway
	osm    bool
}

// ReadCharts reads one of the two files.
func ReadCharts(b []byte) (l []*Chart, err error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return l, decode(z, &l)
}

// ReadChart reads one chart, as tools/airfields writes it.
func ReadChart(b []byte) (*Chart, error) {
	c := &Chart{}
	return c, decode(bytes.NewReader(b), c)
}

var charts = func() map[string]*Chart {
	m := map[string]*Chart{}
	read := func(b []byte, osm bool) {
		l, err := ReadCharts(b)
		if err != nil {
			panic("taxiway charts: " + err.Error())
		}
		for _, c := range l {
			c.osm = osm
			m[c.Map+"|"+c.Name] = c
		}
	}
	read(assets.TaxiwaysOSM, true)
	read(assets.Taxiways, false) // a survey made in DCS takes precedence
	return m
}()
