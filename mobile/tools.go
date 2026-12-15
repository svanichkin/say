//go:build tools

// Package tools keeps in go.mod what binding needs from the module it
// binds from: gomobile's bind package, ebitenmobile (Makefile) and its view.
package tools

import (
	_ "github.com/hajimehoshi/ebiten/v2/cmd/ebitenmobile"
	_ "github.com/hajimehoshi/ebiten/v2/mobile/ebitenmobileview"
	_ "golang.org/x/mobile/bind"
)
