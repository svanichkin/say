//go:build (!darwin && !windows && !(((linux && !android) || freebsd || netbsd) && cgo)) || ios

package desk

import (
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/skin"
)

// Available reports whether Say can live in the tray here: not yet.
func Available() bool { return false }

// HasWindow: the system look has no window of its own here.
func HasWindow() bool { return false }

func systemWindow(*Desk) bool                  { return false }
func showSystem(bool)                          {}
func diallingSystem()                          {}
func callSystem(bool)                          {}
func ringingSystem(string, string, bool, bool) {}
func ringingOverSystem()                       {}
func systemNavigation(*Desk) model.Navigation  { return model.Navigation{} }
func systemGo(model.Navigation)                {}

// OnAgain: not told here.
func OnAgain(func()) {}

func iconOn(bool, []byte) {}

// ChooseFile: none here, the path typed (model.Menu's ChooseFile).
var ChooseFile func(kind string, done func(path string))

func trayOf(string, *Desk) skin.Tray { return none{} }

// trayMenu: the tray shows no menu of the model's here.
const trayMenu = false

func shareOf(string) func(file string) { return nil }

type none struct{}

func (none) Start()   {}
func (none) Stop()    {}
func (none) Changed() {}
func (none) Close()   {}

// OnOpen: no links or files opened in Say here.
func OnOpen(func(s string, file bool)) {}

// ClaimLinks: say: links are no program's here.
func ClaimLinks() error { return nil }

// Show: no panel here.
func (d *Desk) Show() {}
