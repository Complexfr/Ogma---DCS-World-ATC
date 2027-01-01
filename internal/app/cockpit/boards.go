package cockpit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/geo"
)

// Boards writes the kneeboard pages and names the AWACS.
type Boards struct {
	*core.Base

	awacs   string // AWACS callsign in the mission
	awacsAt time.Time
}

func (a *Boards) OnAwacs(m dcs.ExportMsg) {
	if a.Cfg.Source != "dcs" {
		return
	}
	a.awacs, a.awacsAt = desk.AwacsWord(m.Text), time.Now()
	a.SetAwacs()
}

func (a *Boards) SetAwacs() {
	n := a.Cfg.Awacs
	if n == "" && a.Cfg.Source == "dcs" {
		n = a.awacs
	}
	if n == a.E.Awacs {
		return
	}
	a.E.Awacs = n
	if a.Rec != nil {
		a.Rec.Expect(a.E.Words())
	}
}

func (a *Boards) StaleAwacs(now time.Time) {
	if a.awacs != "" && now.Sub(a.awacsAt) > config.Dcs.MissionFresh {
		a.awacs = ""
		a.SetAwacs()
	}
}

// boardFields returns the airfields to draw: the chosen list, otherwise the current airfield.
func (a *Boards) boardFields(arg string) ([]*geo.Airfield, error) {
	if arg == "" {
		return []*geo.Airfield{a.E.F}, nil
	}
	var ids []string
	if json.Unmarshal([]byte(arg), &ids) != nil {
		return nil, errors.New("liste de terrains illisible")
	}
	var l []*geo.Airfield
	for _, id := range ids {
		m, n, _ := strings.Cut(id, "|")
		if f := geo.FieldNamed(m, n); f != nil && !slices.Contains(l, f) {
			l = append(l, f)
		}
	}
	if len(l) == 0 {
		return nil, errors.New("choisis au moins un terrain")
	}
	if len(l) > config.Panel.BoardPages {
		return nil, fmt.Errorf("%d planches au plus en une fois", config.Panel.BoardPages)
	}
	return l, nil
}

// WriteBoards writes one page per airfield in each DCS profile where the link is
// installed, replacing the airfield pages Ogma had put there.
func (a *Boards) WriteBoards(arg string) error {
	var l []*geo.Airfield
	var err error
	a.Under(func() { l, err = a.boardFields(arg) })
	if err != nil {
		return err
	}
	return dcs.WriteBoards(l, slices.DeleteFunc(dcs.DcsProfiles(), func(d string) bool { return !dcs.HookInstalled(d) }))
}

// ClearBoards deletes Ogma's airfield pages in every profile, and the military
// codes page if asked to.
func (a *Boards) ClearBoards(codes bool) error {
	bad := false
	for _, d := range dcs.DcsProfiles() {
		_, err := dcs.RemoveBoards(d, nil)
		bad = bad || err != nil
		if codes {
			if err := os.Remove(dcs.AuthBoardPath(d)); err != nil && !errors.Is(err, os.ErrNotExist) {
				bad = true
			}
		}
	}
	if bad {
		return errors.New("une planche n'a pas pu être supprimée")
	}
	return nil
}
