package srs

import (
	"slices"
	"time"

	"github.com/kazzmir/opus-go/opus"
)

type rxTalk struct {
	dec  *opus.Decoder
	pcm  []float32
	on   []Tuning
	num  uint64
	at   time.Time
	last time.Time
}

// add decodes a packet at the end of the message, with silence in place of the lost ones.
func (r *rxTalk) add(v voicePacket) {
	if len(r.pcm) > Rate*40 {
		r.last = time.Now()
		return
	}
	for lost := v.num - r.num - 1; r.num > 0 && lost > 0 && lost < 6; lost-- {
		r.pcm = append(r.pcm, make([]float32, srsFrame)...)
	}
	pcm := make([]float32, Rate*120/1000)
	if k, err := r.dec.DecodeF32(v.audio, pcm, len(pcm), false); err == nil {
		r.pcm = append(r.pcm, pcm[:k]...)
	}
	r.num, r.last = v.num, time.Now()
	for _, t := range v.on {
		if !slices.Contains(r.on, t) {
			r.on = append(r.on, t)
		}
	}
}

func (r *rxTalk) spoken(over bool) Spoken { return Spoken{slices.Clone(r.on), r.at, r.last, over} }
