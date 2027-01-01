//go:build !darwin || ios || !cgo

package ui

func watchPairing(<-chan struct{}, func() bool) (func() bool, func()) { return nil, func() {} }
