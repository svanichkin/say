//go:build ((linux && !android) || freebsd || netbsd) && cgo

package main

import "github.com/svanichkin/say/desk/gtk"

func reopenProfile(path, link string) bool { return gtk.Reopen(path, link) }
func publishProfile(string)                {} // its name on the session's bus tells
