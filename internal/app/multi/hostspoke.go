package multi

import "ogma/internal/adapter/srs"

// HostSpoke lists the last messages that ATC has heard from the player of this PC through SRS. ok is false if
// this Ogma cannot know: it does not control, or has not found the player on the server (lock held).
func (a *Sharing) HostSpoke() (l []srs.Spoken, ok bool) {
	s := a.Sh
	if s == nil || s.Grp != nil || !s.Active() {
		return nil, false
	}
	for _, p := range s.Net.Peers() {
		if a.isHost(p) {
			l, ok = append(l, s.Net.Spoke(p.ClientGuid)...), true
		}
	}
	return l, ok
}
