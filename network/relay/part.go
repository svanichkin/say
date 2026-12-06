//go:build nobignum

package relay

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"sync"

	"github.com/svanichkin/keyvault"
)

// Say's part of the push keys, sealed into official builds by
// cmd/sealpart (from the SAY_KV secret, into part_gen.go, never in git):
// not in the binary in the clear. Without it Say still wakes while the
// relay's token is fresh, but signs no new one.
var sealed, sealKey string

var (
	partOnce sync.Once
	party    *keyvault.Party
)

// part is Say's part (nil: none in this build).
func part() *keyvault.Party {
	partOnce.Do(func() {
		party = unseal(sealed, sealKey)
	})
	return party
}

func unseal(s, k string) *keyvault.Party {
	if s == "" || k == "" {
		return nil
	}
	ct, err1 := base64.StdEncoding.DecodeString(s)
	key, err2 := base64.StdEncoding.DecodeString(k)
	if err1 != nil || err2 != nil {
		return nil
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil
	}
	g, err := cipher.NewGCM(b)
	if err != nil || len(ct) < g.NonceSize() {
		return nil
	}
	plain, err := g.Open(nil, ct[:g.NonceSize()], ct[g.NonceSize():], nil)
	if err != nil {
		return nil
	}
	var p keyvault.Party
	if json.Unmarshal(plain, &p) != nil || p.Role != "say" {
		return nil
	}
	return &p
}
