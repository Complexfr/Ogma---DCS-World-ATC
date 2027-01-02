package multi

import "time"

// HostSpoke lists the frequencies on which ATC has heard the player of this PC through SRS since then. ok is
// false if this Ogma cannot know: it does not control, or has not found the player on the server (lock held).
func (a *Sharing) HostSpoke(since time.Time) (l []float64, ok bool) {
	s := a.Sh
	if s == nil || s.Grp != nil || !s.Active() {
		return nil, false
	}
	for _, p := range s.Net.Peers() {
		if !a.isHost(p) {
			continue
		}
		ok = true
		for _, x := range s.Net.Spoke(p.ClientGuid, since) {
			if x.Mod <= 1 {
				l = append(l, x.MHz())
			}
		}
	}
	return l, ok
}
