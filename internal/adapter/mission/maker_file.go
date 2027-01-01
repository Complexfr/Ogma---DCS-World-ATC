package mission

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"ogma/internal/domain/aircraft"
)

func Make(q Ask, tr func(string) string) (file []byte, brief string, notes []string, err error) {
	k := &mizMaker{q: q, t: MizAll(), tr: tr, air: map[string]tl{}, copter: map[string]tl{}, ships: map[string]tl{}, cars: map[string]tl{}, used: map[int]map[int]bool{}}
	if err = k.check(); err != nil {
		return
	}
	day, clock, err := k.when()
	if err != nil {
		return
	}
	weather, err := k.fill()
	if err != nil {
		return nil, "", nil, err
	}
	brief = k.briefing()
	name := k.q.Name
	if strings.TrimSpace(name) == "" {
		name = k.q.From + " " + k.q.Plane
	}
	mis := k.missionTable(day, clock, weather)
	dict := tb{"DictKey_descriptionText_1": brief, "DictKey_descriptionBlueTask_3": "", "DictKey_descriptionRedTask_2": "", "DictKey_descriptionNeutralsTask_4": "", "DictKey_sortie_5": name}
	if k.script != "" {
		addScript(mis, k.script)
	}
	file, err = zipped([][2]string{{"mission", luaFile("mission", mis)}, {"options", luaFile("options", gameOptions())}, {"warehouses", luaFile("warehouses", k.warehouses())},
		{"theatre", k.m.Theatre}, {"l10n/DEFAULT/dictionary", luaFile("dictionary", dict)}, {"l10n/DEFAULT/mapResource", luaFile("mapResource", tb{})}})
	if err != nil {
		return nil, "", nil, err
	}
	return file, brief, k.notes, nil
}

// when reads the date and the time of the mission.
func (k *mizMaker) when() (day, clock time.Time, err error) {
	day, e1 := time.Parse("2006-01-02", k.q.Date)
	clock, e2 := time.Parse("15:04", k.q.Time)
	if e1 != nil || e2 != nil || day.Year() < 1930 || day.Year() > 2060 {
		err = errors.New(k.tr("Date ou heure illisible."))
	}
	return
}

// fill places everything in the mission, writes the briefing lines and returns the weather.
func (k *mizMaker) fill() (weather tb, err error) {
	q := &k.q
	if q.Foes > 0 && q.FoeAz < 0 {
		q.FoeAz = k.open(k.f.Lat, k.f.Lon, q.FoeDist)
	}
	k.tankMhz = 133
	if !slices.ContainsFunc(k.seats, func(p *mizPlane) bool { return !p.uhf() }) {
		k.tankMhz = 253 // every player has a UHF radio
	}
	k.sayStart()
	k.brief = append(k.brief, [2]string{"", ""})
	if weather, err = k.weather(); err != nil {
		return
	}
	k.brief = append(k.brief, [2]string{"", ""})
	if err = k.carrier(); err != nil {
		return
	}
	k.support()
	k.foes()
	k.areas()
	// Players choose their parking spot before the AI traffic.
	held := k.brief
	k.brief = nil
	if err = k.players(); err != nil {
		return
	}
	last := k.brief
	k.brief = held
	if q.Flow {
		k.flow()
	} else {
		k.traffic()
	}
	k.brief = append(k.brief, last...)
	return
}

func (k *mizMaker) sayStart() {
	q := &k.q
	starts := map[string]string{"froid": "Parking, moteurs éteints", "chaud": "Parking, moteurs en marche", "piste": "Aligné sur la piste", "vol": "Déjà en vol", "bateau": "Pont du porte-avions"}
	if q.Host {
		k.say("Joueurs", strconv.Itoa(q.Seats))
	} else {
		k.say("Avion", fmt.Sprintf("%s, %s %d-1", aircraft.Of(q.Plane).Name, mizCalls[q.Call-1], q.CallN))
	}
	k.say("Aérodrome de départ", q.From)
	k.say("Aérodrome d'arrivée", q.To)
	k.say("Position de départ", k.tr(starts[q.Start]))
}

// briefing joins the lines of the briefing.
func (k *mizMaker) briefing() string {
	var b strings.Builder
	b.WriteString(k.tr("Mission créée par Ogma.") + "\n\n")
	for _, l := range k.brief {
		if l[0] == "" && l[1] == "" {
			b.WriteString("\n")
		} else {
			b.WriteString(l[0] + " : " + l[1] + "\n")
		}
	}
	b.WriteString("\n" + k.tr("L'avion part sans armement : demande-le à l'équipe au sol."))
	return b.String()
}

// coalitions lists the countries of each side. The others are neutral.
func coalitions() tb {
	coal, all := tb{}, map[int]bool{}
	for s, l := range mizSides {
		var v tl
		for _, c := range l {
			v, all[c] = append(v, c), true
		}
		coal[s] = v
	}
	var neu tl
	for c := range 93 {
		if !all[c] && c != 14 {
			neu = append(neu, c)
		}
	}
	coal["neutrals"] = neu
	return coal
}

