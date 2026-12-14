package ui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/svanichkin/say/keys"
	"github.com/svanichkin/saycore/api"
)

func TestTerminalLifecycle(t *testing.T) {
	mode := os.Getenv("SAY_TERMINAL_LIFECYCLE")
	if mode == "" {
		for _, mode := range []string{"ok", "error"} {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestTerminalLifecycle$", "-test.timeout=15s")
			cmd.Env = append(os.Environ(), "SAY_TERMINAL_LIFECYCLE="+mode, "DISPLAY=", "WAYLAND_DISPLAY=")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v: %.400s", mode, err, out)
			}
			stream := string(out)
			for _, seq := range []string{"\x1b[?1049h", "\x1b[?25l", "\x1b[?7h", "\x1b[?25h", "\x1b[?1049l", "\x1b[?1000l", "\x1b[?2004l"} {
				if n := strings.Count(stream, seq); n != 1 {
					t.Fatalf("%s %q: %d", mode, seq, n)
				}
			}
		}
		return
	}
	var want error
	if mode == "error" {
		want = errors.New("session failed")
	}
	err := RunTerminal(func() {}, func() error {
		if pixelMode || homeModel() == nil {
			t.Fatal("expected terminal")
		}
		return want
	})
	if err != want || homeModel() != nil || renderer.stop != nil {
		t.Fatal("session result or cleanup")
	}
	// The subprocess has pipes for stdio. Exercise the TTY cleanup separately.
	count := 0
	restore := terminalRestore(func() { count++ })
	restore()
	restore()
	if count != 1 {
		t.Fatal("input not restored once")
	}
}

func TestTerminalInputActions(t *testing.T) {
	var log []string
	record := func(s string) { log = append(log, s) }
	in := terminalInput{
		key:   func(r rune) { record(fmt.Sprintf("key %d", r)) },
		paste: func(s string) { record("paste " + s) },
		click: func(col, row int) { record(fmt.Sprintf("click %d %d", col, row)) },
		ack:   func() { record("ack") }, interrupt: func() { record("interrupt") },
	}
	read := func(ctx context.Context, data string) { in.read(ctx, bufio.NewReader(strings.NewReader(data))) }
	read(t.Context(), "\r\x1b[A\x1bOB\x1b[C\x1b[D\x1b[<0;14;5M\x1b[<0;14;5m\x1b[200~А🙂\x1b[201~\x1b[0n\x1b")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	read(ctx, "ignored")
	var want []string
	for _, r := range []rune{'\r', keys.Up, keys.Down, keys.Right, keys.Left} {
		want = append(want, fmt.Sprintf("key %d", r))
	}
	want = append(want, "click 14 5", "paste А🙂", "ack", fmt.Sprintf("key %d", keys.Esc))
	if !slices.Equal(log, want) {
		t.Fatalf("%q want %q", log, want)
	}
}

func TestTerminalResize(t *testing.T) {
	api.DemoCall(true)
	defer api.DemoCall(false)
	old, ok := termSizeSnapshot()
	defer func() { termSizeMu.Lock(); termSizeLast, termSizeLastSet = old, ok; termSizeMu.Unlock() }()
	for _, size := range [][2]int{{110, 38}, {48, 74}, {1, 1}, {0, 0}, {110, 38}} {
		cols, rows := size[0], size[1]
		setTermSize(cols, rows)
		places, valid := callPlaces(cols, rows)
		if !api.ChatConnected() {
			t.Fatal("resize ended chat")
		}
		if cols <= 1 {
			if valid || viewportForPoint(1, 1) != viewportNone {
				t.Fatalf("stale click area: %v", size)
			}
			continue
		}
		if !valid || places.Stacked != (cols == 48) || viewportForPoint(places.Self.Col, places.Self.Row) != viewportSelf || viewportForPoint(places.Peer.Col, places.Peer.Row) != viewportPeer || viewportForPoint(places.Chat.Col, places.Chat.Row) != viewportNone {
			t.Fatalf("incorrect hit zones for %v: %+v", size, places)
		}
	}
}
