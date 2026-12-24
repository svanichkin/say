package menus

import (
	"time"

	"github.com/svanichkin/saycore/contacts"
)

// SetMakeFace has our face in the invitation made by f (nil: as before).
func SetMakeFace(f func(photo []byte) []byte) (back func()) {
	old := makeFace
	makeFace = f
	return func() { makeFace = old }
}

// TheStore is the running menu's book.
func TheStore() *contacts.Store {
	a, err := theMenu()
	if err != nil {
		panic(err)
	}
	return a.Store()
}

// SetOwnPhoto has our card's picture given by f, asked for again at once.
func SetOwnPhoto(f func(uid, tag string) []byte) (back func()) {
	photo, again := ownPhoto, photoAgain
	ownPhoto, photoAgain = f, time.Millisecond
	return func() { ownPhoto, photoAgain = photo, again }
}

// LookOf is a picture's look, as the face on our card begins with it.
func LookOf(photo []byte) []byte { return lookOf(photo) }
