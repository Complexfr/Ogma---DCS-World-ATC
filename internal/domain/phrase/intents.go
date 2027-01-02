package phrase

import "iter"

// Intent is what Ogma knows of a request of the pilot, besides the sentences that ask for it (the rules
// of nlu) and its answer (the actions of atc).
type Intent struct {
	Ask   string // how ATC names it to have it confirmed, "confirm taxi"; empty: it never asks
	Fixed bool   // keeps its own rules: no sentence of a pilot is learned for it
	Aid   bool   // a language model may propose it, and ATC has it confirmed (docs/adr/0012)
	Where string // OnGround or InAir if it makes no sense elsewhere: never proposed there
	Means string // what it is, for another program, if Ask does not say it
}

// Where a request makes sense.
const (
	OnGround = "ground"
	InAir    = "air"
)

// Intents is the catalogue of the requests made to an airfield or to a control centre. A request is
// added here first: the tests of atc refuse a name that is not in this list, and a request without an
// answer (docs/adr/0009). The stations without an airfield have their own orders, in nlu.OrdersOf.
var Intents = map[string]Intent{
	// Information
	"flightplan": {Ask: "your flight plan", Aid: true},
	"transq":     {Ask: "the transition level", Aid: true},
	"slotq":      {Ask: "a slot", Aid: true},
	"freqq":      {Ask: "a frequency", Aid: true},
	"codeq":      {Ask: "your squawk", Aid: true},
	"radiocheck": {Ask: "radio check", Fixed: true},
	"hello":      {},
	"sayagain":   {Fixed: true, Means: "ATC must repeat its last message"},
	"altq":       {Ask: "the altitude", Aid: true},
	"wind":       {Ask: "you request the wind", Aid: true},
	"altimeter":  {Ask: "you request the altimeter", Aid: true},
	"info":       {Ask: "airfield information", Aid: true},
	"trafficq":   {Ask: "traffic information", Aid: true},
	"sight":      {Ask: "traffic in sight"},
	"nocontact":  {Ask: "negative contact", Aid: true, Where: InAir},
	"navaid":     {Means: "the frequency of a beacon: TACAN, VOR, ILS"},
	"msa":        {Means: "the minimum safe altitude"},
	"heading":    {Ask: "a heading to the field", Aid: true},
	"unable":     {Ask: "unable", Fixed: true},
	"opsdone":    {Ask: "operations complete", Fixed: true},
	"disregard":  {Means: "forget the last request"},

	// On the ground
	"startup":     {Ask: "start-up", Aid: true, Where: OnGround},
	"taxi":        {Ask: "taxi", Aid: true, Where: OnGround},
	"taxiback":    {Ask: "taxi to parking", Aid: true, Where: OnGround},
	"notready":    {Ask: "not ready", Aid: true, Where: OnGround},
	"standby":     {Means: "the pilot asks ATC to wait"},
	"lineup":      {Ask: "to line up", Aid: true, Where: OnGround},
	"ready":       {Ask: "ready for departure", Aid: true, Where: OnGround},
	"takeoff":     {Ask: "takeoff", Aid: true, Where: OnGround},
	"cancel":      {Means: "the pilot stops the takeoff"},
	"shutdown":    {Ask: "shutdown", Aid: true, Where: OnGround},
	"crossrwy":    {Ask: "to cross the runway"},
	"slowed":      {Ask: "speed under control", Aid: true, Where: OnGround},
	"vacated":     {Ask: "runway vacated", Aid: true, Where: OnGround},
	"progressive": {Means: "taxi guidance step by step"},

	// Departure and transit
	"airborne": {Ask: "airborne", Aid: true, Where: InAir},
	"climb":    {Ask: "unrestricted climb", Aid: true},
	"crossing": {Ask: "to cross the zone", Aid: true},
	"position": {Ask: "a position report"},
	"leave":    {Ask: "a frequency change"},
	"follow":   {Ask: "traffic service", Aid: true},
	"fis":      {Ask: "flight information service", Aid: true},
	"orbit":    {Ask: "orbit", Aid: true, Where: InAir},
	"regime":   {Ask: "change of flight rules", Aid: true},
	"divert":   {Ask: "a diversion", Fixed: true},
	"split":    {Ask: "to split the flight"},

	// Arrival and circuit
	"circuits": {Ask: "circuits", Aid: true},
	"inbound":  {Ask: "to land", Aid: true},
	"overhead": {Ask: "overhead break", Aid: true, Where: InAir},
	"vectors":  {Ask: "vectors", Aid: true},
	"sfo":      {Ask: "simulated flameout", Aid: true, Where: InAir},
	"highkey":  {Ask: "high key"},
	"lowkey":   {Ask: "low key"},
	"initial":  {Ask: "initial", Aid: true, Where: InAir},
	"break":    {Ask: "in the break", Aid: true, Where: InAir},
	"downwind": {Ask: "downwind", Aid: true, Where: InAir},
	"base":     {Ask: "base", Aid: true, Where: InAir},
	"final":    {Ask: "on final", Aid: true, Where: InAir},
	"landing":  {Ask: "landing", Aid: true, Where: InAir},
	"goaround": {Ask: "going around", Aid: true, Where: InAir},
	"abortapp": {Ask: "you are cancelling the approach", Aid: true, Where: InAir},

	// Instrument flight
	"ifr":       {Ask: "instrument approach", Aid: true},
	"cancelifr": {Ask: "cancel I F R"},
	"level":     {Ask: "level change", Aid: true},
	"holding":   {Ask: "holding", Aid: true, Where: InAir},

	// Exercises, kinds of departure and approach, route, state of the airfield
	"efato":        {Ask: "a simulated engine failure"},
	"lowcircuit":   {Ask: "a low level circuit", Aid: true},
	"deckland":     {Ask: "simulated carrier landings", Aid: true},
	"rodeo":        {Ask: "successive approaches", Aid: true},
	"work":         {Ask: "to work in the area", Aid: true},
	"navapp":       {Ask: "an approach on a beacon", Aid: true},
	"circling":     {Ask: "a circling approach", Aid: true, Where: InAir},
	"extenddw":     {Ask: "an extended downwind", Aid: true, Where: InAir},
	"steer":        {Ask: "a heading", Aid: true, Where: InAir},
	"deviate":      {Ask: "a deviation", Aid: true, Where: InAir},
	"direct":       {Ask: "a direct route", Aid: true},
	"speed":        {Ask: "a speed change", Aid: true, Where: InAir},
	"eta":          {Ask: "your arrival time", Aid: true},
	"radarend":     {Ask: "the end of the radar service", Aid: true},
	"lowroute":     {Ask: "a low level route", Aid: true},
	"myposition":   {Ask: "your position", Aid: true},
	"colour":       {Ask: "the airfield colour", Aid: true},
	"rwydata":      {Ask: "the runway length", Aid: true},
	"rwycond":      {Ask: "the runway condition", Aid: true},
	"timeq":        {Ask: "a time check", Aid: true},
	"circuitq":     {Ask: "the traffic in the circuit", Aid: true},
	"svfr":         {Ask: "special V F R", Aid: true},
	"depkind":      {Ask: "a departure", Aid: true, Where: OnGround},
	"clrcopy":      {Ask: "your clearance", Aid: true},
	"techstart":    {Ask: "start-up", Aid: true, Where: OnGround},
	"formdep":      {Ask: "a formation departure", Aid: true, Where: OnGround},
	"scramble":     {Ask: "a scramble"},
	"runup":        {Ask: "an engine run-up", Aid: true, Where: OnGround},
	"intersection": {Ask: "an intersection departure", Aid: true, Where: OnGround},
	"emdescent":    {Ask: "an emergency descent"},

	// As real pilots say it
	"altreport":  {Ask: "your altitude report", Aid: true, Where: InAir},
	"souls":      {Ask: "persons on board"},
	"assist":     {Ask: "emergency services"},
	"clearedq":   {Ask: "cleared to land", Aid: true, Where: InAir},
	"vacateq":    {Ask: "to vacate the runway", Aid: true, Where: OnGround},
	"fulllength": {Ask: "full length", Aid: true, Where: OnGround},

	// Emergencies
	"mayday":  {Ask: "mayday", Fixed: true},
	"pan":     {Ask: "pan pan", Fixed: true},
	"fault":   {Ask: "a technical problem", Fixed: true},
	"minfuel": {Ask: "minimum fuel", Fixed: true},

	// Special requests and reports
	"hung":    {Ask: "hung ordnance", Fixed: true},
	"dearmed": {Ask: "dearm complete", Aid: true, Where: OnGround},
	"cable":   {Ask: "arrested landing", Aid: true},
	"bird":    {Ask: "bird activity", Aid: true},
	"pirep":   {Ask: "pilot report", Aid: true},
	"nordo":   {Ask: "no radio", Fixed: true},
	"local":   {Ask: "a local departure or recovery", Fixed: true},

	// Said in plain words
	"myalt":     {Ask: "your altitude", Aid: true, Where: InAir},
	"number":    {Ask: "your number", Aid: true},
	"rwychange": {Ask: "a runway change", Aid: true},
	"rwystate":  {Ask: "the runway state", Aid: true},
	"turnafter": {Ask: "a turn after departure", Aid: true, Where: OnGround},

	// Transponder
	"squawking": {Ask: "squawk", Fixed: true},
	"noxp":      {Means: "the transponder does not work"},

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
