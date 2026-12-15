package uitest

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"testing/synctest"
)

// Isolate separates the process-wide demo state from other tests and from the
// previous backend. stdout is a pipe so the graphics cell size is fixed.
func Isolate(t *testing.T, modes ...string) string {
	t.Helper()
	mode := os.Getenv("SAY_UI_TEST_CHILD")
	if mode == "" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range modes {
			cmd := exec.Command(exe, "-test.run=^"+t.Name()+"$", "-test.timeout=60s", "-test.v")
			cmd.Env = append(os.Environ(), "SAY_UI_TEST_CHILD="+name, "TZ=UTC")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s: %v\n%s", name, err, out)
			} else if testing.Verbose() {
				t.Logf("%s: %s", name, out)
			}
		}
		return ""
	}
	if !slices.Contains(modes, mode) {
		t.Fatalf("unexpected mode %q", mode)
	}
	Setup(t)
	return mode
}

// Run records one manifest per isolated backend. Updating requires an
// explicit opt-in, and only happens after the entire walk succeeds.
func Run(t *testing.T, modes []string, run func(*testing.T, string, func(string, []byte))) {
	t.Helper()
	mode := Isolate(t, modes...)
	if mode == "" {
		return
	}
	var manifest bytes.Buffer
	record := func(name string, data []byte) {
		t.Helper()
		if len(data) == 0 {
			t.Fatalf("empty %s", name)
		}
		fmt.Fprintf(&manifest, "%x  %s\n", sha256.Sum256(data), name)
		if dir := os.Getenv("SAY_UI_DUMP"); dir != "" {
			path := filepath.Join(dir, mode)
			if err := os.MkdirAll(path, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(path, name), data, 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	synctest.Test(t, func(t *testing.T) { run(t, mode, record) })
	if t.Failed() {
		return
	}
	// A mode whose pictures are rasterized with floats (x/image/vector past
	// 512 pixels) has a manifest per CPU: arm64 fuses a*b+c, amd64 does not,
	// edges a level apart. Only the CPU's own is compared; none: the walk
	// alone.
	path := filepath.Join("testdata", mode+".sha256")
	if _, err := os.Stat(path); err != nil {
		path = filepath.Join("testdata", mode+"."+runtime.GOARCH+".sha256")
	}
	if os.Getenv("SAY_UPDATE_UI_FIXTURES") == "1" {
		if err := os.MkdirAll("testdata", 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, manifest.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		if other, _ := filepath.Glob(filepath.Join("testdata", mode+".*.sha256")); os.IsNotExist(err) && len(other) > 0 {
			t.Logf("%s: pictures of another CPU (%s), not compared", mode, other)
			return
		}
		t.Fatal(err)
	}
	if !bytes.Equal(want, manifest.Bytes()) {
		t.Errorf("%s changed, got\n%s", path, manifest.String())
	}
}
