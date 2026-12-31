package nlu

import (
	"sort"
)

type Lesson struct {
	Key   string         `json:"key"`   // useful words, without digits
	Text  string         `json:"text"`  // last phrase heard, digits masked
	Votes map[string]int `json:"votes"` // request: weight
	Phase string         `json:"phase,omitempty"`
	Lang  string         `json:"lang,omitempty"`
	At    string         `json:"at"`
	Sent  bool           `json:"sent,omitempty"`
}

func (l *Lesson) Best() (in string, n int) {
	keys := make([]string, 0, len(l.Votes))
	for k := range l.Votes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	second := 0
	for _, k := range keys {
		if v := l.Votes[k]; v > n {
			in, n, second = k, v, n
		} else if v > second {
			second = v
		}
	}
	if n < 2*second {
		return "", 0 // two meanings for the same words: assume nothing
	}
	return in, n
}
