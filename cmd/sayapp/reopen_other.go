//go:build !windows && !(((linux && !android) || freebsd || netbsd) && cgo)

package main

func reopenProfile(string, string) bool { return false }
func publishProfile(string)             {}
