package core

import "github.com/svanichkin/say/lang"

// DialText is where a call made is, as a screen shows it (its status:
// lines of the language's words, the peer's address among them).
func DialText(e DialEvent) string {
	t := e.Target
	secs := int(e.Retry.Seconds())
	switch e.Step {
	case DialCalling:
		if e.Attempt <= 1 {
			return lang.T(lang.Dialing) + "\n" + t + "\n" + lang.T(lang.Punching)
		}
		return lang.T(lang.Redial) + "\n" + t + "\n" + lang.T(lang.Attempt, e.Attempt)
	case DialRingingThere:
		return lang.T(lang.Dialing) + "\n" + t + "\n" + lang.T(lang.RingingThere)
	case DialConnected:
		return lang.T(lang.Uplink) + "\n" + t + "\n" + lang.T(lang.Handshake)
	case DialLost:
		return lang.T(lang.SignalLost) + "\n" + t + "\n" + lang.T(lang.Rerouting)
	case DialBusy:
		return lang.T(lang.LineBusy) + "\n" + t + "\n" + lang.T(lang.BusyRetry, secs)
	case DialFailed:
		if e.Retry > 0 {
			return lang.T(lang.NoCarrier) + "\n" + t + "\n" + e.Err.Error() + "\n" + lang.T(lang.Retry, secs)
		}
		return lang.T(lang.NoCarrier) + "\n" + t + "\n" + e.Err.Error()
	case DialIncompatible:
		return e.Err.Error()
	}
	return ""
}
