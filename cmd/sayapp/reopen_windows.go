//go:build windows

package main

import "github.com/svanichkin/say/desk/win"

func reopenProfile(path, link string) bool { return win.Reopen(path, link) }
func publishProfile(path string)           { win.PublishProfile(path) }
