package atc

func (e *Engine) IsHeld(svc string) bool { return e.Air != nil && e.Air.Held[SeatKey(e, svc)] }
