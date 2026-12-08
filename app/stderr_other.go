//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package app

import (
	"errors"
	"os"
)

// redirectStderr: not on Windows and Plan 9.
func redirectStderr(*os.File) (back func(), err error) { return nil, errors.ErrUnsupported }
