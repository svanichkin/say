//go:build sayintegration && ((linux && !android) || freebsd || netbsd) && cgo

package gtk

import (
	"os"
	"testing"
	"time"

	"github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/keys"
)

func init() {
	if os.Getenv("SAY_PRIVATE_DISPLAY") == "1" {
		checkCommands = checkNativeCommands
	}
}

func checkNativeCommands(t *testing.T, wait func(func()), events <-chan surface.Event, classic bool) {
	t.Helper()
	wait(func() {
		if !probeNavigation(classic) {
			t.Errorf("wrong header in Classic=%t", classic)
		}
		if classic {
			probeInput()
		}
	})
	if classic {
		expected := map[surface.Event]bool{
			{Kind: "paste", Text: "/tmp/Say test.vcf"}: true,
			{Kind: "paste", Text: "Say-test"}:          true,
			{Kind: "key", X: int(keys.Up)}:             true,
			{Kind: "quit"}:                             true,
		}
		for len(expected) > 0 {
			select {
			case e := <-events:
				if !expected[e] {
					t.Fatalf("unexpected input %+v", e)
				}
				delete(expected, e)
			case <-time.After(3 * time.Second):
				t.Fatalf("missing %v", expected)
			}
		}
		wait(probeClose)
		select {
		case e := <-events:
			if e.Kind != "close" {
				t.Fatalf("unexpected close %+v", e)
			}
		case <-time.After(time.Second):
			t.Fatal("missing GTK close")
		}
	}
	select {
	case e := <-events:
		t.Fatalf("duplicate %+v", e)
	default:
	}
}
