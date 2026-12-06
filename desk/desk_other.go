//go:build !darwin || ios

package desk

import "github.com/svanichkin/say/desk/skin"

// Available reports whether Say can live in the tray here: not yet.
func Available() bool { return false }

func iconOn(bool, []byte) {}

func trayOf(string, *Desk) skin.Tray { return none{} }

type none struct{}

func (none) Start()   {}
func (none) Stop()    {}
func (none) Changed() {}
func (none) Close()   {}
