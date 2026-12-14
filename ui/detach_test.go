package ui

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/codec"
)

func TestDetachedViewIdle(t *testing.T) {
	DetachGrid()
	defer SetHomePreview(nil)
	synctest.Test(t, func(t *testing.T) {
		starts, stops := 0, 0
		var deliver func(*codec.TextFrame)
		SetHomePreview(func(cancel <-chan struct{}, send func(*codec.TextFrame)) {
			starts++
			deliver = send
			<-cancel
			stops++
		})
		var previous func(*codec.TextFrame)
		for i := 1; i <= 100; i++ {
			f := &codec.TextFrame{Cols: i}
			c := callView()
			updateNoiseAnimation(true)
			home.Lock()
			startAnimLocked(12)
			home.Unlock()
			homeCam.Lock()
			startHomePreviewLocked()
			startHomePreviewLocked()
			homeCam.Unlock()
			synctest.Wait()
			deliver(f)
			if previous != nil {
				previous(nil)
			}
			if homeCam.frame != f {
				t.Fatal("stale preview")
			}
			previous = deliver
			cv := newCanvas(8, 4)
			writePixelPane(cv, f, hud.Rect{Row: 1, Col: 1, Cols: 8, Rows: 4}, false, 0, look.Edge{}, look.Shine{}, false, 0, nil)
			photoKey(&api.Avatar{UID: "one", Tag: "picture"})
			DetachGrid()
			DetachGrid()
			synctest.Wait()
			select {
			case <-redrawCh:
			default:
			}
			previous(f)
			c.Open(model.Self)
			time.Sleep(2 * time.Second)
			synctest.Wait()
			if starts != i || stops != i || homeCam.done != nil || homeCam.frame != nil || gridCall.current != nil || home.anim != nil || noiseAnimator.cancel != nil || len(pixelFrames.frames) > 0 || len(homePhotos.by) > 0 {
				t.Fatalf("leaked resources after cycle %d starts=%d stops=%d", i, starts, stops)
			}
			select {
			case <-redrawCh:
				t.Fatal("detached view requested redraw")
			default:
			}
		}
	})
}
