//go:build sayintegration

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// Cross-target dependency checks deliberately use go list. They need no
// foreign SDK and do not replace compiling and running a native binary.
func TestBuildIsolation(t *testing.T) {
	const root = "github.com/svanichkin/say/"
	for _, tc := range []struct{ platform, arch, cgo, target, native string }{
		{"darwin", "arm64", "1", "say", ""},
		{"windows", "amd64", "1", "say", ""},
		{"linux", "amd64", "0", "say", ""},
		{"plan9", "amd64", "0", "say", ""},
		{"darwin", "arm64", "1", "sayapp", "apple"},
		{"darwin", "amd64", "1", "sayapp", "apple"},
		{"windows", "amd64", "1", "sayapp", "win"},
		{"linux", "amd64", "1", "sayapp", "gtk"},
		{"freebsd", "amd64", "1", "sayapp", "gtk"},
		{"netbsd", "amd64", "1", "sayapp", "gtk"},
		{"plan9", "amd64", "0", "sayapp", ""},
		{"ios", "arm64", "1", "window", ""},
		{"android", "arm64", "1", "window", ""},
	} {
		t.Run(tc.platform+"/"+tc.arch+"/"+tc.target, func(t *testing.T) {
			dir, tags := "../"+tc.target, "nobignum"
			if tc.target == "window" {
				dir = "../../mobile/window"
			}
			cmd := exec.CommandContext(t.Context(), "go", "list", "-mod=readonly", "-tags", tags, "-json=GoFiles,Deps", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOOS="+tc.platform, "GOARCH="+tc.arch, "CGO_ENABLED="+tc.cgo)
			out, err := cmd.Output()
			if err != nil {
				if e, ok := err.(*exec.ExitError); ok {
					t.Fatalf("go list: %v\n%s", err, e.Stderr)
				}
				t.Fatal(err)
			}
			var pkg struct{ GoFiles, Deps []string }
			if err := json.Unmarshal(out, &pkg); err != nil {
				t.Fatal(err)
			}
			has := func(name string) bool { return slices.Contains(pkg.Deps, root+name) }
			if !has("ui") || has("gui") != (tc.target != "say") {
				t.Fatal("unexpected UI dependencies")
			}
			if tc.target == "window" && !slices.Contains(pkg.Deps, "github.com/hajimehoshi/ebiten/v2/mobile") {
				t.Error("missing Ebitengine phone view")
			}
			if tc.target == "say" || tc.platform == "plan9" {
				for _, dep := range pkg.Deps {
					if strings.HasPrefix(dep, "github.com/hajimehoshi/ebiten/") {
						t.Errorf("unexpected %s", dep)
					}
				}
			}
			for _, backend := range []string{"apple", "win", "gtk"} {
				if has("desk/"+backend) != (tc.native == backend) {
					t.Errorf("wrong native dependency desk/%s", backend)
				}
			}
			if has("internal/classicview") || slices.Contains(pkg.GoFiles, "classic_child.go") || slices.Contains(pkg.GoFiles, "embedded.go") != (tc.native != "") {
				t.Errorf("wrong renderer in %v", pkg.GoFiles)
			}
		})
	}
}
