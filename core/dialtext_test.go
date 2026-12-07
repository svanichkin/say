package core

import (
	"errors"
	"testing"
	"time"

	"github.com/svanichkin/say/lang"
)

// The status a screen shows is its parts, a line each (none empty).
func TestDialText(t *testing.T) {
	for _, c := range []struct {
		e    DialEvent
		want string
	}{
		{DialEvent{Step: DialCalling, Target: "Jordan · laptop", Attempt: 1}, lang.T(lang.Dialing) + "\nJordan · laptop\n" + lang.T(lang.Punching)},
		{DialEvent{Step: DialFailed, Target: "Jordan", Err: errors.New("no route"), Retry: 5 * time.Second}, lang.T(lang.NoCarrier) + "\nJordan\nno route\n" + lang.T(lang.Retry, 5)},
		{DialEvent{Step: DialIncompatible, Err: errors.New("old Say")}, "old Say"},
	} {
		if got := DialText(c.e); got != c.want {
			t.Errorf("DialText(%+v) = %q, want %q", c.e, got, c.want)
		}
	}
}
