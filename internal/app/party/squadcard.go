package party

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
)

type squadCard struct {
	ID      string     `json:"i"`
	Name    string     `json:"n"`
	At      int64      `json:"t"`
	Quals   []CardQual `json:"q"`
	Flights int        `json:"v"`
	Radio   float64    `json:"r"` // radio score of the last ten flights
	Before  float64    `json:"b"` // of the ten before, 0: unknown
	Last    []CardTry  `json:"l"`
}

func (c squadCard) Code() string {
	b, _ := json.Marshal(c)
	var z bytes.Buffer
	w, _ := flate.NewWriter(&z, flate.BestCompression)
	w.Write(b)
	w.Close()
	return CardTag + base64.RawURLEncoding.EncodeToString(z.Bytes())
}
