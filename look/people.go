package look

import (
	"encoding/json"
	"log"
	"sync"
)

// A person can be shown in a way of their own (their card → Внешность): what
// is chosen for them alone, the rest as everyone is (FaceNow). It is kept as
// what was chosen, by the names of Face's JSON, where the app keeps it
// (People: on the person's card).
var people struct {
	sync.Mutex
	kept func(who string) []byte
	keep func(who string, own []byte)
}

// People has each person's own look read and kept by the app, by the
// person's card (nil: none).
func People(kept func(who string) []byte, keep func(who string, own []byte)) {
	people.Lock()
	defer people.Unlock()
	people.kept, people.keep = kept, keep
}

func ownOf(who string) []byte {
	people.Lock()
	kept := people.kept
	people.Unlock()
	if kept == nil || who == "" {
		return nil
	}
	return kept(who)
}

func keepOwn(who string, own []byte) {
	people.Lock()
	keep := people.keep
	people.Unlock()
	if keep != nil {
		keep(who, own)
	}
}

// over is f with the person's own over it.
func (f Face) over(own []byte) Face {
	if len(own) == 0 {
		return f
	}
	g := f
	if json.Unmarshal(own, &g) != nil {
		return f
	}
	g = g.fit()
	g.Chosen = true
	return g
}

// FaceOf is the shape the person is shown in: the one tried on them, else
// their own over everyone's ("", or one with none of their own: everyone's).
func FaceOf(who string) Face {
	if who == "" {
		return FaceNow()
	}
	face.Lock()
	tried, of := face.tried, face.of
	face.Unlock()
	if tried != nil && of == who {
		return *tried
	}
	return FaceNow().over(ownOf(who))
}

// FaceChosenOf is the person's shape chosen, whatever is tried ("":
// everyone's).
func FaceChosenOf(who string) Face { return FaceChosen().over(ownOf(who)) }

// HasOwnFace tells whether anything is chosen for the person alone.
func HasOwnFace(who string) bool { return len(ownOf(who)) > 0 }

// TryFaceOf is TryFace on the person alone.
func TryFaceOf(who string, f Face) {
	f = f.fit()
	f.Chosen = true
	same := f == FaceChosenOf(who)
	face.Lock()
	defer face.Unlock()
	if face.tried, face.of = &f, who; same {
		face.tried = nil
	}
}

// EndTryOf is EndTry on the person alone.
func EndTryOf(who string, f Face) {
	f = f.fit()
	f.Chosen = true
	face.Lock()
	defer face.Unlock()
	if face.tried != nil && face.of == who && *face.tried == f {
		face.tried = nil
	}
}

// ChangeFace changes the shape chosen for the person: what change changes is
// theirs from now on, the rest stays as everyone's ("": everyone's).
func ChangeFace(who string, change func(f *Face)) {
	was := FaceChosenOf(who)
	f := was
	change(&f)
	if who == "" {
		SetFace(f)
		return
	}
	f = f.fit()
	f.Chosen = was.Chosen
	own := map[string]json.RawMessage{}
	if b := ownOf(who); len(b) > 0 {
		if err := json.Unmarshal(b, &own); err != nil {
			own = map[string]json.RawMessage{}
		}
	}
	before, now := fields(was), fields(f)
	for name, v := range now {
		if string(v) != string(before[name]) {
			own[name] = v
		}
	}
	endTries(who)
	if len(own) == 0 {
		return
	}
	b, err := json.Marshal(own)
	if err != nil {
		log.Printf("[look] a person's own: %v", err)
		return
	}
	keepOwn(who, b)
}

// ForgetFace shows the person as everyone again.
func ForgetFace(who string) {
	endTries(who)
	keepOwn(who, nil)
}

func endTries(who string) {
	face.Lock()
	defer face.Unlock()
	if face.of == who {
		face.tried = nil
	}
}

func fields(f Face) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	b, _ := json.Marshal(f)
	_ = json.Unmarshal(b, &out)
	return out
}
