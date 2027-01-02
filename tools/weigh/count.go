package main

import (
	"fmt"
	"strings"

	"ogma/internal/domain/nlu"
)

// count is what becomes of messages that are understood today.
type count struct {
	requests, asked, others, emergencies int
}

func (c *count) add(q nlu.Parsed, text string, all bool) {
	w := nlu.Weigh(q)
	switch {
	case w.Act == nlu.Emergency && nlu.ActOf(q.Intent) != nlu.Emergency:
		c.emergencies++
		if all {
			fmt.Printf("    now an emergency: %q (%s)\n", text, q.Intent)
		}
	case w.Act != nlu.Request:
		c.others++
	case w.Clear():
		c.requests++
	default:
		c.requests++
		c.asked++
		if all {
			fmt.Printf("    asked: %q (%s), not explained: %s\n", text, q.Intent, strings.Join(w.Left, " "))
		}
	}
}

func (c *count) show(name string) {
	fmt.Printf("  %-22s %3d requests, %2d asked again (%d%%); %3d other messages, %d of them now emergencies\n",
		name, c.requests, c.asked, (100*c.asked+c.requests/2)/max(c.requests, 1), c.others+c.emergencies, c.emergencies)
}
