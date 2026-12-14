// Package actions adapts user commands to saycore without owning a view.
package actions

import (
	"github.com/svanichkin/say/internal/session"
	"github.com/svanichkin/saycore/api"
)

// Commands shares the same session across the window, tray and terminal.
// A standalone screen (including mobile) keeps its own calling lifecycle.
type Commands struct {
	state  *session.Calls
	answer func(bool, bool)
	hangUp func()
}

func Current() Commands {
	return Commands{state: session.Current(), answer: api.Answer, hangUp: api.HangUp}
}

func (cmd Commands) Dial(start func()) {
	if cmd.state == nil {
		start()
		return
	}
	cmd.state.RequestDial(start)
}

func (cmd Commands) Answer(yes, ghost bool) {
	if cmd.state == nil || cmd.state.Answer(yes) {
		cmd.answer(yes, ghost)
	}
}

func (cmd Commands) HangUp() {
	if cmd.state == nil || cmd.state.RequestHangUp() {
		cmd.hangUp()
	}
}

// DialAddress is the native dial field's equivalent of choosing a device.
func (cmd Commands) DialAddress(address string, way int, ghost bool) error {
	var err error
	cmd.Dial(func() { err = api.CallAddress(address, way, ghost) })
	return err
}
