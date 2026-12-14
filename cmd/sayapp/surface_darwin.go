//go:build darwin && !ios

package main

import "github.com/svanichkin/say/desk/apple"

var nativeSurface = apple.Surface
