package main

import (
	"fmt"
	"strings"
)

// tower is an entry of Radio.lua: its bands are often missing, and then DCS picks them itself.
type tower struct {
	id, name string
	mhz      map[string]float64 // "vhf", "uhf", "fm"
}

// tuned writes its frequencies, "" if DCS gives none.
func (t tower) tuned() string {
	var l []string
	for _, band := range []string{"vhf", "uhf", "fm"} {
		if v := t.mhz[band]; v > 0 {
			l = append(l, fmt.Sprintf("%g", v))
		}
	}
	return strings.Join(l, "/")
}

// codes: towers whose name in DCS is not that of Ogma, and that no beacon ties to an airfield.
var codes = map[string]string{
	"Caucase|Khanskaya":   "Maykop",
	"Caucase|Krasnodar":   "Krasnodar Center",
	"Caucase|Pashkovsky":  "Krasnodar Pashkovsky",
	"Nevada|Bullhead":     "Laughlin",
	"Nevada|Henderson":    "Henderson Executive",
	"Golfe Persique|LVA":  "Lavan Island",
	"Golfe Persique|OIBA": "Abu Musa",
	"Golfe Persique|OIBL": "Bandar Lengeh",
	"Golfe Persique|OIBS": "Sirri",
	"Golfe Persique|OIKJ": "Jiroft",
	"Golfe Persique|OISL": "Lar",
	"Golfe Persique|OMAA": "Abu Dhabi",
	"Golfe Persique|OMAD": "Al Bateen",
	"Golfe Persique|OMAL": "Al Ain",
	"Golfe Persique|OMLW": "Liwa",
	"Golfe Persique|OMNK": "Sas Al Nakheel",
	"Golfe Persique|OMRK": "Ras Al Khaimah",
	"Golfe Persique|OMSN": "Sir Abu Nuayr",
	"Sinaï|ABR":           "Abu Rudeis",
	"Sinaï|BSF":           "Beni Suef",
	"Sinaï|ELGO":          "El Gora",
	"Sinaï|STC":           "St Catherine",
	"Syrie|Abu_Ad_Duhur":  "Abu al Duhur",
	"Syrie|As_Suwayda":    "Thalah",
	"Syrie|Dumayr":        "Al Dumayr",
	"Syrie|Hamat":         "Wujah Al Hajar",
	"Syrie|Kiryat":        "Kiryat Shmona",
	"Syrie|Mafraq":        "King Hussein Air College",
	"Syrie|Meggido":       "Megiddo",
	"Syrie|Palmahim":      "Palmachim",
	"Syrie|Rasin":         "Kuweires",
	"Syrie|ReneMouaward":  "Rene Mouawad",
	"Syrie|Riyaq":         "Rayak",
}
