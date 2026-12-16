package model

import "strings"

// Icon is a tab's or a part's sign by what it is (its item's key), a name
// each look draws with its own picture: "people", "phone", "settings",
// "person", "person-add", "laptop", "palette", "face", "mic", "pulse",
// "mail", "clock"; "folder" any other part ("" for a person: their picture).
func Icon(key string) string {
	if strings.HasPrefix(key, "call:") { // a call in the history
		return "phone"
	}
	switch key {
	case "contacts":
		return "people"
	case "history":
		return "clock"
	case "call", "dial":
		return "phone"
	case "settings":
		return "settings"
	case "me":
		return "person"
	case "pending":
		return "person-add"
	case "device":
		return "laptop"
	case "interface":
		return "palette"
	case "look":
		return "face"
	case "voices":
		return "mic"
	case "diag":
		return "pulse"
	case "invite":
		return "mail"
	}
	return "folder"
}
