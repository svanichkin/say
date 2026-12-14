//go:build darwin && !ios

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The isolated launcher uses the library shipped in the package under test.
// A separate entry point lets us run without opening the user's own profile.
func embeddedBundle(t *testing.T) string {
	t.Helper()
	path := os.Getenv("SAY_TEST_BUNDLE")
	if path == "" {
		t.Skip("set SAY_TEST_BUNDLE to the absolute path of the embedded Say.app")
	}
	if !filepath.IsAbs(path) {
		t.Fatal("SAY_TEST_BUNDLE requires an absolute path")
	}
	return path
}

func TestReleaseContents(t *testing.T) {
	path := embeddedBundle(t)
	for _, name := range []string{"MacOS/Say", "Frameworks/libSaySystem.dylib", "Resources/Say.icns", "Info.plist"} {
		f, err := os.Stat(filepath.Join(path, "Contents", name))
		if err != nil || !f.Mode().IsRegular() || f.Size() == 0 {
			t.Fatalf("missing or empty %s: %v", name, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(path, "Contents/Helpers/Say Renderer.app")); !os.IsNotExist(err) {
		t.Fatalf("unexpected renderer or unreadable bundle: %v", err)
	}
	if out, err := exec.Command("codesign", "--verify", "--deep", "--strict", path).CombinedOutput(); err != nil {
		t.Fatalf("codesign: %v\n%s", err, out)
	}
}

func TestNoRendererSpawn(t *testing.T) {
	if nativeSurface.Mount == nil || nativeSurface.Paint == nil {
		t.Fatal("no native renderer")
	}
	t.Run("AppKit", func(t *testing.T) {
		path := embeddedBundle(t)
		cmd := exec.Command("sh", "scripts/ui-idle/mac.sh", "embedded")
		cmd.Dir = "../.."
		cmd.Env = append(cmd.Environ(), "SAY_UI_STRESS=1", "SAY_IDLE_FRAMEWORK="+filepath.Join(path, "Contents/Frameworks/libSaySystem.dylib"))
		out, err := cmd.CombinedOutput()
		if err != nil || strings.Count(string(out), "System restored verified") != 12 || strings.Count(string(out), "children=0") != 25 || !strings.Contains(string(out), "AppKit click ended editing") {
			t.Fatalf("switches: %v\n%s", err, out)
		}
		t.Logf("%s", out)
	})
}
