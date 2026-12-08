//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package app

import (
	"os"

	"golang.org/x/sys/unix"
)

// redirectStderr makes the standard error f; back undoes it.
func redirectStderr(f *os.File) (back func(), err error) {
	was, err := unix.Dup(2)
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(was)
	if err := dupTo(int(f.Fd()), 2); err != nil {
		unix.Close(was)
		return nil, err
	}
	return func() {
		dupTo(was, 2)
		unix.Close(was)
	}, nil
}
