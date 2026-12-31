package desk

import (
	"time"
)

// Group raid: one target, one time on target, one slot and one altitude block per
// flight. Common to all players in Shared mode.

type Raid struct {
	Map      string
	Name     string
	Lat, Lon float64
	TOT      time.Time
	Slots    []*RaidSlot
	Over     bool
}

// Plan gives everyone a slot: escort and suppression before the strikers, one
// minute between two flights with the same role.
func (r *Raid) Plan() {
	n := map[string]int{}
	for _, s := range r.Slots {
		for _, x := range RaidRoles {
			if x.Name == s.Role {
				s.Tot = r.TOT.Add(x.Off)
				if s.Role == "strike" {
					s.Tot = s.Tot.Add(time.Duration(n[s.Role]) * raidGap)
				}
				n[s.Role]++
			}
		}
	}
}
