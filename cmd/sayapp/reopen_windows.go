//go:build windows

package main

import "github.com/svanichkin/say/desk/win"

func reopenProfile(path string) bool { return win.Reopen(path) }
func publishProfile(path string)     { win.PublishProfile(path) }
