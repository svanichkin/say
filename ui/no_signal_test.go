package ui

import (
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/lang"
	"math/rand"
	"strings"
	"testing"
	"time"
)

func TestPanesShowNoSignalNoiseThenTestCard(t *testing.T) {
	defer updateNoiseAnimation(false)
	vs, ok := calcViewportSlots(120, 40)
	if !ok {
		t.Fatal("no layout")
	}
	start := time.Now()
	out := newCanvas(130, 45)
	if !writeChatPane(out, nil, time.Time{}, remoteFrameType, "NO SIGNAL NET", start, 2, 2, vs.peerSlot) {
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
	frame := randomTextFrame(rand.New(rand.NewSource(1)), vs.peerSlot.cols, vs.peerSlot.rows)
	out = newCanvas(130, 45)
	if writeChatPane(out, frame, start.Add(4*time.Second), remoteFrameType, "NO SIGNAL NET", start.Add(4*time.Second), 2, 2, vs.peerSlot) {
		t.Fatal("pane with a fresh frame is idle")
	}
	if strings.Contains(ansiOf(out), lang.T(lang.NoSignal)) {
		t.Fatal("NO SIGNAL shown over a live frame")
	}
	// Frames stop: idle again after api.FreezeAfter.
	if !writeChatPane(out, frame, start.Add(4*time.Second), remoteFrameType, "NO SIGNAL NET", start.Add(4*time.Second+api.FreezeAfter+time.Millisecond), 2, 2, vs.peerSlot) {
		t.Fatal("frozen pane is not idle")
	}
}
