package model

import (
	"fmt"
	"sort"
	"strings"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

type Cluster struct {
	Pos  geo.Vec
	Alt  float64
	List []*traffic.Track
}

// describe sums up a group: "3 tanks and 2 trucks".
func (c *Cluster) Describe() string {
	n, order := map[string]int{}, []string{}
	for _, t := range c.List {
		k := landName(t.Type)
		if n[k] == 0 {
			order = append(order, k)
		}
		n[k]++
	}
	sort.SliceStable(order, func(i, j int) bool { return n[order[i]] > n[order[j]] })
	var l []string
	for _, k := range order[:min(3, len(order))] {
		s := fmt.Sprintf("%d %s", n[k], k)
		if n[k] > 1 && k != "troops" && k != "artillery" {
			s += "s"
		}
		l = append(l, s)
	}
	if len(l) > 1 {
		return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
	}
	return strings.Join(l, "")
}