// sides writes the groups of each side.
func (k *mizMaker) sides() tb {
	sides := tb{}
	for _, s := range []string{"blue", "red", "neutrals"} {
		o := tb{"bullseye": tb{"x": k.g.X, "y": k.g.Y}, "nav_points": tb{}, "name": s, "country": tb{}}
		if s != "neutrals" {
			c := tb{"id": map[string]int{"blue": 80, "red": 81}[s], "name": map[string]string{"blue": "CJTF Blue", "red": "CJTF Red"}[s]}
			for n, l := range map[string]map[string]tl{"plane": k.air, "helicopter": k.copter, "ship": k.ships, "vehicle": k.cars} {
				if len(l[s]) > 0 {
					c[n] = tb{"group": l[s]}
				}
			}
			o["country"] = tl{c}
		}
		sides[s] = o
	}
	return sides
}

// missionTable writes the main file of the mission.
func (k *mizMaker) missionTable(day, clock time.Time, weather tb) tb {
	if k.zones == nil {
		k.zones = tl{}
	}
	empty := func() tb { return tb{"conditions": tb{}, "actions": tb{}, "func": tb{}} }
	roles, pass := tb{}, tb{}
	for _, r := range []string{"artillery_commander", "instructor", "observer", "forward_observer"} {
		roles[r], pass[r] = tb{"neutrals": 0, "blue": 0, "red": 0}, tb{}
	}
	return tb{"version": 23, "theatre": k.m.Theatre, "currentKey": k.unit + 100, "maxDictId": 5, "requiredModules": tb{}, "goals": tb{}, "failures": tb{}, "forcedOptions": tb{},
		"date":          tb{"Year": day.Year(), "Month": int(day.Month()), "Day": day.Day()},
		"start_time":    clock.Hour()*3600 + clock.Minute()*60,
		"groundControl": tb{"isPilotControlVehicles": false, "roles": roles, "passwords": pass},
		"trig":          tb{"actions": tb{}, "events": tb{}, "custom": tb{}, "func": tb{}, "flag": tb{}, "conditions": tb{}, "customStartup": tb{}, "funcStartup": tb{}},
		"trigrules":     tb{}, "result": tb{"total": 0, "offline": empty(), "blue": empty(), "red": empty()},
		"pictureFileNameN": tb{}, "pictureFileNameR": tb{}, "pictureFileNameB": tb{}, "pictureFileNameServer": tb{},
		"descriptionText": "DictKey_descriptionText_1", "descriptionBlueTask": "DictKey_descriptionBlueTask_3", "descriptionRedTask": "DictKey_descriptionRedTask_2",
		"descriptionNeutralsTask": "DictKey_descriptionNeutralsTask_4", "sortie": "DictKey_sortie_5",
		"weather": weather, "triggers": tb{"zones": k.zones}, "map": tb{"centerX": k.g.X, "centerY": k.g.Y, "zoom": 200000}, "coalitions": coalitions(), "coalition": k.sides()}
}

// addScript runs a Lua script at the start of the mission. Since version 19 of the format, the editor of DCS
// keeps the text of a script in the mission, not in the dictionary: it took a key for the script itself.
func addScript(mis tb, script string) {
	var call strings.Builder
	luaDump(&call, script, "")
	trig := mis["trig"].(tb)
	trig["actions"] = tl{"a_do_script(" + call.String() + ");"}
	trig["conditions"] = tl{"return(true)"}
	trig["flag"] = tl{true}
	trig["funcStartup"] = tl{"if mission.trig.conditions[1]() then mission.trig.actions[1]() end"}
	mis["trigrules"] = tl{tb{"actions": tl{tb{"text": script, "predicate": "a_do_script"}}, "comment": "Ogma", "eventlist": "", "predicate": "triggerStart", "rules": tb{}, "colorItem": "0xffffffff"}}
}

// warehouses fills the stocks of every airfield and of the ship.
func (k *mizMaker) warehouses() tb {
	stock := func() tb {
		full := func() tb { return tb{"InitFuel": 100} }
		c := map[string]string{"blue": "BLUE", "red": "RED"}[k.q.Side]
		return tb{"allowHotStart": true, "unlimitedMunitions": true, "unlimitedAircrafts": true, "unlimitedFuel": true, "methanol_mixture": full(), "diesel": full(), "jet_fuel": full(), "gasoline": full(),
			"OperatingLevel_Air": 10, "OperatingLevel_Eqp": 10, "OperatingLevel_Fuel": 10, "speed": 16.666666, "periodicity": 30, "dynamicSpawn": k.q.Dyn, "dynamicCargo": true,
			"suppliers": tb{}, "aircrafts": tb{}, "weapons": tb{}, "coalition": c, "size": 100}
	}
	ports, ware := map[int]any{}, map[int]any{}
	for _, id := range k.m.IDs {
		ports[id] = stock()
	}
	if k.boat != 0 {
		ware[k.boat] = stock()
	}
	return tb{"airports": ports, "warehouses": ware}
}

// gameOptions are the realism options of the mission.
func gameOptions() tb {
	return tb{"playerName": "Player", "miscellaneous": tb{}, "difficulty": tb{"geffect": "realistic", "padlock": false, "easyCommunication": false, "map": true, "miniHUD": false, "birds": 0,
		"optionsView": "optview_all", "permitCrash": false, "immortal": false, "easyFlight": false, "radio": false, "userMarks": true, "externalViews": true, "fuel": false, "weapons": false,
		"setGlobal": true, "labels": 0, "units": "imperial", "iconsTheme": "nato", "avionicsLanguage": "native", "wakeTurbulence": true}}
}

// zipped packs files, given by name and content.
func zipped(files [][2]string) ([]byte, error) {
	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	for _, f := range files {
		h, err := zw.Create(f[0])
		if err == nil {
			_, err = io.WriteString(h, f[1])
		}
		if err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return z.Bytes(), nil
}
