package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// zonePage opens the editor of a new install, with no zone in service.
func zonePage(t *testing.T) (*App, func(do string, i int, zone string) string) {
	geo.UseSectors(nil)
	t.Cleanup(func() { geo.UseSectors(nil) })
	a := newApp(t.TempDir())
	w := window{a.routes()}
	return a, func(do string, i int, zone string) string {
		t.Helper()
		_, e := w.post(t, "/api/zones", fmt.Sprintf(`{"do":%q,"i":%d,"zone":%s}`, do, i, zone))
		return e
	}
}

func zoneJSON(name, kind string, freq float64) string {
	return fmt.Sprintf(`{"map":"Caucase","name":%q,"kind":%q,"pts":[[42,41],[42,42],[43,42]],"floor":0,"ceiling":9000,"freqs":[%v]}`, name, kind, freq)
}

func TestZoneEditor(t *testing.T) {
	a, do := zonePage(t)
	if e := do("put", -1, zoneJSON("Marville", station.Civil, 127.5)); e != "" {
		t.Fatal(e)
	}
	if e := do("put", -1, zoneJSON("Étoile", station.Info, 128.5)); e != "" {
		t.Fatal(e)
	}
	taken := geo.Batumi.Freqs(station.Tower)[0]
	for want, e := range map[string]string{
		"déjà ce nom":                  do("put", -1, zoneJSON("marville", station.Military, 129.5)),
		"déjà celle de Marville":       do("put", -1, zoneJSON("Bravo", station.Military, 127.5)),
		"déjà celle de Batumi Tower":   do("put", -1, zoneJSON("Bravo", station.Military, taken)),
		"déjà celle de Tbilisi Inform": do("put", -1, zoneJSON("Bravo", station.Military, geo.ZoneOf[geo.Batumi].FreqI[0])),
		"Type de contrôle inconnu":     do("put", -1, zoneJSON("Bravo", "tower", 129.5)),
		"n'existe plus":                do("drop", 7, "null"),
		"Demande inconnue":             do("put", 0, "null"),
	} {
		if !strings.Contains(e, want) {
			t.Errorf("%q expected: %q", want, e)
		}
	}
	if e := do("put", 0, zoneJSON("Marville", station.Military, 127.5)); e != "" { // its own name and frequency
		t.Error(e)
	}
	l := geo.Sectors()
	if len(l) != 2 || l[0].Zone.Military != "Marville Military" || l[1].Name != "Etoile" {
		t.Fatalf("in service: %+v", l)
	}

	geo.UseSectors(nil) // the next start
	a.Airspaces.Load()
	if l := geo.Sectors(); len(l) != 2 || l[0].Kind != station.Military {
		t.Fatalf("read back: %+v", l)
	}
	if e := do("drop", 0, "null"); e != "" || len(geo.Sectors()) != 1 {
		t.Error("delete:", e, len(geo.Sectors()))
	}
}

// What is damaged or no longer possible in the file does not stop the rest.
func TestZoneFile(t *testing.T) {
	a, _ := zonePage(t)
	p := filepath.Join(a.Dir, "airspaces.json")
	os.WriteFile(p, []byte("["+zoneJSON("Marville", station.Civil, 127.5)+",null,"+zoneJSON("Bravo", station.Civil, 127.5)+"]"), 0o644)
	a.Airspaces.Load()
	if l := geo.Sectors(); len(l) != 1 || l[0].Name != "Marville" {
		t.Errorf("kept: %+v", l)
	}
	os.WriteFile(p, []byte("nothing"), 0o644)
	a.Airspaces.Load()
	if len(geo.Sectors()) != 0 {
		t.Error("damaged file")
	}
}

func TestZoneShared(t *testing.T) {
	a, do := zonePage(t)
	do("put", -1, zoneJSON("Marville", station.Civil, 127.5))
	raw, _ := json.Marshal(a.shareAll().keep(map[string]bool{"espaces": true}))
	do("drop", 0, "null")
	do("put", -1, zoneJSON("Marville", station.Info, 129.5)) // the friend has one with the same name
	do("put", -1, zoneJSON("Bravo", station.Info, 131.5))
	s, err := readShare(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.shareApply(s); err != nil {
		t.Fatal(err)
	}
	l := geo.Sectors()
	if len(l) != 2 || l[0].Name != "Bravo" || l[1].Kind != station.Civil {
		t.Errorf("after the exchange: %+v", l)
	}
}
