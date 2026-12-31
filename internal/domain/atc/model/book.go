package model

import (
	"encoding/json"
	"log"
	"math"
	"sort"

	"ogma/internal/domain/port"
	"ogma/internal/domain/traffic"
)

// Book keeps the passes on this PC.
type Book struct {
	File port.Storage
	L    []Score
}

func (b *Book) save() {
	d, _ := json.Marshal(b.L)
	if err := b.File.Save(d); err != nil {
		log.Print("scores: ", err)
	}
}

func (b *Book) Add(s Score) {
	b.L = append(b.L, s)
	if len(b.L) > maxScores {
		b.L = b.L[len(b.L)-maxScores:]
	}
	b.save()
}

func (b *Book) Ranks() []Rank {
	l, last := []Rank{}, map[string][]float64{}
	at := map[string]int{}
	for _, s := range b.L {
		k := traffic.PilotKey(s.Who)
		i, ok := at[k]
		if !ok {
			i = len(l)
			at[k] = i
			l = append(l, Rank{Who: s.Who, Best: s.M})
		}
		l[i].Passes++
		l[i].Best = math.Min(l[i].Best, s.M)
		if last[k] = append(last[k], s.M); len(last[k]) > 10 {
			last[k] = last[k][1:]
		}
	}
	for i := range l {
		v := last[traffic.PilotKey(l[i].Who)]
		for _, m := range v {
			l[i].Mean += m / float64(len(v))
		}
		l[i].Mean = math.Round(l[i].Mean*10) / 10
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].Mean < l[j].Mean })
	return l
}

func (b *Book) View() any {
	n := len(b.L)
	last := []Score{}
	for i := n - 1; i >= 0 && len(last) < 30; i-- {
		last = append(last, b.L[i])
	}
	return map[string]any{"ranks": b.Ranks(), "last": last}
}
