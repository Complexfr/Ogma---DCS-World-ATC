package desktop

import (
	"regexp"
	"strings"
	"sync"
)

// joyState tracks the buttons of all HID controllers.
type joyState struct {
	mu    sync.Mutex
	devs  map[string]*joyDev
	watch bool
	seen  map[PTT]bool // buttons pressed during binding
	pick  *PTT
}

type joyDev struct {
	name string
	on   map[byte]map[int]bool // by HID report number
}

var Joys = joyState{devs: map[string]*joyDev{}}

func (j *joyState) Add(path, name string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.devs[path] == nil {
		j.devs[path] = &joyDev{name: name, on: map[byte]map[int]bool{}}
	}
}

func (j *joyState) Remove(path string) { j.mu.Lock(); delete(j.devs, path); j.mu.Unlock() }

// Report records the pressed buttons given by a report.
func (j *joyState) Report(path string, id byte, btns []int) {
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
		// A button is picked when it is released: that way, a switch left on on the
		// throttle is never chosen.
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

// Named tells whether a button is pressed on the controller SRS identifies by
// name, or failing that by model.
func (j *joyState) Named(name, model string, btn int) bool {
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

func (j *joyState) Names() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	l := []string{}
	for _, d := range j.devs {
		l = append(l, d.name)
	}
	return l
}

var reVid = regexp.MustCompile(`(?i)VID_[0-9A-F]{4}&PID_[0-9A-F]{4}`)

// down tells whether the button is pressed. If the controller moved to another USB
// port, a controller of the same model replaces it.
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
