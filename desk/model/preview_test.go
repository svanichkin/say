package model

import (
	"testing"
	"time"

	"github.com/svanichkin/say/internal/uiprobe"
	"github.com/svanichkin/saycore/api"
)

func TestPreviewStopsWithMenu(t *testing.T) {
	was := watchSelf
	defer func() { watchSelf = was }()
	live := 0
	watchSelf = func(api.Picture) func() { live++; return func() { live-- } }
	startMenu(t, t.TempDir())
	before := uiprobe.Read()
	m := NewMenu(nil)
	m.Open([]string{"settings", "look"}, false)
	m.Picture()
	if live != 1 {
		t.Fatalf("live previews %d", live)
	}
	m.Stop()
	m.Stop()
	m.Picture()
	if live != 0 {
		t.Errorf("detached menu kept %d previews", live)
	}
	if uiprobe.Enabled {
		after := uiprobe.Read()
		if after.PreviewStart != before.PreviewStart+1 || after.PreviewStop != before.PreviewStop+1 {
			t.Errorf("got %+v after %+v", after, before)
		}
	}

	m.Listen()
	defer m.Stop()
	m.Picture()
	if live != 1 {
		t.Fatalf("reattached menu has %d previews", live)
	}
	m.SetVisible(false)
	if live != 0 {
		t.Fatalf("hidden menu has %d previews", live)
	}
}

func TestPreviewOwnership(t *testing.T) {
	was := watchSelf
	defer func() { watchSelf = was }()
	startMenu(t, t.TempDir())
	var subs []api.Picture
	var stopped []int
	// Emulate independent subscriptions to the same local camera.
	watchSelf = func(f api.Picture) func() {
		i := len(subs)
		subs = append(subs, f)
		stopped = append(stopped, 0)
		f(1, 1, []byte{byte(i), 0, 0, 255})
		return func() { stopped[i]++ }
	}
	var peer byte
	stopCall := watchSelf(func(_, _ int, p []byte) { peer = p[0] })
	defer stopCall()
	m := NewMenu(nil)
	defer m.Stop()
	m.Open([]string{"settings", "look"}, false)
	m.Picture()
	m.SetVisible(false)
	m.SetVisible(false)
	m.SetVisible(true)
	if len(subs) != 3 || stopped[0] != 0 || stopped[1] != 1 || stopped[2] != 0 {
		t.Fatalf("after reopen: %v", stopped)
	}
	// Deliver a late frame after the replacement subscription is ready.
	m.mu.Lock()
	m.pic.at = time.Time{}
	m.mu.Unlock()
	subs[1](1, 1, []byte{99, 0, 0, 255})
	if _, _, pixels, _, ok := m.Picture(); !ok || pixels[0] != 2 {
		t.Fatalf("stale preview: %v", pixels)
	}
	m.Stop()
	m.Stop()
	subs[0](1, 1, []byte{42, 0, 0, 255})
	if peer != 42 || stopped[0] != 0 || stopped[1] != 1 || stopped[2] != 1 {
		t.Fatalf("call interrupted or wrong cleanup: %v", stopped)
	}
}
