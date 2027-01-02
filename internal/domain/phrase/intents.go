package phrase

import "iter"

// Intent is what Ogma knows of a request of the pilot, besides the sentences that ask for it (the rules
// of nlu) and its answer (the actions of atc).
type Intent struct {
	Ask   string // how ATC names it to have it confirmed, "confirm taxi"; empty: it never asks
	Fixed bool   // keeps its own rules: no sentence of a pilot is learned for it
}

// Intents is the catalogue of the requests made to an airfield or to a control centre. A request is
// added here first: the tests of atc refuse a name that is not in this list, and a request without an
// answer (docs/adr/0009). The stations without an airfield have their own orders, in nlu.OrdersOf.
var Intents = map[string]Intent{
	// Information
	"flightplan": {Ask: "your flight plan"},
	"transq":     {Ask: "the transition level"},
	"slotq":      {Ask: "a slot"},
	"freqq":      {Ask: "a frequency"},
	"codeq":      {Ask: "your squawk"},
	"radiocheck": {Ask: "radio check", Fixed: true},
	"hello":      {},
	"sayagain":   {Fixed: true},
	"altq":       {Ask: "the altitude"},
	"wind":       {Ask: "you request the wind"},
	"altimeter":  {Ask: "you request the altimeter"},
	"info":       {Ask: "airfield information"},
	"trafficq":   {Ask: "traffic information"},
	"sight":      {Ask: "traffic in sight"},
	"nocontact":  {Ask: "negative contact"},
	"navaid":     {},
	"msa":        {},
	"heading":    {Ask: "a heading to the field"},
	"unable":     {Ask: "unable", Fixed: true},
	"opsdone":    {Ask: "operations complete", Fixed: true},
	"disregard":  {},

	// On the ground
	"startup":     {Ask: "start-up"},
	"taxi":        {Ask: "taxi"},
	"taxiback":    {Ask: "taxi to parking"},
	"notready":    {Ask: "not ready"},
	"standby":     {},
	"lineup":      {Ask: "to line up"},
	"ready":       {Ask: "ready for departure"},
	"takeoff":     {Ask: "takeoff"},
	"cancel":      {},
	"shutdown":    {Ask: "shutdown"},
	"crossrwy":    {},
	"slowed":      {Ask: "speed under control"},
	"vacated":     {Ask: "runway vacated"},
	"progressive": {},

	// Departure and transit
	"airborne": {Ask: "airborne"},
	"climb":    {Ask: "unrestricted climb"},
	"crossing": {Ask: "to cross the zone"},
	"position": {},
	"leave":    {Ask: "a frequency change"},
	"follow":   {Ask: "traffic service"},
	"fis":      {Ask: "flight information service"},
	"orbit":    {Ask: "orbit"},
	"regime":   {Ask: "change of flight rules"},
	"divert":   {Ask: "a diversion", Fixed: true},
	"split":    {Ask: "to split the flight"},

	// Arrival and circuit
	"circuits": {Ask: "circuits"},
	"inbound":  {Ask: "to land"},
	"overhead": {Ask: "overhead break"},
	"vectors":  {Ask: "vectors"},
	"sfo":      {Ask: "simulated flameout"},
	"highkey":  {},
	"lowkey":   {},
	"initial":  {Ask: "initial"},
	"break":    {Ask: "in the break"},
	"downwind": {Ask: "downwind"},
	"base":     {Ask: "base"},
	"final":    {Ask: "on final"},
	"landing":  {Ask: "landing"},
	"goaround": {Ask: "going around"},
	"abortapp": {Ask: "you are cancelling the approach"},

	// Instrument flight
	"ifr":       {Ask: "instrument approach"},
	"cancelifr": {Ask: "cancel I F R"},
	"level":     {Ask: "level change"},
	"holding":   {Ask: "holding"},

	// Exercises, kinds of departure and approach, route, state of the airfield
	"efato":        {Ask: "a simulated engine failure"},
	"lowcircuit":   {Ask: "a low level circuit"},
	"deckland":     {Ask: "simulated carrier landings"},
	"rodeo":        {Ask: "successive approaches"},
	"work":         {Ask: "to work in the area"},
	"navapp":       {Ask: "an approach on a beacon"},
	"circling":     {Ask: "a circling approach"},
	"extenddw":     {Ask: "an extended downwind"},
	"steer":        {Ask: "a heading"},
	"deviate":      {Ask: "a deviation"},
	"direct":       {Ask: "a direct route"},
	"speed":        {Ask: "a speed change"},
	"eta":          {Ask: "your arrival time"},
	"radarend":     {Ask: "the end of the radar service"},
	"lowroute":     {Ask: "a low level route"},
	"myposition":   {Ask: "your position"},
	"colour":       {Ask: "the airfield colour"},
	"rwydata":      {Ask: "the runway length"},
	"rwycond":      {Ask: "the runway condition"},
	"timeq":        {Ask: "a time check"},
	"circuitq":     {Ask: "the traffic in the circuit"},
	"svfr":         {Ask: "special V F R"},
	"depkind":      {Ask: "a departure"},
	"clrcopy":      {Ask: "your clearance"},
	"techstart":    {Ask: "start-up"},
	"formdep":      {Ask: "a formation departure"},
	"scramble":     {Ask: "a scramble"},
	"runup":        {Ask: "an engine run-up"},
	"intersection": {Ask: "an intersection departure"},
	"emdescent":    {Ask: "an emergency descent"},

	// As real pilots say it
	"altreport":  {Ask: "your altitude report"},
	"souls":      {Ask: "persons on board"},
	"assist":     {Ask: "emergency services"},
	"clearedq":   {Ask: "cleared to land"},
	"vacateq":    {Ask: "to vacate the runway"},
	"fulllength": {Ask: "full length"},

	// Emergencies
	"mayday":  {Ask: "mayday", Fixed: true},
	"pan":     {Ask: "pan pan", Fixed: true},
	"fault":   {Ask: "a technical problem", Fixed: true},
	"minfuel": {Ask: "minimum fuel", Fixed: true},

	// Special requests and reports
	"hung":    {Ask: "hung ordnance", Fixed: true},
	"dearmed": {Ask: "dearm complete"},
	"cable":   {Ask: "arrested landing"},
	"bird":    {Ask: "bird activity"},
	"pirep":   {Ask: "pilot report"},
	"nordo":   {Ask: "no radio", Fixed: true},
	"local":   {Ask: "a local departure or recovery", Fixed: true},

	// Said in plain words
	"myalt":     {Ask: "your altitude"},
	"number":    {Ask: "your number"},
	"rwychange": {Ask: "a runway change"},
	"rwystate":  {Ask: "the runway state"},
	"turnafter": {Ask: "a turn after departure"},

	// Transponder
	"squawking": {Ask: "squawk", Fixed: true},
	"noxp":      {},

	// Answers to ATC
	"affirm":   {Fixed: true},
	"negative": {Fixed: true},
	"ack":      {Fixed: true},
}

// Asked gives the requests ATC may ask to confirm, and how it names them.
func Asked() iter.Seq2[string, string] {
	return func(yield func(in, ask string) bool) {
		for in, x := range Intents {
			if x.Ask != "" && !yield(in, x.Ask) {
				return
			}
		}
	}
}
