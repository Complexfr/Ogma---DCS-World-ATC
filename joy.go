package main

import (
	"regexp"
	"strings"
	"sync"
)

// joyState suit les boutons de tous les contrôleurs HID.
type joyState struct {
	mu    sync.Mutex
	devs  map[string]*joyDev
	watch bool
	seen  map[PTT]bool // boutons enfoncés pendant l'affectation
	pick  *PTT
}

type joyDev struct {
	name string
	on   map[byte]map[int]bool // par numéro de rapport HID
}

var joys = joyState{devs: map[string]*joyDev{}}

func (j *joyState) add(path, name string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.devs[path] == nil {
		j.devs[path] = &joyDev{name: name, on: map[byte]map[int]bool{}}
	}
}

func (j *joyState) remove(path string) { j.mu.Lock(); delete(j.devs, path); j.mu.Unlock() }

// report enregistre les boutons enfoncés annoncés par un rapport.
func (j *joyState) report(path string, id byte, btns []int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	d := j.devs[path]
	if d == nil {
		return
	}
	now := map[int]bool{}
	for _, b := range btns {
		now[b] = true
		if j.watch && !d.on[id][b] {
			j.seen[PTT{Dev: path, Name: d.name, Btn: b}] = true
		}
	}
	for b := range d.on[id] {
		// On retient un bouton quand il est relâché : un interrupteur resté
		// enclenché sur la manette des gaz n'est ainsi jamais choisi.
		if k := (PTT{Dev: path, Name: d.name, Btn: b}); j.watch && !now[b] && j.seen[k] && j.pick == nil {
			j.pick = &k
		}
	}
	d.on[id] = now
}

func (j *joyState) capture(on bool) {
	j.mu.Lock()
	j.watch, j.seen, j.pick = on, map[PTT]bool{}, nil
	j.mu.Unlock()
}

func (j *joyState) picked() (PTT, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.pick == nil {
		return PTT{}, false
	}
	return *j.pick, true
}

// named dit si un bouton est enfoncé sur le contrôleur que SRS désigne par son
// nom, ou à défaut par son modèle.
func (j *joyState) named(name, model string, btn int) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	for path, d := range j.devs {
		if !strings.EqualFold(strings.TrimSpace(name), d.name) && (model == "" || !strings.EqualFold(reVid.FindString(path), model)) {
			continue
		}
		for _, m := range d.on {
			if m[btn] {
				return true
			}
		}
	}
	return false
}

func (j *joyState) names() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	l := []string{}
	for _, d := range j.devs {
		l = append(l, d.name)
	}
	return l
}

var reVid = regexp.MustCompile(`(?i)VID_[0-9A-F]{4}&PID_[0-9A-F]{4}`)

// down dit si le bouton est enfoncé. Si le contrôleur a changé de prise USB,
// un contrôleur du même modèle le remplace.
func (j *joyState) down(p PTT) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	is := func(d *joyDev) bool {
		for _, m := range d.on {
			if m[p.Btn] {
				return true
			}
		}
		return false
	}
	if d := j.devs[p.Dev]; d != nil {
		return is(d)
	}
	model := reVid.FindString(p.Dev)
	for k, d := range j.devs {
		if model != "" && strings.EqualFold(reVid.FindString(k), model) && is(d) {
			return true
		}
	}
	return false
}
