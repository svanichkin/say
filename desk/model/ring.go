package model

import (
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/saycore/api"
)

// Ring is a call coming in as a system look's screen shows it: who (the
// peer as a call's, their card's picture and label when the address book
// knows them), the heading and the three answers' words (take it, take it
// in ghost mode, decline).
type Ring struct {
	Who     api.Peer `json:"who"`
	Head    string   `json:"head"`
	Accept  string   `json:"accept"`
	Ghost   string   `json:"ghost"`
	Decline string   `json:"decline"`
}

// RingOf is the call from who (a name) at host ringing; peerGhost: the
// caller is in ghost mode.
func RingOf(who, host string, peerGhost bool) Ring {
	peer := api.Peer{Name: who, Host: host}
	if a, err := api.TheApp(); err == nil {
		_, label, person := a.PersonAt(host)
		peer.Label, peer.Avatar = label, api.AvatarOf(person)
	}
	r := Ring{Who: peer, Head: lang.T(lang.IncomingCall), Accept: lang.T(lang.AnswerPlain),
		Ghost: lang.T(lang.AnswerGhost), Decline: lang.T(lang.Decline)}
	if peerGhost {
		r.Head, r.Ghost = lang.T(lang.IncomingGhost), lang.T(lang.AnswerGhostToo)
	}
	return r
}
