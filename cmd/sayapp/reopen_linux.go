//go:build linux && !android && cgo

package main

import "github.com/svanichkin/say/desk/gtk"

func reopenProfile(path string) bool { return gtk.Reopen(path) }
func publishProfile(string)          {} // its name on the session's bus tells
