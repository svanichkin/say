package ui

import (
	"github.com/svanichkin/saycore/api"
	"strings"
	"testing"

	"time"
)

// The call screen is drawn at every size a window or terminal can have:
// when it was not, the screen kept what it showed before the call (the
// status) while the call went on.
func TestChatScreenDrawsAtEverySize(t *testing.T) {
	api.DemoCall(true)
	defer func() {
		api.DemoCall(false)
		// Drawing the panes started their no-signal clocks: leave them as
		// other tests expect them.
		updateIdlePatternSlot(localFrameType, false, time.Now())
		updateIdlePatternSlot(remoteFrameType, false, time.Now())
		updateNoiseAnimation(false)
	}()
	for _, mode := range []struct {
		name                         string
		pixel                        bool
		side, gap, border, separator int
	}{
		{"terminal", false, 1, 1, 1, 1},
		{"window", true, 4, 6, 2, 3},
	} {
		was, ws, wg, wb, wsep := pixelMode, termSide, termGap, termBorder, termSeparator
		pixelMode, termSide, termGap, termBorder, termSeparator = mode.pixel, mode.side, mode.gap, mode.border, mode.separator
		for cols := 40; cols <= 240; cols += 3 {
			for rows := 16; rows <= 100; rows++ {
				if renderChatScreen(cols, rows) == "" {
					t.Errorf("%s: no call screen at %dx%d", mode.name, cols, rows)
				}
			}
		}
		pixelMode, termSide, termGap, termBorder, termSeparator = was, ws, wg, wb, wsep
	}
}

// A file on its way: its progress is on the chat's screen, and typing is
// not blocked meanwhile.
func TestFileProgressOnTheChatScreen(t *testing.T) {
	api.DemoCall(true)
	defer api.DemoCall(false)
	if !api.ChatSendFile("/tmp/report.pdf") {
		t.Fatal("file refused")
	}
	api.DemoSending("/tmp/report.pdf", 3<<20, 10<<20)
	api.DemoReceiving("photo.jpg", 1<<20, 4<<20)
	out := renderChatScreen(120, 40)
	if !strings.Contains(out, "Sending report.pdf") || !strings.Contains(out, "Receiving photo.jpg") {
		t.Fatal("progress not on screen")
	}
	chatKey('o')
	chatKey('k')
	input, _ := callView().Input()
	if input != "ok" {
		t.Fatalf("input %q while sending", input)
	}
}
