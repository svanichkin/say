package api

import (
	"strings"

	"github.com/svanichkin/say/lang"
)

// SetLanguages picks Say's language from the app's preferred ones (the
// system's, comma-separated, as "ru-RU,en-US"): the first Say speaks, else
// English. Before StartMenu: the menu's words are made in it.
func SetLanguages(tags string) {
	for _, t := range strings.Split(tags, ",") {
		if lang.Set(strings.TrimSpace(t)) {
			return
		}
	}
}
