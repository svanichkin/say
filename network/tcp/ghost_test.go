package tcp

import (
	"net"
	"strings"
	"testing"
)

// In ghost mode the handshake gives only what the call needs: ghost=1, the
// protocol and the codec; not our name, not our Say's version; no card.
func TestGhostHandshake(t *testing.T) {
	SetLocalInfo("v9.9.9", "g722")
	defer SetLocalInfo("", "")
	plain := helloLine("HELLO", ourName("my-laptop"))
	if !strings.Contains(plain, "my-laptop") || !strings.Contains(plain, "app=v9.9.9") || strings.Contains(plain, "ghost=1") {
		t.Fatalf("plain HELLO %q", plain)
	}
	SetCallGhost(true)
	defer SetCallGhost(false)
	line := helloLine("HELLO", ourName("my-laptop"))
	if strings.Contains(line, "my-laptop") || strings.Contains(line, "app=") || !strings.Contains(line, "ghost=1") || !strings.Contains(line, "codec=g722") {
		t.Fatalf("ghost HELLO %q", line)
	}
	peer := parseHello(strings.TrimPrefix(line, "HELLO "))
	if !peer.Ghost || peer.Name != ghostName || peer.Proto != ProtocolVersion {
		t.Fatalf("parsed %+v", peer)
	}

	sent := false
	SetCards(func() []byte { sent = true; return []byte("BEGIN:VCARD\nEND:VCARD\n") }, nil)
	defer SetCards(nil, nil)
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	sendCard(a, PeerInfo{}) // we are in ghost mode
	SetCallGhost(false)
	sendCard(a, PeerInfo{Ghost: true}) // the peer is
	if sent {
		t.Fatal("a card was made to be sent in ghost mode")
	}
}
