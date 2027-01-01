package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"ogma/internal/domain/geo"
)

const (
	rowsFile = "assets/airfields.json"
	dcsFile  = "assets/taxiways.json.gz"
	osmFile  = "assets/taxiways-osm.json.gz"
)

// data is what the repository says about the airfields. fields has the same order as rows.
type data struct {
	text     []byte // airfields.json
	rows     []geo.Row
	fields   []*geo.Airfield
	dcs, osm []*geo.Chart
}

func load() (*data, error) {
	d := &data{fields: geo.Fields}
	var err error
	if d.text, err = os.ReadFile(rowsFile); err != nil {
		return nil, err
	}
	if d.rows, err = geo.ReadRows(d.text); err != nil {
		return nil, fmt.Errorf("%s: %w", rowsFile, err)
	}
	if len(d.rows) != len(d.fields) {
		return nil, errors.New("airfields.json has just changed: run again")
	}
	for file, l := range map[string]*[]*geo.Chart{dcsFile: &d.dcs, osmFile: &d.osm} {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if *l, err = geo.ReadCharts(b); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	return d, nil
}

// formatted is airfields.json with one airfield per line: a change is one line of the diff.
func (d *data) formatted() []byte {
	var b bytes.Buffer
	for i, r := range d.rows {
		b.WriteString(map[bool]string{true: "[\n", false: ",\n"}[i == 0])
		b.Write(line(r))
	}
	b.WriteString("\n]\n")
	return b.Bytes()
}

func line(r geo.Row) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(r); err != nil {
		panic(err)
	}
	return bytes.TrimSpace(b.Bytes())
}

func (d *data) save() error { return os.WriteFile(rowsFile, d.formatted(), 0o644) }

func (d *data) index(key string) int {
	return slices.IndexFunc(d.rows, func(r geo.Row) bool { return r.Map+"|"+r.Name == key })
}

// chart returns the chart that Ogma uses, and its file.
func (d *data) chart(key string) (*geo.Chart, string) {
	for _, l := range []struct {
		charts []*geo.Chart
		file   string
	}{{d.dcs, dcsFile}, {d.osm, osmFile}} {
		if i := slices.IndexFunc(l.charts, func(c *geo.Chart) bool { return c.Map+"|"+c.Name == key }); i >= 0 {
			return l.charts[i], l.file
		}
	}
	return nil, ""
}

func printChart(d *data, key string) error {
	c, file := d.chart(key)
	if c == nil {
		return fmt.Errorf("no chart for %q", key)
	}
	fmt.Fprintln(os.Stderr, "from", file)
	b, err := json.Marshal(c)
	fmt.Println(string(b))
	return err
}

// putChart stores a chart written by printChart, or made with the same model.
func putChart(d *data, file string, osm bool) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	c := &geo.Chart{}
	j := json.NewDecoder(bytes.NewReader(b))
	j.DisallowUnknownFields()
	if err := j.Decode(c); err != nil {
		return err
	}
	if why := broken(d, c); why != "" {
		return errors.New(why)
	}
	l, file := &d.dcs, dcsFile
	if osm {
		l, file = &d.osm, osmFile
	}
	if i := slices.IndexFunc(*l, func(x *geo.Chart) bool { return x.Map == c.Map && x.Name == c.Name }); i >= 0 {
		(*l)[i] = c
	} else {
		*l = append(*l, c)
	}
	return writeCharts(file, *l)
}

// writeCharts gives the same bytes for the same charts: no date, no name of file.
func writeCharts(file string, l []*geo.Chart) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	z, err := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err != nil {
		return err
	}
	z.Write(b)
	if err := z.Close(); err != nil {
		return err
	}
	return os.WriteFile(file, out.Bytes(), 0o644)
}
