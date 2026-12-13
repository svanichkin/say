//go:build !darwin && !windows && !(linux && !android && cgo)

package gui

import "github.com/svanichkin/say/desk/model"

// Place and SetPlace: no other look's window here.
func Place() (p model.Place, ok bool) { return p, false }
func SetPlace(model.Place)            {}
