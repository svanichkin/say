// Package syncprefs assembles portable settings for both sync transports.
package syncprefs

import (
	"maps"

	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/core"
	"github.com/svanichkin/saycore/ghost"
	"github.com/svanichkin/saycore/prefs"
)

// NetworkPreferences reads stored choices independently of process flags.
func general(ui prefs.Store) prefs.Store {
	groups := core.NetworkPreferences()
	maps.Copy(groups, ui.Groups)
	return prefs.Store{Groups: groups, Refresh: ui.Refresh}
}

func Share(store *contacts.Store, ui prefs.Store, face prefs.Group) {
	appearance := prefs.Store{Groups: map[string]prefs.Group{"mask": ghost.MaskPreference()}, Refresh: ui.Refresh}
	if face.Read != nil {
		appearance.Groups["face"] = face
	}
	voice := prefs.Store{Groups: map[string]prefs.Group{"voices": ghost.VoicePreference()}, Refresh: ui.Refresh}
	store.SharePreferences(contacts.Preferences{
		General: general(ui), Appearance: appearance, Voice: voice,
		Lock: &prefs.Lock, Changes: prefs.Changes,
	})
	store.ConfigureCloud(appearance, voice)
}
