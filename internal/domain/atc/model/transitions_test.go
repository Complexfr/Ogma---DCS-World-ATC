package model_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/testkit"
)

// What a change of airfield does to each field of the pilot. A new field goes in one of these lists,
// and in Pilot.ChangeField if it stays.
var (
	// True of the aircraft and of its flight, whoever it talks to.
	stays = strings.Fields(`ID Callsign Names Crew Flight Svc Told Msgs Aired AiredAt UrgentAt Hung IFR Reg Rule Code CodeBy CodeV M1 M4
		NoMode XP Zone NewZone Next Home Served Aside Border ZoneAt Entered`)
	// The conversation under way: it goes on with an en-route controller.
	staysEnRoute = strings.Fields(`Phase Greeted Contacted Sent Want Confirm Wrong Last LastKind LastAt Recent Replied LastBy`)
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
		first := &model.Pilot{Phase: model.PhNew, Kind: "stop", Visual: map[string]time.Time{}, Mates: map[string]time.Time{}}
		is, was, blank := reflect.ValueOf(p).Elem(), reflect.ValueOf(&old).Elem(), reflect.ValueOf(first).Elem()
		for i, n := range all {
			want := testkit.Field(blank, i) // as at the first call
			if slices.Contains(stays, n) || enRoute && slices.Contains(staysEnRoute, n) {
				want = testkit.Field(was, i)
			}
			if a, b := testkit.Field(is, i).Interface(), want.Interface(); !reflect.DeepEqual(a, b) {
				t.Errorf("en route %v: %s is %v, want %v", enRoute, n, a, b)
			}
		}
	}
}

// Another runway: only the route on the ground goes, and the runway if it is not there.
func TestChangeStrip(t *testing.T) {
	for _, c := range []struct {
		rwy, want string
		vector    bool
	}{{"13", "13", true}, {"09", "", false}} {
		p := &model.Pilot{}
		testkit.Fill(p)
		p.Rwy = c.rwy
		want := *p
		want.Hold, want.Cross, want.Rwy, want.Vector = nil, nil, c.want, c.vector
		if p.ChangeStrip(geo.Batumi); !reflect.DeepEqual(*p, want) {
			t.Errorf("runway %s: %+v, want %+v", c.rwy, *p, want)
		}
	}
}
