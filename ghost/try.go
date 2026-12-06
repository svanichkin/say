package ghost

import "sync"

// A cover or a fill tried in the settings' Appearance (the one under the
// cursor), shown on our camera's picture over the menu before it is
// chosen; "" the settings' own.
var tried struct {
	sync.Mutex
	cover, fill string
}

// Try tries a cover (cover true) or a fill; "" the settings' again. Only
// the one tried (was) is taken back: the cursor's leaving may come after
// it came onto the next.
func Try(cover bool, v, was string) {
	tried.Lock()
	defer tried.Unlock()
	at := &tried.fill
	if cover {
		at = &tried.cover
	}
	if v != "" || *at == was {
		*at = v
	}
}

// Tried is the cover and the fill being tried ("": none).
func Tried() (cover, fill string) {
	tried.Lock()
	defer tried.Unlock()
	return tried.cover, tried.fill
}
