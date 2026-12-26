package main

import (
	"container/heap"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Menaces sol-air : portées de tir des unités de DCS (données publiques de
// pydcs, en mètres), alerte avant l'entrée, puis route de contournement.
// L'artillerie légère et les missiles portables restent inconnus de l'AWACS.

var samKinds = []struct {
	key, name string
	reach     float64
}{
	{"S-200_Launcher", "S A 5", 255000}, {"S-300PS 5P85", "S A 10", 120000}, {"Patriot ln", "Patriot", 100000}, {"SA-11 Buk LN", "S A 11", 50000}, {"Hawk ln", "Hawk", 45000}, {"S_75M_Volhov", "S A 2", 43000},
	{"CHAP_IRISTSLM_LN", "Iris", 40000}, {"Kub 2P25 ln", "S A 6", 25000}, {"CHAP_PantsirS1", "S A 22", 20000}, {"5p73 s-125 ln", "S A 3", 18000}, {"CHAP_TorM2", "S A 15", 16000}, {"NASAMS_LN", "NASAMS", 15000}, {"HQ-7_LN", "H Q 7", 15000},
	{"Tor 9A331", "S A 15", 12000}, {"Osa 9A33 ln", "S A 8", 10300}, {"M48 Chaparral", "Chaparral", 8500}, {"2S6 Tunguska", "S A 19", 8000}, {"Roland ADS", "Roland", 8000}, {"rapier_fsa_launcher", "Rapier", 6800},
}

// Sam est un site : les lanceurs voisins du même système n'en font qu'un.
type Sam struct {
	Name  string
	Pos   Vec
	Reach float64 // mètres
	id    string
}

func (e *Engine) sams() (l []Sam) {
	o := e.Tr.Own
	var list []*Track
	for _, t := range e.Tr.Ships {
		if t.Land && e.sideOf(t) == "hostile" {
			list = append(list, t)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
next:
	for _, t := range list {
		for _, k := range samKinds {
			if !strings.HasPrefix(strings.ToLower(t.Type), strings.ToLower(k.key)) {
				continue
			}
			for i := range l {
				if l[i].Name == k.name && l[i].Pos.Sub(t.Pos).Len() < 6000 {
					continue next
				}
			}
			l = append(l, Sam{k.name, t.Pos, k.reach, t.ID})
			continue next
		}
	}
	if o != nil {
		sort.SliceStable(l, func(i, j int) bool {
			return l[i].Pos.Sub(o.Pos).Len()-l[i].Reach < l[j].Pos.Sub(o.Pos).Len()-l[j].Reach
		})
	}
	return
}

func (s Sam) text(e *Engine) string {
	v := s.Pos.Sub(e.Tr.Own.Pos)
	return fmt.Sprintf("%s bears %s, %s, threat range %s", s.Name, e.mag(v.Hdg()), miles(v.Len()), miles(s.Reach))
}

// samWatch prévient avant l'entrée dans une zone de tir, puis donne la sortie.
func (e *Engine) samWatch(p *Pilot, quiet bool) bool {
	o := e.Tr.Own
	if !quiet || o == nil || o.Ground || o.GS < 60 || !e.Tr.SeesOthers {
		return false
	}
	l := e.sams()
	for _, s := range l {
		v := s.Pos.Sub(o.Pos)
		if v.Len() < s.Reach {
			if e.once(p, "samin"+s.id, 3*time.Minute) {
				p.told["sam"+s.id] = e.Now()
				e.say(p, "", "", "you are inside %s threat range, %s, exit heading %s", s.Name, "site bears "+e.mag(v.Hdg())+", "+miles(v.Len()), e.mag(norm360(v.Hdg()+180)))
				return true
			}
			continue
		}
		// Entrée prévue dans les 90 secondes sur la route actuelle.
		vel := dirVec(o.Trk).Mul(o.GS * kt)
		tm := clamp(v.Dot(vel)/math.Max(1, vel.Dot(vel)), 0, 90)
		if v.Sub(vel.Mul(tm)).Len() < s.Reach*1.05 && e.once(p, "sam"+s.id, 4*time.Minute) {
			half := math.Asin(math.Min(1, s.Reach*1.15/math.Max(v.Len(), 1))) / rad
			h, best := v.Hdg()+half, 400.0
			for _, x := range []float64{v.Hdg() + half, v.Hdg() - half} {
				c := math.Abs(angDiff(x, o.Trk))
				for _, y := range l { // éviter un autre site
					if y.id != s.id && e.crosses(o.Pos, o.Pos.Add(dirVec(x).Mul(v.Len())), y.Pos, y.Reach) {
						c += 200
					}
				}
				if c < best {
					h, best = norm360(x), c
				}
			}
			e.say(p, "", "", "caution, %s, %s to avoid", s.text(e), e.turn(o, h))
			return true
		}
	}
	return false
}

// crosses dit si le segment a-b passe dans un cercle.
func (e *Engine) crosses(a, b, c Vec, r float64) bool {
	d := b.Sub(a)
	k := clamp(c.Sub(a).Dot(d)/math.Max(1, d.Dot(d)), 0, 1)
	return a.Add(d.Mul(k)).Sub(c).Len() < r
}

type gridNode struct {
	i    int
	cost float64
}
type gridHeap []gridNode

func (h gridHeap) Len() int           { return len(h) }
func (h gridHeap) Less(i, j int) bool { return h[i].cost < h[j].cost }
func (h gridHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *gridHeap) Push(x any)        { *h = append(*h, x.(gridNode)) }
func (h *gridHeap) Pop() any          { o := *h; x := o[len(o)-1]; *h = o[:len(o)-1]; return x }

// saferoute trouve une route qui évite les zones de tir. ok est faux si l'arrivée
// ou toute route passe dans l'une d'elles : la moins exposée est alors rendue.
func (e *Engine) saferoute(from, to Vec, l []Sam) (route []Vec, ok bool) {
	free := func(a, b Vec) bool {
		for _, s := range l {
			if e.crosses(a, b, s.Pos, s.Reach*1.08) {
				return false
			}
		}
		return true
	}
	if free(from, to) {
		return []Vec{from, to}, true
	}
	pad := 40 * nm
	for _, s := range l {
		pad = math.Max(pad, math.Min(s.Reach*1.3, 160*nm))
	}
	lo := Vec{math.Min(from.X, to.X) - pad, math.Min(from.Y, to.Y) - pad}
	hi := Vec{math.Max(from.X, to.X) + pad, math.Max(from.Y, to.Y) + pad}
	step := math.Max(2*nm, math.Max(hi.X-lo.X, hi.Y-lo.Y)/110)
	w, h := int((hi.X-lo.X)/step)+1, int((hi.Y-lo.Y)/step)+1
	at := func(i int) Vec { return Vec{lo.X + float64(i%w)*step, lo.Y + float64(i/w)*step} }
	idx := func(v Vec) int { return int((v.Y-lo.Y)/step+0.5)*w + int((v.X-lo.X)/step+0.5) }
	price := make([]float64, w*h)
	for i := range price {
		price[i] = 1
		for _, s := range l {
			if x := at(i).Sub(s.Pos).Len() / s.Reach; x < 1.12 {
				price[i] += 25 * (1.4 - x)
			}
		}
	}
	dist, prev := make([]float64, w*h), make([]int, w*h)
	for i := range dist {
		dist[i], prev[i] = math.Inf(1), -1
	}
	a, b := idx(from), min(idx(to), w*h-1)
	dist[a] = 0
	q := &gridHeap{{a, 0}}
	for q.Len() > 0 {
		n := heap.Pop(q).(gridNode)
		if n.i == b {
			break
		}
		if n.cost > dist[n.i] {
			continue
		}
		x, y := n.i%w, n.i/w
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				u, v := x+dx, y+dy
				if u < 0 || v < 0 || u >= w || v >= h || dx == 0 && dy == 0 {
					continue
				}
				j := v*w + u
				if c := n.cost + math.Hypot(float64(dx), float64(dy))*(price[n.i]+price[j])/2; c < dist[j] {
					dist[j], prev[j] = c, n.i
					heap.Push(q, gridNode{j, c})
				}
			}
		}
	}
	var cells []Vec
	for i := b; i >= 0; i = prev[i] {
		cells = append(cells, at(i))
	}
	for i, j := 0, len(cells)-1; i < j; i, j = i+1, j-1 {
		cells[i], cells[j] = cells[j], cells[i]
	}
	cells[0], cells[len(cells)-1] = from, to
	// Garder le moins de virages possible.
	route = []Vec{from}
	for i := 0; i < len(cells)-1; {
		j := len(cells) - 1
		for j > i+1 && !free(cells[i], cells[j]) {
			j--
		}
		route = append(route, cells[j])
		i = j
	}
	if len(route) > 8 { // enfermé dans une zone : la route directe, déclarée dangereuse
		return []Vec{from, to}, false
	}
	ok = true
	for i := 1; i < len(route); i++ {
		ok = ok && free(route[i-1], route[i])
	}
	return route, ok
}

// samAsk traite « any threats » et « safe route to… ».
func (e *Engine) samAsk(p *Pilot, in, norm string) bool {
	if in != "sams" && in != "saferoute" {
		return false
	}
	o := e.Tr.Own
	if !e.Tr.SeesOthers {
		e.say(p, "", "", "no picture available, surface threats unknown")
		return true
	}
	l := e.sams()
	if in == "sams" {
		if len(l) == 0 {
			e.say(p, "", "", "no known surface threat within 60 miles")
			return true
		}
		var s []string
		for _, x := range l[:min(3, len(l))] {
			s = append(s, x.text(e))
			p.told["sam"+x.id] = e.Now()
		}
		e.say(p, "", "", "%d known site%s, %s", len(l), map[bool]string{true: "s"}[len(l) > 1], strings.Join(s, ", "))
		return true
	}
	to, name := e.F.Center(), e.F.Name
	if c := e.carrier(); c != nil && e.CV.Phase != "" {
		to, name = c.Pos, "mother"
	}
	if f := anyDest(norm, e.F); f != nil {
		to, name = e.fieldPos(f), f.Name
	} else if strings.Contains(norm, "target") {
		if at, n, ok := e.strikePoint(); ok {
			to, name = at, n
		}
	}
	r, ok := e.saferoute(o.Pos, to, l)
	lat := make([]geo, len(r))
	for i, v := range r {
		lat[i].Lat, lat[i].Lon = e.F.Geo(v)
	}
	e.Route, e.routeMap = lat, e.F.Map
	pre := "safe route to " + name
	if !ok {
		pre = "no safe route to " + name + ", least exposed"
	}
	s := []string{pre}
	for i := 1; i < len(r); i++ {
		v := r[i].Sub(r[i-1])
		w := "heading "
		if i > 1 {
			w = "then heading "
		}
		s = append(s, w+e.mag(v.Hdg())+" for "+miles(v.Len()))
	}
	e.say(p, "", "", "%s", strings.Join(s, ", "))
	return true
}

type geo struct{ Lat, Lon float64 }

// routeTurn rappelle le virage au point suivant de la route sûre.
func (e *Engine) routeTurn(p *Pilot, quiet bool) bool {
	o := e.Tr.Own
	if len(e.Route) < 2 || e.routeMap != e.F.Map || o == nil || o.Ground {
		return false
	}
	at := func(i int) Vec { return e.F.Local(e.Route[i].Lat, e.Route[i].Lon) }
	if o.Pos.Sub(at(1)).Len() > math.Max(1.5*nm, o.GS*kt*12) || !quiet {
		return false
	}
	e.Route = e.Route[1:]
	if len(e.Route) < 2 {
		e.Route = nil
		return false
	}
	v := at(1).Sub(o.Pos)
	e.say(p, "", "", "%s for %s", e.turn(o, v.Hdg()), miles(v.Len()))
	return true
}
