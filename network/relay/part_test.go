//go:build nobignum

package relay

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

// What cmd/sealpart seals, unseal opens; a relay's part or a wrong key, not.
func TestUnseal(t *testing.T) {
	seal := func(kv string) (string, string) {
		key := make([]byte, 32)
		nonce := make([]byte, 12)
		rand.Read(key)
		rand.Read(nonce)
		b, _ := aes.NewCipher(key)
		g, _ := cipher.NewGCM(b)
		return base64.StdEncoding.EncodeToString(g.Seal(nonce, nonce, []byte(kv), nil)), base64.StdEncoding.EncodeToString(key)
	}
	s, k := seal(`{"role":"say"}`)
	if p := unseal(s, k); p == nil || p.Role != "say" {
		t.Fatal("not opened")
	}
	if unseal(s, base64.StdEncoding.EncodeToString(make([]byte, 32))) != nil {
		t.Fatal("opened with another key")
	}
	if s, k := seal(`{"role":"relay"}`); unseal(s, k) != nil {
		t.Fatal("the relay's part taken")
	}
	if unseal("", "") != nil {
		t.Fatal("a part from nothing")
	}
}

// A build with Say's part sealed in (part_gen.go) opens it.
func TestSealedPart(t *testing.T) {
	if sealed == "" {
		t.Skip("no part in this build")
	}
	if p := part(); p == nil || p.APNs == nil || p.Google == nil {
		t.Fatal("the sealed part does not open")
	}
}
