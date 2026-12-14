package uitest

import (
	"bytes"
	"maps"
	"testing"
	"testing/synctest"
	"time"
)

func TestFixtureRepeatable(t *testing.T) {
	if !maps.Equal(Cards(), Cards()) {
		t.Fatal("address book changed")
	}
	for _, peer := range []bool{false, true} {
		a, b := Frame(peer), Frame(peer)
		if a.Rect != b.Rect || !bytes.Equal(a.Pix, b.Pix) {
			t.Fatal("camera changed")
		}
	}
	if bytes.Equal(Frame(false).Pix, Frame(true).Pix) {
		t.Fatal("indistinguishable cameras")
	}
	var starts [2]time.Time
	for i := range starts {
		synctest.Test(t, func(t *testing.T) { time.Sleep(RTT); starts[i] = time.Now().UTC() })
	}
	if starts[0] != starts[1] {
		t.Fatal(starts)
	}
}
