package model_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/testkit"
)

// What a change of airfield does to each field of the pilot. A new field goes in one of these lists,
// and in Pilot.ChangeField if it stays.
var (
	// True of the aircraft and of its flight, whoever it talks to.
	stays = strings.Fields(`ID Callsign Names Crew Flight Svc Told UrgentAt Hung IFR Reg Rule Code CodeBy CodeV M1 M4
		NoMode XP Zone NewZone Next Home Served Aside Border ZoneAt Entered`)
	// The conversation under way: it goes on with an en-route controller.
	staysEnRoute = strings.Fields(`Phase Greeted Contacted Sent Want Confirm Wrong Last LastKind LastAt Recent`)
	// The traffic pattern, the runway, the route on the ground, the last words: for the former airfield only.
	forgotten = strings.Fields(`GaAt Rwy Kind Circuits Slot Overhead Split Tank TankAt TankNear Pending Extend Vector
		Alert Ranged SpotAt Cable Nordo NordoAir NordoOut Signal Pad Via ViaAt Local Exit ClearAt Std Rush Said
		LastRwy Misses TalkAt Unclear Taught VecAt VecHdg VecAlt VecStage Visual Mates Gone Adv Touched Hold
		HoldRwy Cross Crossed WrongAt CrossSide CrossOn Emerg Stand StrayAt Landed From New codes Pre CircleTo
		Alerted Svfr Fix FixBad FixAt Hail`)
)

// Every field of the pilot has its place in one list, and ChangeField does what the lists say.
func TestChangeField(t *testing.T) {
	var all []string
	for f := range reflect.TypeFor[model.Pilot]().Fields() {
		all = append(all, f.Name)
	}
	lists := slices.Concat(stays, staysEnRoute, forgotten)
	for _, n := range all {
		if c := strings.Count(" "+strings.Join(lists, " ")+" ", " "+n+" "); c != 1 {
			t.Errorf("%s is in %d lists: say what a change of airfield does to it", n, c)
		}
	}
	if len(lists) != len(all) {
		t.Errorf("%d names in the lists for %d fields", len(lists), len(all))
	}
	for _, enRoute := range []bool{false, true} {
		p, old := &model.Pilot{}, model.Pilot{}
		testkit.Fill(p)
		old = *p
		p.ChangeField(enRoute)
		is, was := reflect.ValueOf(p).Elem(), reflect.ValueOf(&old).Elem()
		for i, n := range all {
			a, b := testkit.Field(is, i).Interface(), testkit.Field(was, i).Interface()
			keep := slices.Contains(stays, n) || enRoute && slices.Contains(staysEnRoute, n)
			if same := reflect.DeepEqual(a, b); same != keep {
				t.Errorf("en route %v: %s was %v, is %v", enRoute, n, b, a)
			}
		}
	}
}
