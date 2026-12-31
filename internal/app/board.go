package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/geo"
)

// boardFields returns the airfields to draw: the chosen list, otherwise the current airfield.
func (a *App) boardFields(arg string) ([]*geo.Airfield, error) {
	if arg == "" {
		return []*geo.Airfield{a.e.F}, nil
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
	if len(l) > dcs.BoardMax {
		return nil, fmt.Errorf("%d planches au plus en une fois", dcs.BoardMax)
	}
	return l, nil
}

// WriteBoards writes one page per airfield in each DCS profile where the link is
// installed, replacing the airfield pages Ogma had put there.
func (a *App) writeBoards(arg string) error {
	var l []*geo.Airfield
	var err error
	a.under(func() { l, err = a.boardFields(arg) })
	if err != nil {
		return err
	}
	return dcs.WriteBoards(l, slices.DeleteFunc(dcs.DcsProfiles(), func(d string) bool { return !dcs.HookInstalled(d) }))
}

// clearBoards deletes Ogma's airfield pages in every profile, and the military
// codes page if asked to.
func (a *App) clearBoards(codes bool) error {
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
