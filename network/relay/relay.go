// Package relay is Say's side of the relay that wakes phones
// (github.com/svanichkin/relay, on Flux, reached over Yggdrasil): which of
// some addresses are phones a push wakes (Which), and waking one before
// it is called (Wake). The relay makes the push's provider token with Say:
// while a wake is answered it may ask Say to sign one with Say's part of
// the push keys (keyvault), sealed into official builds.
//
// The talking needs keyvault's cryptography, built only with -tags nobignum
// (client.go); without it Which and Wake say ErrUnavailable (stub.go).
package relay

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math/bits"
	"net"
	"os"
	"strconv"
	"time"
)

// The relay's address: the one it made itself on Flux (its /status says
// it). SAY_RELAY ([host]:port, or host) points Say at another.
const (
	defaultHost = "201:c174:8fbb:2609:ca98:6b43:f9c2:f3df"
	defaultPort = 7700
)

// DialFunc dials host:port over Yggdrasil.
type DialFunc func(host string, port int) (net.Conn, error)

// ErrUnavailable: this build cannot talk to the relay (no -tags nobignum).
var ErrUnavailable = errors.New("relay: not in this build")

// where is the relay's host and port.
func where() (string, int) {
	v := os.Getenv("SAY_RELAY")
	if v == "" {
		return defaultHost, defaultPort
	}
	if h, p, err := net.SplitHostPort(v); err == nil {
		if n, err := strconv.Atoi(p); err == nil {
			return h, n
		}
	}
	return v, defaultPort
}

// Work, as the relay asks it (relay's work.go: the same hash, the same
// bits): a number whose hash with our address, the op and the minute
// begins with workBits zero bits, some million hashes.
const workBits = 20

func workHash(caller, op string, minute int64, nonce uint64) [32]byte {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], nonce)
	return sha256.Sum256([]byte(caller + "|" + op + "|" + strconv.FormatInt(minute, 10) + "|" + string(n[:])))
}

func zeroBits(h [32]byte) int {
	z := 0
	for _, b := range h {
		if b != 0 {
			return z + bits.LeadingZeros8(b)
		}
		z += 8
	}
	return z
}

// makeWork finds the work for op by caller (our address) now.
func makeWork(caller, op string, now time.Time) (int64, uint64) {
	m := now.Unix() / 60
	for n := uint64(0); ; n++ {
		if zeroBits(workHash(caller, op, m, n)) >= workBits {
			return m, n
		}
	}
}
