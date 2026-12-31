package simkit

func (r *Rig) Side1(svc, text, want string) {
	r.T.Helper()
	r.Last = ""
	r.E.HearSide(svc, text)
	r.Want(want)
}
