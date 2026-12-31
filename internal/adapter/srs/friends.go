package srs

import (
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

type Friends struct {
	seal    cipher.AEAD
	N       int64
	Out     []GroupMsg
	Got     map[string]*GroupPeer
	Foreign int // Ogmas from another group on this server
	SentAt  time.Time
	Role    string
	WantXP  time.Time // ATC wants to read our transponder
}

func (g *Friends) Lock(guid string, st GroupState) string {
	b, _ := json.Marshal(st)
	nonce := make([]byte, g.seal.NonceSize())
	rand.Read(nonce)
	return GroupTag + "|1|" + base64.RawStdEncoding.EncodeToString(g.seal.Seal(nonce, nonce, b, []byte(guid)))
}

func (g *Friends) Open(guid, unit string) (st GroupState, ok bool) {
	l := strings.SplitN(unit, "|", 3)
	if len(l) < 3 || l[0] != GroupTag || l[1] != "1" {
		return st, false
	}
	b, err := base64.RawStdEncoding.DecodeString(l[2])
	if err != nil || len(b) < g.seal.NonceSize() {
		return st, false
	}
	k := g.seal.NonceSize()
	if b, err = g.seal.Open(nil, b[:k], b[k:], []byte(guid)); err != nil {
		return st, false
	}
	return st, json.Unmarshal(b, &st) == nil
}
