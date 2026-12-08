package ui

import (
	"context"
	"github.com/svanichkin/saycore/api"

	"github.com/svanichkin/saycore/codec"
)

// Screen is Say's window or terminal as the screen calls are shown on
// (api.Screen): main sets it (api.SetScreen) before calls begin.
func Screen() api.Screen { return sayScreen{} }

type sayScreen struct{}

func (sayScreen) Pixels() bool               { return PixelMode() }
func (sayScreen) Mono() bool                 { return ColorFilterActive() }
func (sayScreen) SelfSlot() (int, int, bool) { return SelfSlot() }
func (sayScreen) View() (int, int, bool) {
	vs, ok := CurrentViewport()
	return vs.Cols, vs.Rows, ok
}
func (sayScreen) SetLocal(f *codec.TextFrame) bool  { return SetLocalFrame(f) }
func (sayScreen) SetRemote(f *codec.TextFrame) bool { return SetRemoteFrame(f) }
func (sayScreen) ClearFrames()                      { ClearLocalFrame(); ClearRemoteFrame() }
func (sayScreen) ClearLocal()                       { ClearLocalFrame() }
func (sayScreen) Redraw()                           { RequestRedraw() }
func (sayScreen) Start(ctx context.Context)         { EnsureRenderer(ctx) }
