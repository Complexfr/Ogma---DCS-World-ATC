package main

import (
	"fmt"
	"math"
	"math/rand"
	"slices"
)

// Zone is a country of a theatre: its en-route agencies and its practices.
type Zone struct {
	Map, Name string
	Civ, Mil  string // radio callsigns of the civil and military controls
	OAT       bool   // the country uses the terms OAT and GAT
	VFRMax    int    // visual flight ceiling, in feet
	Codes     string // transponder usage: "", "us", "georgia", "germany"
	Old       bool   // era without en-route control or transponder
	Fields    []string
	East      float64 // airfields east of this longitude, in addition to Fields
	TA, TL    int     // published altitude (feet) and transition level, 0 otherwise
	FreqC     []float64
	FreqM     []float64
}

var takenFreqs = func() map[string][]float64 {
	m := map[string][]float64{}
	for _, f := range fields {
		for _, svc := range []string{svcTower, svcGround, svcApproach} {
			m[f.Map] = append(m[f.Map], f.Freqs(svc)...)
		}
	}
	return m
}()

// pickFreq picks a free frequency of the theatre, away from the others.
func pickFreq(m string, from float64) float64 {
	for v := from; ; v += 0.35 {
		v = math.Round(v*1000) / 1000
		if !slices.ContainsFunc(takenFreqs[m], func(x float64) bool { return math.Abs(x-v) < 0.1 }) {
			takenFreqs[m] = append(takenFreqs[m], v)
			return v
		}
	}
}

// Civil callsigns: the countries' aeronautical publications. Military: Nellis
// Control and Kingpin are real; elsewhere, nothing is published and the name is
// neutral. The last zone of a theatre takes the airfields the others do not have.
var zones = func() []*Zone {
	l := []*Zone{
		{Map: "Caucase", Name: "Georgia", TA: 7000, TL: 90, Civ: "Tbilisi Radar", Codes: "georgia", Fields: []string{"Batumi", "Kobuleti", "Kutaisi", "Senaki", "Soganlug", "Tbilisi", "Vaziani", "Sukhumi", "Gudauta"}},
		{Map: "Caucase", Name: "Russia", Civ: "Rostov Control"},
		{Map: "Allemagne", Name: "East Germany", Civ: "East Germany Control", Fields: []string{"Haina", "Bindersleben", "Hasselfelde"}, East: 11.25},
		{Map: "Allemagne", Name: "Germany", TA: 5000, Civ: "Rhein Radar", OAT: true, Codes: "germany"},
		{Map: "Kola", Name: "Norway", TA: 7000, Civ: "Polaris Control", OAT: true, Fields: []string{"Andoya", "Bardufoss", "Banak", "Kirkenes"}},
		{Map: "Kola", Name: "Sweden", Civ: "Sweden Control", OAT: true, Fields: []string{"Kalixfors", "Jokkmokk", "Kallax", "Kiruna", "Vidsel"}},
		{Map: "Kola", Name: "Finland", TA: 5000, Civ: "Helsinki Control", Fields: []string{"Enontekio", "Hosio", "Ivalo", "Kemi Tornio", "Kittila", "Kuusamo", "Rovaniemi", "Sodankyla", "Vuojarvi"}},
		{Map: "Kola", Name: "Russia", Civ: "Murmansk Control"},
		{Map: "Golfe Persique", Name: "Iran", Civ: "Tehran Control", Fields: []string{"Bandar Abbas", "Kish", "Shiraz", "Bandar Lengeh", "Bandar e Jask", "Havadarya", "Jiroft", "Kerman", "Lar", "Lavan Island", "Qeshm Island", "Tunb Island", "Tunb Kochak"}},
		{Map: "Golfe Persique", Name: "Oman", TA: 13000, TL: 150, Civ: "Muscat Control", Fields: []string{"Khasab"}},
		{Map: "Golfe Persique", Name: "Emirates", TA: 13000, TL: 150, Civ: "Emirates Control"},
		{Map: "Afghanistan", Name: "Afghanistan", Civ: "Kabul Control"},
		{Map: "Irak", Name: "Iraq", Civ: "Baghdad Control", Mil: "Kingpin"},
		{Map: "Syrie", Name: "Turkey", Civ: "Ankara Control", Fields: []string{"Adana Sakirpasa", "Gaziantep", "Gazipasa", "Incirlik", "Sanliurfa"}},
		{Map: "Syrie", Name: "Cyprus", Civ: "Nicosia Control", Fields: []string{"Akrotiri", "Gecitkale", "Kingsfield", "Lakatamia", "Larnaca", "Paphos", "Pinarbashi"}},
		{Map: "Syrie", Name: "Israel", Civ: "Tel Aviv Control", OAT: true, Fields: []string{"Ben Gurion", "Hatzor", "Ramat David", "Rosh Pina", "Tel Nof", "Eyn Shemer", "Haifa", "Herzliya", "Megiddo"}},
		{Map: "Syrie", Name: "Jordan", Civ: "Amman Control", Fields: []string{"Muwaffaq Salti", "King Abdullah II", "King Hussein Air College", "Marka", "Prince Hassan", "Ruwayshid"}},
		{Map: "Syrie", Name: "Lebanon", Civ: "Beirut Control", Fields: []string{"Beirut Rafic Hariri", "Rayak", "Wujah Al Hajar"}},
		{Map: "Syrie", Name: "Iraq", Civ: "Baghdad Control", Mil: "Kingpin", Fields: []string{"H3 Northwest", "H3 Southwest"}},
		{Map: "Syrie", Name: "Syria", Civ: "Damascus Control"},
		{Map: "Sinaï", Name: "Israel", Civ: "Tel Aviv Control", OAT: true, Fields: []string{"Hatzerim", "Hatzor", "Nevatim", "Ovda", "Ramat David", "Ramon", "Tel Nof", "Ein Shamer", "Kedem", "Megiddo"}},
		{Map: "Sinaï", Name: "Jordan", Civ: "Amman Control", Fields: []string{"King Feisal"}},
		{Map: "Sinaï", Name: "Syria", Civ: "Damascus Control", Fields: []string{"Damascus", "Khalkhalah", "Mezzeh"}},
		{Map: "Sinaï", Name: "Lebanon", Civ: "Beirut Control", Fields: []string{"Rafic Hariri"}},
		{Map: "Sinaï", Name: "Saudi Arabia", Civ: "Jeddah Control", Fields: []string{"Tabuk"}},
		{Map: "Sinaï", Name: "Egypt", Civ: "Cairo Control"},
		{Map: "Atlantique Sud", Name: "Falklands", Civ: "Island Radar", OAT: true, Fields: []string{"Mount Pleasant", "Goose Green", "Port Stanley", "San Carlos FOB"}},
		{Map: "Atlantique Sud", Name: "Chile", Civ: "Punta Arenas Control", Fields: []string{"Punta Arenas", "Almirante Schroeders", "O'Higgins", "Pampa Guanaco", "Puerto Natales", "Puerto Williams"}},
		{Map: "Atlantique Sud", Name: "Argentina", Civ: "Comodoro Control"},
		{Map: "Nevada", Name: "Nevada", TA: 18000, Civ: "Los Angeles Center", Mil: "Nellis Control", Codes: "us", VFRMax: 17500},
		{Map: "Normandie", Name: "Normandy", Old: true},
		{Map: "La Manche", Name: "Channel", Old: true},
	}
	for _, z := range l {
		if z.Mil == "" {
			z.Mil = z.Name + " Military"
		}
		if z.VFRMax == 0 {
			z.VFRMax = 20000 // ICAO ceiling
			if z.OAT || z.Name == "Finland" || z.Name == "Cyprus" {
				z.VFRMax = 19500
			}
		}
		if !z.Old {
			z.FreqC = []float64{pickFreq(z.Map, 125.05), pickFreq(z.Map, 275.05)}
			z.FreqM = []float64{pickFreq(z.Map, 139.05), pickFreq(z.Map, 341.05)}
		}
	}
	return l
}()

