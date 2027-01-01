package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// measured is an airfield as survey.lua writes it in dcs.log.
type measured struct {
	id, name string
	lat, lon float64
	altM     float64
	parking  []float64
	runways  []stretch
	failed   bool // DCS gave an error on the way: what is here is not complete
}

// readSurvey reads the last complete survey of a log: theatre is the name of the map in DCS.
func readSurvey(log string) (theatre string, l []*measured, err error) {
	var now []*measured
	var on string
	open := false
	for n, x := range strings.Split(log, "\n") {
		_, x, ok := strings.Cut(strings.TrimSpace(x), "OGMA-SURVEY|")
		if !ok {
			continue
		}
		w := strings.Split(x, "|")
		switch {
		case w[0] == "map" && len(w) == 2:
			on, now, open = w[1], nil, true
		case w[0] == "end":
			theatre, l, open = on, now, false
		case w[0] == "error" && len(w) > 3:
			now = failure(now, w)
		default:
			if now, err = record(now, w); err != nil {
				return "", nil, fmt.Errorf("line %d: %w", n+1, err)
			}
		}
	}
	if open && len(l) > 0 {
		return "", nil, fmt.Errorf("the last survey, of %s, stopped on the way: measure again", on)
	}
	if len(l) == 0 {
		return "", nil, errors.New("no complete survey in this file: see survey.lua")
	}
	return theatre, l, nil
}

// failure marks the airfield that DCS could not measure to the end.
func failure(l []*measured, w []string) []*measured {
	fmt.Println("DCS could not measure", strings.Join(w[1:], ": "))
	if n := len(l); n == 0 || l[n-1].id != w[1] {
		l = append(l, &measured{id: w[1], name: w[2], lat: math.NaN(), lon: math.NaN()})
	}
	l[len(l)-1].failed = true
	return l
}

var sizes = map[string]int{"field": 6, "runway": 7, "parking": 4}

// record adds a line to the airfield it is about: always the last one.
func record(l []*measured, w []string) ([]*measured, error) {
	if sizes[w[0]] != len(w) {
		return nil, fmt.Errorf("not a line of survey.lua: %v", w)
	}
	from := map[string]int{"field": 3, "runway": 3, "parking": 2}[w[0]]
	var v []float64
	for _, s := range w[from:] {
		x, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, fmt.Errorf("%q is not a number", s)
		}
		v = append(v, x)
	}
	if w[0] == "field" {
		return append(l, &measured{id: w[1], name: w[2], lat: v[0], lon: v[1], altM: v[2]}), nil
	}
	if len(l) == 0 || l[len(l)-1].id != w[1] {
		return nil, fmt.Errorf("%s without its airfield", w[0])
	}
	m := l[len(l)-1]
	if w[0] == "parking" {
		m.parking = v
	} else {
		m.runways = append(m.runways, stretch{w[2], [2]float64{v[0], v[1]}, [2]float64{v[2], v[3]}})
	}
	return l, nil
}
