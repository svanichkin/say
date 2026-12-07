package ui

import (
	"context"
	"github.com/svanichkin/say/api"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/core/menu"
)

// Screen is Say's window or terminal as the screen calls are shown on
// (api.Screen): main sets it (api.SetScreen) before calls begin.
func Screen() api.Screen { return sayScreen{} }

type sayScreen struct{}

func (sayScreen) Pixels() bool                      { return PixelMode() }
func (sayScreen) Mono() bool                        { return ColorFilterActive() }
func (sayScreen) SelfSlot() (int, int, bool)        { return SelfSlot() }
func (sayScreen) SetLocal(f *codec.TextFrame) bool  { return SetLocalFrame(f) }
func (sayScreen) SetRemote(f *codec.TextFrame) bool { return SetRemoteFrame(f) }
func (sayScreen) ClearFrames()                      { ClearLocalFrame(); ClearRemoteFrame() }
func (sayScreen) ClearLocal()                       { ClearLocalFrame() }
func (sayScreen) Redraw()                           { RequestRedraw() }
func (sayScreen) Start(ctx context.Context)         { EnsureRenderer(ctx) }
func (sayScreen) RingingOver()                      { RingingOver() }
func (sayScreen) Ringing(who string, peerGhost, ghostFirst bool, answer func(yes, ghost bool)) {
	Ringing(who, peerGhost, ghostFirst, answer)
}

// Menu is the home screen as the menu's screen (core/menu).
func Menu() menu.Screen { return homeMenu{} }

type homeMenu struct{}

func (homeMenu) Show(on bool)           { ShowHome(on) }
func (homeMenu) Refresh()               { HomeRefresh() }
func (homeMenu) Flash(key, text string) { HomeFlash(key, text) }
func (homeMenu) BackTo(key string)      { HomeBackTo(key) }
func (homeMenu) Descend(keys []string)  { HomeDescend(keys) }
func (homeMenu) OpenKey(key string)     { HomeOpenKey(key) }
func (homeMenu) Blink(key string)       { HomeBlink(key) }
func (homeMenu) DialCancel(f func())    { SetDialCancel(f) }
