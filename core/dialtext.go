package core

import (
	"strings"

	"github.com/svanichkin/say/lang"
)

// DialText is where a call made is, as a screen shows it (its status:
// lines of the language's words, the peer's address among them): its
// DialParts, a line each.
func DialText(e DialEvent) string {
	head, target, detail := DialParts(e)
	var lines []string
	for _, l := range []string{head, target, detail} {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

// DialParts is where a call made is, in parts: head, what happens (Dialing,
// Line busy); target, the peer as shown; detail, the step's own (it rings
// there, the reason it failed, when it is tried again; lines of their own).
func DialParts(e DialEvent) (head, target, detail string) {
	t := e.Target
	secs := int(e.Retry.Seconds())
	switch e.Step {
	case DialCalling:
		if e.Attempt <= 1 {
			return lang.T(lang.Dialing), t, lang.T(lang.Punching)
		}
		return lang.T(lang.Redial), t, lang.T(lang.Attempt, e.Attempt)
	case DialRingingThere:
		return lang.T(lang.Dialing), t, lang.T(lang.RingingThere)
	case DialConnected:
		return lang.T(lang.Uplink), t, lang.T(lang.Handshake)
	case DialLost:
		return lang.T(lang.SignalLost), t, lang.T(lang.Rerouting)
	case DialBusy:
		return lang.T(lang.LineBusy), t, lang.T(lang.BusyRetry, secs)
	case DialFailed:
		if e.Retry > 0 {
			return lang.T(lang.NoCarrier), t, e.Err.Error() + "\n" + lang.T(lang.Retry, secs)
		}
		return lang.T(lang.NoCarrier), t, e.Err.Error()
	case DialIncompatible:
		return e.Err.Error(), "", ""
	}
	return "", "", ""
}
