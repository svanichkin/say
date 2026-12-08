package look

import (
	"path/filepath"
	"testing"
)

// The shape chosen is kept and takes every place's; until one is, each has
// its own.
func TestFace(t *testing.T) {
	defer KeepFace("")
	path := filepath.Join(t.TempDir(), "face.json")
	KeepFace(path)
	if r, round := FaceShape(Golden, 50); r != Golden || round != 50 {
		t.Fatalf("none chosen: %v %d", r, round)
	}
	SetFace(Face{Wide: true, Round: 140})
	KeepFace("")
	KeepFace(path)
	if r, round := FaceShape(1, 0); r != Golden || round != 100 {
		t.Fatalf("a rectangle, read again: %v %d", r, round)
	}
	SetFace(Face{Round: 100})
	if r, round := FaceShape(Golden, 50); r != 1 || round != 100 {
		t.Fatalf("a square all round is a circle: %v %d", r, round)
	}
}
