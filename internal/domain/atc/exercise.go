package atc

// did remembers an understood request, for the exercises.
func (e *Engine) did(in string) {
	if e.Did != nil {
		e.Did["i:"+in] = true
	}
}
