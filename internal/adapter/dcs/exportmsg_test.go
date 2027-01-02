package dcs

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"ogma/internal/testkit"
)

// One message of each sort, as the scripts send it.
var messages = []struct {
	script, raw string
	want        Kind
}{
	{"OgmaExport.lua", `{"k":"o","id":"1","type":"F-15C","pilot":"Bob","lat":42.0,"lon":41.0,"alt":900.0,"agl":10.0,"mmhg":760.00,"side":"Allies","tod":30,"v":9}`, KindOwn},
	{"OgmaExport.lua", `{"k":"s","own":false}`, KindDenied},
	{"OgmaExport.lua", `{"k":"e","own":true,"obj":true}`, KindRights},
	{"OgmaExport.lua", `{"k":"w","ok":true,"l":[["1","F-15C","Bob",42.0,41.0,900.0,"Allies",1,90.0,1]]}`, KindWorld},
	{"OgmaExport.lua", `{"k":"w","ok":false,"l":[]}`, KindWorld},
	{"OgmaExport.lua", `{"k":"b","l":[["1","AIM_120C","",42.0,41.0,900.0]]}`, KindWeapons},
	{"OgmaExport.lua", `{"k":"b","l":[]}`, KindWeapons},
	{"OgmaExport.lua", `{"k":"g","l":[]}`, KindTargets},
	{"OgmaHook.lua", `{"k":"x","text":"ok"}`, KindOrders},
	{"OgmaHook.lua", `{"k":"m","dyn":true}`, KindWeather},
	{"OgmaHook.lua", `{"k":"y","who":["Bob"]}`, KindCrew},
	{"OgmaHook.lua", `{"k":"p","type":"F-15C","own":true,"ch":[],"av":[]}`, KindPresets},
	{"OgmaHook.lua", `{"k":"a","text":"Magic"}`, KindAwacs},
	{"OgmaHook.lua", `{"k":"e","mp":true,"host":false}`, KindRights},
	{"OgmaHook.lua", `{"k":"t","text":"Caucasus"}`, KindTheatre},
	{"OgmaHook.lua", `{"k":"z","n":0,"end":true}`, KindArea},
	{"OgmaHook.lua", `{"k":"h","v":1,"ok":true}`, KindOverlay},
	{"OgmaHook.lua", `{"k":"c","own":true,"id":"1","pilot":"Bob","text":"ready"}`, KindChat},
	{"OgmaPanel.lua", `{"k":"w","ok":true}`, KindWindow},
	{"OgmaPanel.lua", `{"k":"b","id":"say","text":"affirm"}`, KindClick},
	{"OgmaPanel.lua", `{"k":"q","x":10,"y":20}`, KindMoved},
	{"", `{"k":"world","ok":true,"l":[]}`, KindUnknown}, // names of Ogma, not letters
	{"", `{"k":"weapons","l":[]}`, KindUnknown},
	{"", `{"k":"future"}`, KindUnknown},
	{"", `{}`, KindUnknown},
}

func TestMessageKind(t *testing.T) {
	for _, c := range messages {
		var m ExportMsg
		if err := json.Unmarshal([]byte(c.raw), &m); err != nil {
			t.Errorf("%s: %v", c.raw, err)
		} else if k := m.Kind(); k != c.want {
			t.Errorf("%s %s: kind %q, want %q", c.script, c.raw, k, c.want)
		}
	}
}

// A message added to a script needs its kind, and an example above. Its letter is used by no other script:
// the two that are have a list to tell them apart, or mean the same.
func TestScriptMessages(t *testing.T) {
	letter := regexp.MustCompile(`"k"\s*:\s*"(\w+)"`)
	known, by := map[string]bool{}, map[string]string{}
	for _, c := range messages {
		if c.script != "" {
			known[c.script+letter.FindStringSubmatch(c.raw)[1]] = true
		}
	}
	for _, name := range []string{"OgmaExport.lua", "OgmaHook.lua", "OgmaPanel.lua"} {
		b, err := os.ReadFile(testkit.Path("assets/" + name))
		if err != nil {
			t.Fatal(err)
		}
		sent := letter.FindAllSubmatch(b, -1)
		if len(sent) == 0 {
			t.Errorf("%s: no message found", name)
		}
		for _, m := range sent {
			if !known[name+string(m[1])] {
				t.Errorf("%s sends %q: no example of it here", name, m[1])
			}
			k := string(m[1])
			if was := by[k]; was != "" && was != name && !strings.Contains("wbe", k) {
				t.Errorf("%s and %s both send %q", was, name, k)
			}
			by[k] = name
		}
	}
}

// The rows of every version of the script installed at some point.
func TestOldRows(t *testing.T) {
	for _, c := range []struct {
		row, side  string
		heli, ship bool
	}{
		{row: `["1","UH-1H","Bob",42.0,41.0,900.0]`},
		{row: `["1","UH-1H","Bob",42.0,41.0,900.0,"Allies",1,90.0]`, side: "Allies"},
		{row: `["1","UH-1H","Bob",42.0,41.0,900.0,"Allies",1,90.0,2]`, side: "Allies", heli: true},
		{row: `["1","CVN_73","Bob",42.0,41.0,900.0,"Allies",3,90.0]`, side: "Allies", ship: true},
	} {
		var m ExportMsg
		if err := json.Unmarshal([]byte(`{"k":"w","ok":true,"l":[`+c.row+`]}`), &m); err != nil {
			t.Fatal(err)
		}
		l, ships := m.Objects()
		if len(ships) > 0 != c.ship || len(l)+len(ships) != 1 {
			t.Errorf("%s: %v %v", c.row, l, ships)
			continue
		}
		if o := append(l, ships...)[0]; o.Side != c.side || o.Heli != c.heli || o.Pilot != "Bob" || o.AltM != 900 {
			t.Errorf("%s: %+v", c.row, o)
		}
	}
	var m ExportMsg
	json.Unmarshal([]byte(`{"k":"w","l":[["1","F-15C"]]}`), &m)
	if l, ships := m.Objects(); len(l)+len(ships) != 0 {
		t.Error("a row that was cut is read")
	}
}
