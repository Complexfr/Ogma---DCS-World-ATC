package core

// Cabin makes the crew speak.
type Cabin struct {
	*State
	Subtitles *Subtitles
}

// Bord makes the crew speak, in the ATC language (lock held).
func (a *Cabin) Bord(who, en, fr string) {
	t := en
	if a.FrenchOn() {
		t = fr
	}
	a.Add("bord", t, who)
	if a.Syn == nil {
		a.Subtitles.Subtitle(who, t, 'g', ReadTime(t))
	}
	select {
	case a.Speech <- Speech{Text: t, Who: who, Epoch: a.Epoch, By: who}:
	default:
	}
}
