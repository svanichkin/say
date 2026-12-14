package main

import (
	"os/exec"
	"strings"
	"testing"
)

// Check the actual transitive build graph, including platform-selected files.
func TestTerminalImports(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "list", "-tags", "nobignum", "-deps", ".")
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, data)
	}
	const root = "github.com/svanichkin/say/"
	forbidden := []string{"github.com/hajimehoshi/ebiten", root + "gui", root + "cmd/sayapp", root + "desk/apple", root + "desk/gtk", root + "desk/win", root + "desk/mac", root + "desk/classic", root + "desk/system"}
	found := false
	for _, dep := range strings.Fields(string(data)) {
		if dep == root+"cmd/say" {
			found = true
		}
		for _, name := range forbidden {
			if dep == name || strings.HasPrefix(dep, name+"/") {
				t.Errorf("terminal depends on %s", dep)
			}
		}
	}
	if !found {
		t.Fatal("missing terminal command in build graph")
	}
}
