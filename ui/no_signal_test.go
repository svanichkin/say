package ui

import (
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/saycore/api"
	"math/rand"
	"strings"
	"testing"
	"time"
)

func TestPanesShowNoSignalNoiseThenTestCard(t *testing.T) {
	defer updateNoiseAnimation(false)
	vs, ok := callPlaces(120, 40)
	if !ok {
		t.Fatal("no layout")
	}
	start := time.Now()
	out := newCanvas(130, 45)
	if !writeChatPane(out, nil, time.Time{}, remoteFrameType, "NO SIGNAL NET", start, hud.Rect{Row: 2, Col: 2, Cols: vs.Peer.Cols, Rows: vs.Peer.Rows}) {
		t.Fatal("pane without frames is not idle")
	}
	if !strings.Contains(ansiOf(out), "NO SIGNAL NET") {
		t.Fatal("no NO SIGNAL NET label at call start")
	}
	if updateIdlePatternSlot(remoteFrameType, true, start.Add(time.Second)) {
		t.Fatal("test card before testCardDelay")
	}
	if !updateIdlePatternSlot(remoteFrameType, true, start.Add(testCardDelay+time.Millisecond)) {
		t.Fatal("no test card after testCardDelay")
	}
	// A live frame clears the idle state.
	frame := randomTextFrame(rand.New(rand.NewSource(1)), vs.Peer.Cols, vs.Peer.Rows)
	out = newCanvas(130, 45)
	if writeChatPane(out, frame, start.Add(4*time.Second), remoteFrameType, "NO SIGNAL NET", start.Add(4*time.Second), hud.Rect{Row: 2, Col: 2, Cols: vs.Peer.Cols, Rows: vs.Peer.Rows}) {
		t.Fatal("pane with a fresh frame is idle")
	}
	if strings.Contains(ansiOf(out), lang.T(lang.NoSignal)) {
		t.Fatal("NO SIGNAL shown over a live frame")
	}
	// Frames stop: idle again after api.FreezeAfter.
	if !writeChatPane(out, frame, start.Add(4*time.Second), remoteFrameType, "NO SIGNAL NET", start.Add(4*time.Second+api.FreezeAfter+time.Millisecond), hud.Rect{Row: 2, Col: 2, Cols: vs.Peer.Cols, Rows: vs.Peer.Rows}) {
		t.Fatal("frozen pane is not idle")
	}
}
