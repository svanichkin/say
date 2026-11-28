package tcp

import (
	"log"
	"net"
	"sync"
)

// A call's two sides send each other their own cards right after the
// handshake (frameCard: a vCard of the names and the devices, what a
// contact needs); what is done with one is the address book's
// (contacts.Store.Received).

// maxCard is the largest card sent: a frame's length is 16 bits.
const maxCard = 32 << 10

var cards struct {
	sync.Mutex
	mine     func() []byte                  // our card (nil: none)
	received func(host string, card []byte) // a peer's card, and the address it came from
}

// SetCards is where our card comes from and where a peer's goes.
func SetCards(mine func() []byte, received func(host string, card []byte)) {
	cards.Lock()
	cards.mine, cards.received = mine, received
	cards.Unlock()
}

// sendCard sends our card, if we have one; in ghost mode (ours or the
// peer's) no cards go either way.
func sendCard(conn net.Conn, peer PeerInfo) {
	if CallGhost() || peer.Ghost {
		log.Printf("[p2p] no cards: ghost mode")
		return
	}
	cards.Lock()
	mine := cards.mine
	cards.Unlock()
	if mine == nil {
		return
	}
	data := mine()
	if len(data) == 0 || len(data) > maxCard {
		log.Printf("[p2p] our card not sent: we have none (%d bytes)", len(data))
		return
	}
	if err := writeFrameSafe(conn, frameCard, data); err != nil {
		log.Printf("[p2p] our card not sent: %v", err)
		return
	}
	log.Printf("[p2p] our card sent")
}

// receiveCard hands a peer's card on, aside (writing it is the book's);
// one a call is taken, none larger than maxCard (serveControlFrames).
func receiveCard(host string, data []byte) {
	if len(data) > maxCard {
		return
	}
	cards.Lock()
	received := cards.received
	cards.Unlock()
	if received != nil {
		go received(host, append([]byte(nil), data...))
	}
}