var zoneOf = func() map[*Airfield]*Zone {
	m := map[*Airfield]*Zone{}
	for _, f := range fields {
		var last *Zone
		for _, z := range zones {
			if z.Map != f.Map {
				continue
			}
			last = z
			if slices.Contains(z.Fields, f.Name) || z.East > 0 && f.Lon > z.East {
				break
			}
		}
		for _, s := range f.Strips {
			m[s] = last
		}
	}
	return m
}()

func (z *Zone) freqs(svc string) []float64 {
	if svc == svcMilitary {
		return z.FreqM
	}
	return z.FreqC
}

func (z *Zone) station(svc string) string {
	if svc == svcMilitary {
		return z.Mil
	}
	return z.Civ
}

// zone is that of the agency in contact, otherwise that of the nearest airfield.
func (e *Engine) zone(p *Pilot) *Zone {
	if p != nil && p.Zone != nil && p.Zone.Map == e.F.Map && (routeSvc(p.Svc) || routeSvc(p.sent)) {
		return p.Zone
	}
	return zoneOf[e.F]
}

// station names the position talking to the pilot.
func (e *Engine) station(p *Pilot, svc string) string {
	if sideSvc(svc) {
		return e.sideName(svc)
	}
	if routeSvc(svc) {
		return e.zone(p).station(svc)
	}
	return e.F.Name + " " + svcNames[svc]
}

// regimeText says the flight rules the way the country says them.
func (z *Zone) regimeText(reg, rule string) string {
	n := map[string]string{"V": "V F R", "I": "I F R", "T": "tactical"}[rule]
	switch {
	case z.Codes == "us" && rule == "T":
		return "cleared to operate in the range, military assumes responsibility for separation"
	case z.Codes == "us":
		return n
	case z.OAT && reg == regCAM:
		return "operational air traffic " + n
	case z.OAT:
		return "general air traffic " + n
	case reg == regCAM:
		return "military " + n
	}
	return "civil " + n
}

// vfrCode is the common code for visual flight.
func (z *Zone) vfrCode(altFt float64) string {
	switch z.Codes {
	case "us":
		return "1200"
	case "georgia":
		return fmt.Sprintf("00%d%d", 6+rand.Intn(2), rand.Intn(8))
	case "germany": // in force until 2007
		if altFt < 5000 {
			return "0021"
		}
		return "0022"
	}
	return "7000"
}

func (e *Engine) heardName(h Heard) string {
	if sideSvc(h.Svc) {
		return e.sideName(h.Svc)
	}
	if h.Zone != nil {
		return h.Zone.station(h.Svc)
	}
	return h.F.Name + " " + svcNames[h.Svc]
}

func svcFreq(e *Engine, p *Pilot) string {
	if sideSvc(p.Svc) {
		return mhz(sideFreqs[e.F.Map][p.Svc][:1])
	}
	if routeSvc(p.Svc) {
		return mhz(e.zone(p).freqs(p.Svc)[:1])
	}
	return e.F.FreqText(p.Svc)
}

func routeInfo(f *Airfield) string {
	z := zoneOf[f]
	if z.Old {
		return ""
	}
	return fmt.Sprintf(" En route : %s %s, %s %s.", z.Civ, mhz(z.FreqC[:1]), z.Mil, mhz(z.FreqM[:1]))
}
