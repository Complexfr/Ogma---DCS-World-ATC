package model

// ---- Phraseology grade -----------------------------------------------------

// Grade marks a pilot message, out of 10.
type Grade struct {
	Score int      `json:"score"`
	Tips  []string `json:"tips"`
	Keys  []string `json:"keys"`            // categories, for the debriefing
	Echo  bool     `json:"echo,omitempty"`  // reply to an instruction
	First bool     `json:"first,omitempty"` // first call
	Again bool     `json:"again,omitempty"` // request to say again
}

func (g *Grade) lose(n int, key, tip string) {
	g.Score = max(0, g.Score-n)
	g.Tips, g.Keys = append(g.Tips, tip), append(g.Keys, key)
}
