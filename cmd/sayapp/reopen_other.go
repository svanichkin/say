//go:build !windows && !(linux && !android && cgo)

package main

func reopenProfile(string) bool { return false }
func publishProfile(string)     {}
