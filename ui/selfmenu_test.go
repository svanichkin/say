package ui

import (
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/lang"
)

// A click on the self view opens the menu in its place; an item switches
// the camera off and closes the menu, and the caption says what is off. The peer's
// menu switches its sound.
func TestSelfMenu(t *testing.T) {
	api.DemoCall(true)
	defer func() {
		api.DemoCall(false)
		setSelfMenu(false)
		api.SetCamera(true)
		if !api.CallSwitchOn(api.CallSound) {
			menus.CallMenuDo(api.CallSound)
		}
		updateIdlePatternSlot(localFrameType, false, time.Now())
		updateIdlePatternSlot(remoteFrameType, false, time.Now())
		updateNoiseAnimation(false)
	}()
	cols, rows := 120, 40
	setTermSize(cols, rows)
	vs, ok := callPlaces(cols, rows)
	if !ok || vs.Stacked {
		t.Fatal("no side by side layout")
	}
	canvasLeft, canvasCols, top := termSide+1, cols-2*termSide, termBorder+1
	videoLeft := canvasLeft + max(0, (canvasCols-(vs.Self.Cols+termGap+vs.Peer.Cols))/2)
	peerLeft := videoLeft + vs.Self.Cols + termGap

	ClickAt(videoLeft+1, top+1)
	if !selfMenuOpen() {
		t.Fatal("a click on the self view opened no menu")
	}
	screen := chatANSI(cols, rows)
	for _, want := range []string{lang.T(lang.MenuMic), lang.T(lang.MenuCam), "✓"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the menu has no %q", want)
		}
	}
	menuHits.Lock()
	hits := append([]menuHit(nil), menuHits.items...)
	menuHits.Unlock()
	if len(hits) < 2 {
		t.Fatalf("%d items to click", len(hits))
	}
	ClickAt(hits[1].left+hits[1].cols/2, hits[1].row)
	if selfMenuOpen() || api.CallSwitchOn(api.CallCamera) {
		t.Fatalf("the camera item: menu open %v, camera on %v", selfMenuOpen(), api.CallSwitchOn(api.CallCamera))
	}
	screen = chatANSI(cols, rows)
	if !strings.Contains(screen, "VMUTE") || strings.Contains(screen, lang.T(lang.MenuCam)) {
		t.Fatal("no VMUTE under the pane, or the menu stayed")
	}

	ClickAt(videoLeft+1, top+1)
	// The red cross has its own ANSI colour.
	screen = regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(chatANSI(cols, rows), "")
	if !strings.Contains(screen, "x "+lang.T(lang.MenuCam)) {
		t.Fatal("the camera off is not crossed in the menu")
	}
	ClickAt(1, 1) // not an item
	if selfMenuOpen() || api.CallSwitchOn(api.CallCamera) {
		t.Fatal("a click past the items did not only close the menu")
	}

	ClickAt(peerLeft+1, top+1)
	if !peerMenuOpen() {
		t.Fatal("a click on the peer view opened no menu")
	}
	chatANSI(cols, rows)
	menuHits.Lock()
	hits = append([]menuHit(nil), menuHits.items...)
	menuHits.Unlock()
	if len(hits) == 0 {
		t.Fatal("no peer menu items")
	}
	ClickAt(hits[0].left+hits[0].cols/2, hits[0].row)
	if api.CallSwitchOn(api.CallSound) || menuOpen() {
		t.Fatal("a click on the peer's view did not mute its sound at once")
	}
	if screen = chatANSI(cols, rows); strings.Count(screen, "AMUTE") != 1 {
		t.Fatal("no AMUTE under the peer's pane")
	}
}
