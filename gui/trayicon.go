package gui

import _ "embed"

// trayIcon is Say's bubble for the menu bar: a template PNG of 36 pixels
// (18 points at 2x).
//
//go:embed icon/tray.png
var trayIcon []byte

// TrayIcon is the icon of Say in the menu bar.
func TrayIcon() []byte { return trayIcon }

// logo is Say's icon as a picture (a PNG of 256 pixels, see-through round it).
//
//go:embed icon/icon-256.png
var logo []byte

// Logo is Say's icon in colour: a system look's welcome shows it over its name.
func Logo() []byte { return logo }
