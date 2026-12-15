package uitest

import (
	"os"
	"os/exec"
	"slices"
	"testing"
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
