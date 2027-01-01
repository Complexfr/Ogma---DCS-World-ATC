package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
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
	if err := whole(d.text, d.rows); err != nil {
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
		if *l, err = geo.ReadCharts(b); err == nil {
			err = wholeCharts(b, *l)
		}
		if err != nil {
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

func (d *data) save() error {
	b := d.formatted()
	if _, err := geo.ReadRows(b); err != nil {
		return err
	}
	return store(rowsFile, b)
}

// store replaces a file in one go: an error on the way leaves the old one.
func store(file string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(file), filepath.Base(file)+".*")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Chmod(0o644), f.Close()); err == nil {
		err = os.Rename(f.Name(), file)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// wholeCharts is whole for a file of charts.
func wholeCharts(b []byte, l []*geo.Chart) error {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return err
	}
	text, err := io.ReadAll(z)
	if err != nil {
		return err
	}
	return whole(text, l)
}

// whole checks that Ogma keeps everything a file says: a value too many in a position, for
// example, would be dropped in silence when the file is written again.
func whole(text []byte, read any) error {
	if k, err := twice(json.NewDecoder(bytes.NewReader(text))); err != nil || k != "" {
		return errors.Join(err, fmt.Errorf("%q is given twice", k))
	}
	var had, has any
	if err := json.Unmarshal(text, &had); err != nil {
		return err
	}
	b, err := json.Marshal(read)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &has); err != nil {
		return err
	}
	if at := dropped(had, has, ""); at != "" {
		return fmt.Errorf("%s: wrong number of values, or a value that Ogma does not keep", at)
	}
	return nil
}

// twice gives the first key written twice in the same object: only the last one would be kept.
func twice(d *json.Decoder) (string, error) {
	t, err := d.Token()
	if err != nil || t != json.Delim('{') && t != json.Delim('[') {
		return "", err
	}
	keys := map[any]bool{}
	for d.More() {
		if t == json.Delim('{') {
			k, err := d.Token()
			if err != nil {
				return "", err
			}
			if keys[k] {
				return fmt.Sprint(k), nil
			}
			keys[k] = true
		}
		if k, err := twice(d); err != nil || k != "" {
			return k, err
		}
	}
	_, err = d.Token()
	return "", err
}

// dropped gives the place of the first value of had that is not in has, "" if there is none.
// What is empty may be left out.
func dropped(had, has any, at string) string {
	switch x := had.(type) {
	case map[string]any:
		y, _ := has.(map[string]any)
		for _, k := range slices.Sorted(maps.Keys(x)) {
			if s := dropped(x[k], y[k], at+"."+k); s != "" {
				return s
			}
		}
	case []any:
		y, _ := has.([]any)
		if len(x) != len(y) {
			return map[bool]string{true: "", false: at + "[]"}[len(x) == 0]
		}
		for i := range x {
			if s := dropped(x[i], y[i], fmt.Sprintf("%s[%d]", at, i)); s != "" {
				return s
			}
		}
	default:
		if had != has && had != nil && had != "" && had != 0.0 {
			return at
		}
	}
	return ""
}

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

// printChart writes a chart to a file, or on the screen if there is none. An airfield without a
// chart gets an empty one, to fill in.
func printChart(d *data, key, to string) error {
	i := d.index(key)
	if i < 0 {
		return fmt.Errorf("no airfield %q", key)
	}
	c, file := d.chart(key)
	if c == nil {
		r := d.rows[i]
		c, file = &geo.Chart{Map: r.Map, Name: r.Name, Origin: r.A, Nodes: []float64{}, Names: []string{""}, Edges: []int{}, Holds: [][4]any{}}, "nowhere: an empty chart"
	}
	fmt.Fprintln(os.Stderr, "from", file)
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if to == "" {
		fmt.Println(string(b))
		return nil
	}
	return store(to, append(b, '\n'))
}

// putChart stores a chart written by printChart, or made with the same model.
func putChart(d *data, file string, osm bool) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	c, err := geo.ReadChart(b)
	if err != nil {
		return err
	}
	if err := whole(b, c); err != nil {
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
	return store(file, out.Bytes())
}
