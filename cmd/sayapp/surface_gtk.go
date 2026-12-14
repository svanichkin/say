//go:build ((linux && !android) || freebsd || netbsd) && cgo

package main

import "github.com/svanichkin/say/desk/gtk"

var nativeSurface = gtk.Surface
