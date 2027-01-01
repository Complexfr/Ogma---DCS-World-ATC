package coach

import (
	"fmt"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// situation is where a pilot is, to find what they must say to the airfield.
type situation struct {
	*Coach
	p   *model.Pilot
	o   *traffic.Track
	v   geo.Vec // from the airfield to the aircraft
	rwy string  // runway of the pilot, or the one in use for landing
}

// phaseHints gives the hint of each phase; nothing to say in the others.
var phaseHints = map[string]func(*situation) model.Hint{
	model.PhNew:     (*situation).firstCall,
	model.PhLeft:    (*situation).firstCall,
	model.PhStart:   (*situation).start,
	model.PhTaxi:    (*situation).taxi,
	model.PhHold:    (*situation).taxi,
	model.PhLineup:  (*situation).lineup,
	model.PhTakeoff: (*situation).takeoff,
	model.PhDep:     (*situation).departure,
	model.PhInbound: (*situation).inbound,
	model.PhPattern: (*situation).pattern,
	model.PhCleared: (*situation).cleared,
	model.PhRollout: (*situation).rollout,
}

// call writes a message to a position, with its name on the first call.
func (s *situation) call(svc, text string) string {
	p := s.p
	if p.Svc == "" && !p.Greeted || p.Svc != "" && (p.Svc != svc || !p.Greeted) || p.Sent == svc {
		return s.Station(p, svc) + ", " + p.Callsign + ", " + text
	}
	return p.Callsign + ", " + text
}

func (s *situation) tower(text string) string { return s.call(station.Tower, text) }

// where gives the distance and the direction of the aircraft from the airfield.
func (s *situation) where() string {
	return phrase.Miles(s.v.Len()) + " " + phrase.Cardinal(s.v.Hdg())
}

func (s *situation) firstCall() model.Hint {
	left, far := s.p.Phase == model.PhLeft, s.v.Len()
	if s.o.Ground {
		if left {
			return model.Hint{}
		}
		return model.Hint{Say: s.call(station.Ground, "request start-up"), Why: "Demande la mise en route."}
	}
	if far > config.Coach.VeryFar || left && far > config.Coach.FarLeaving {
		return model.Hint{Say: "", Why: "En route. Appelle l'approche vers 40 milles du terrain."}
	}
	svc := station.Tower
	if far > config.Circuit.Far {
		svc = station.Approach
	}
	return model.Hint{Say: s.call(svc, s.where()+", inbound for landing"), Why: "Annonce ta position et ta demande."}
}

func (s *situation) start() model.Hint {
	return model.Hint{Say: s.call(station.Ground, "request taxi"), Why: "Moteurs en route, prêt à rouler."}
}

func (s *situation) taxi() model.Hint {
	p := s.p
	if p.Pending == "takeoff" {
		return model.Hint{Say: "", Why: "Attends l'autorisation de la tour."}
	}
	if s.o.Pos.Sub(s.HoldPos(p, s.Dep(p))).Len() > config.Taxi.AwayFromHold && p.Phase == model.PhTaxi {
		return model.Hint{Say: "", Why: "Roule jusqu'au point d'arrêt de la piste " + s.Dep(p) + "."}
	}
	return model.Hint{Say: s.tower(strings.TrimPrefix(s.ReadyCall(p), "report ")), Why: "Au point d'arrêt, avant d'entrer sur la piste."}
}

func (s *situation) lineup() model.Hint {
	if s.Aligned(s.p) {
		return model.Hint{Say: s.tower("ready for departure"), Why: "Aligné et prêt à décoller."}
	}
	return model.Hint{Say: "", Why: "Aligne-toi et attends l'autorisation de décoller."}
}

func (s *situation) takeoff() model.Hint {
	if s.o.Ground {
		return model.Hint{Say: "", Why: "Décolle."}
	}
	return model.Hint{Say: s.tower("airborne"), Why: "Annonce le décollage."}
}

func (s *situation) departure() model.Hint {
	if s.p.IFR.On {
		return model.Hint{Say: "", Why: "Vol aux instruments : suis la route, le contrôle t'appellera."}
	}
	return model.Hint{Say: s.p.Callsign + ", leaving your frequency", Why: "Quand tu quittes la zone du terrain."}
}

func (s *situation) inbound() model.Hint {
	p := s.p
	if pt := s.F.Point(p.Via); pt != nil {
		return model.Hint{Say: s.tower("point " + pt.Name), Why: "À dire en passant " + pt.Name + "."}
	}
	if p.Overhead {
		return model.Hint{Say: s.tower("initial runway " + s.rwy), Why: "À 5 milles, dans l'axe de la piste."}
	}
	if p.Vector || p.IFR.App != "" {
		return model.Hint{Say: "", Why: "Suis les caps donnés."}
	}
	if h, ok := reportHint(p.Last, s.tower, s.rwy); ok {
		return h
	}
	return model.Hint{Say: s.tower(s.where() + ", runway " + s.rwy), Why: "Annonce ta position."}
}

func (s *situation) pattern() model.Hint {
	p := s.p
	if p.IFR.App != "" && !p.IFR.Fix {
		return model.Hint{Say: s.call(station.Approach, "established runway "+s.rwy), Why: "Une fois dans l'axe."}
	}
	if p.Pending == "landing" {
		return model.Hint{Say: "", Why: "Continue l'approche et attends l'autorisation."}
	}
	if h, ok := reportHint(p.Last, s.tower, s.rwy); ok {
		return h
	}
	leg, d := s.o.Leg(s.F, s.rwy)
	switch {
	case leg == "final" && d < config.Circuit.Final:
		return model.Hint{Say: s.tower(fmt.Sprintf("%s final runway %s", phrase.Miles(d), s.rwy)), Why: "Annonce la finale."}
	case leg == "base":
		return model.Hint{Say: s.tower("base, gear down"), Why: "Annonce l'étape de base."}
	case leg == "downwind" || p.Circuits:
		return model.Hint{Say: s.tower("downwind runway " + s.rwy), Why: "Travers de la tour, en vent arrière."}
	}
	return model.Hint{Say: s.tower("final runway " + s.rwy), Why: "Quand tu es en finale."}
}

func (s *situation) cleared() model.Hint {
	return model.Hint{Say: "", Why: "Tu es autorisé. Si l'approche est mauvaise : « " + s.p.Callsign + ", going around »."}
}

func (s *situation) rollout() model.Hint {
	if s.o.OnRunway(s.F) {
		return model.Hint{Say: "", Why: "Dégage la piste par la prochaine sortie."}
	}
	return model.Hint{Say: s.call(station.Ground, "runway vacated"), Why: "Quand la piste est dégagée."}
}
