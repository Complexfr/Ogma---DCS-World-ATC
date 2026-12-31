package desk

import (
	"regexp"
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

type RaidSlot struct {
	E      *State
	Role   string
	Tot    time.Time
	Block  int // thousands of feet, bottom of the block
	Pushed bool
	Done   bool
	At     time.Time // last reminder
	Abort  func()    // tells this player that the raid is cancelled
}

const raidGap = time.Minute

type raidRole struct {
	Name string
	Off  time.Duration // offset from the time on target
	Re   *regexp.Regexp
}

var RaidRoles = []raidRole{
	{"escort", -3 * time.Minute, regexp.MustCompile(`\b(escort|sweep|cap|fighter)\b`)},
	{"suppression", -2 * time.Minute, regexp.MustCompile(`\b(sead|seed|suppression|weasel|harm)\b`)},
	{"strike", 0, regexp.MustCompile(`\b(strike|striker|bomber|attack)\b`)},
}
