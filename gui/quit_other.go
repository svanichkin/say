//go:build !darwin || ios

package gui

func catchQuit() {}

func quitAsked() bool { return false }
