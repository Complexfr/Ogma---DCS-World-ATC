package radio

// coachReview is what the instructor says after the flight, in both languages.
type coachReview struct{ en, fr []string }

func (t *coachReview) add(en, fr string) { t.en, t.fr = append(t.en, en), append(t.fr, fr) }
