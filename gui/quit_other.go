//go:build !darwin

package gui

func catchQuit() {}

func quitAsked() bool { return false }
