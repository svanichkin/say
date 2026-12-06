package gui

import _ "embed"

// trayIcon is Say's bubble for the menu bar: a template PNG of 36 pixels
// (18 points at 2x).
//
//go:embed icon/tray.png
var trayIcon []byte

// TrayIcon is the icon of Say in the menu bar.
func TrayIcon() []byte { return trayIcon }
