package look

import (
	"encoding/json"
	"log"
	"os"
	"sync"
)

// Face is the shape people are shown in, chosen in the settings: their
// pictures wherever one is drawn, and the camera's views. Chosen false (it
// was never set): each place keeps the shape of its own.
type Face struct {
	Chosen bool `json:"chosen"`
	Wide   bool `json:"wide"`  // a rectangle by the golden ratio; else a square
	Round  int  `json:"round"` // how round its corners are, 0 to 100: half its shorter side (a square: a circle)
}

var face struct {
	sync.Mutex
	f    Face
	path string
}

// KeepFace reads the shape kept in path, and keeps it there from now on
// ("": nowhere).
func KeepFace(path string) {
	face.Lock()
	defer face.Unlock()
	face.path, face.f = path, Face{}
	if data, err := os.ReadFile(path); err == nil {
		var f Face
		if json.Unmarshal(data, &f) == nil {
			f.Round = min(max(0, f.Round), 100)
			face.f = f
		}
	}
}

// FaceNow is the shape chosen.
func FaceNow() Face {
	face.Lock()
	defer face.Unlock()
	return face.f
}

// SetFace chooses the shape.
func SetFace(f Face) {
	f.Chosen, f.Round = true, min(max(0, f.Round), 100)
	face.Lock()
	defer face.Unlock()
	face.f = f
	if face.path == "" {
		return
	}
	data, _ := json.Marshal(f)
	if err := os.WriteFile(face.path, data, 0o644); err != nil {
		log.Printf("[look] the face's shape: %v", err)
	}
}

// FaceShape is the shape a person is shown in: its width to its height, and
// how round its corners are (0 to 100). own and ownRound are the place's,
// until one is chosen.
func FaceShape(own float64, ownRound int) (ratio float64, round int) {
	f := FaceNow()
	switch {
	case !f.Chosen:
		return own, ownRound
	case f.Wide:
		return Golden, f.Round
	}
	return 1, f.Round
}
