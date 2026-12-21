//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include "say_gtk.h"
*/
import "C"

import (
	"slices"
	"time"

	"github.com/svanichkin/say/desk/model"
)

// Say's first screen, as the Mac's (desk/apple/Join.swift): its node coming
// into the network (model.Join): the heading, a line for each step, a green
// check when done, a spinner while waited for. It goes when the network is
// found, after a while without it, or at a click.
var joining struct {
	on, asked bool
	seen      bool // shown once: asked no more after it is over
	begun     time.Time
	now       model.Join
	head      widget
	lines     widget
}

func makeJoin() widget {
	joining.head = class(words("", 1, 0.5), "title-1")
	joining.lines = centred(boxOf(down, 12))
	all := class(expand(boxOf(down, 0, expand(centred(boxOf(down, 24, joining.head, joining.lines)), true, true)), true, true), "say-page")
	C.say_clicked(all, handler(plain(func() { model.JoinOver(); askJoining() }))) // the menu at once
	return all
}

// startJoining has the screen asked for from the window's first showing on
// (the node may begin after it) until it has come and gone, or never came.
func startJoining() {
	if joining.asked {
		return
	}
	joining.asked, joining.begun = true, time.Now()
	if askJoining() {
		every(1000/15, askJoining)
	}
}

// askJoining shows it as it is now; false: it is over.
func askJoining() bool {
	j, on := model.JoinShown()
	there := on
	if _, now := model.JoinNow(); now {
		joining.seen, there = true, true // under the first start's steps, or shown
	}
	if on && (joining.now.Head != j.Head || !slices.Equal(joining.now.Lines, j.Lines)) {
		joining.now = j
		setWords(joining.head, j.Head)
		clearBox(joining.lines)
		for _, l := range j.Lines {
			mark := C.gtk_spinner_new()
			text := words(l.Text, 1, 0)
			if l.Done {
				mark = class(icon("object-select-symbolic", 16), "say-done")
			} else {
				C.gtk_spinner_start((*C.GtkSpinner)(ptr(mark)))
				class(text, "dim-label")
			}
			C.gtk_box_append(box(joining.lines), boxOf(across, 10, sized(mark, 16, 16), text))
		}
	}
	if on != joining.on {
		joining.on = on
		screen()
	}
	return there || !joining.seen && time.Since(joining.begun) < 30*time.Second
}
