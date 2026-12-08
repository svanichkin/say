//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package app

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// What is written to the standard error's descriptor (as a C library does,
// not through os.Stderr) goes to the file, and after back no longer.
func TestRedirectStderr(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var before, after unix.Stat_t
	unix.Fstat(2, &before)
	back, err := redirectStderr(f)
	if err != nil {
		t.Fatal(err)
	}
	unix.Write(2, []byte("from a library\n"))
	back()
	unix.Fstat(2, &after)
	if got, _ := os.ReadFile(f.Name()); string(got) != "from a library\n" {
		t.Fatalf("in the file: %q", got)
	}
	if before.Ino != after.Ino || before.Dev != after.Dev {
		t.Fatal("the standard error is not what it was")
	}
}
