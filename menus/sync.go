package menus

import (
	"crypto/sha256"
	"fmt"
	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/ghost"
	"github.com/svanichkin/saycore/prefs"
	"runtime"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/mine"
)

const PairingQR = "pairing:qr"

func qrTag(link string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(link))) }

// Keep the encoder's four-module quiet zone and square pixels.
func pairingPicture(tag string) []byte {
	a, err := theMenu()
	if err != nil {
		return nil
	}
	circle := a.Store().Circle()
	if circle == nil {
		return nil
	}
	link := circle.Status().Link
	if link == "" || qrTag(link) != tag {
		return nil
	}
	return pairingPNG(link)
}

func pairingPNG(link string) []byte {
	data, _ := qrcode.Encode(link, qrcode.Medium, -8)
	return data
}

// PairingCode filters camera results before dismissing the scanner.
func PairingCode(link string) bool {
	_, _, ok := mine.ParseInvitation(link)
	return ok
}

func PairingHint() string        { return lang.T(lang.SyncAim) }
func PairingCameraError() string { return lang.T(lang.HomePhotoNoCamera) }

// Opening a link never sends the secret or replaces a circle by itself.
func (a *homeApp) openPair(link string) bool {
	link = strings.TrimSpace(link)
	if !PairingCode(link) {
		return false
	}
	a.mu.Lock()
	a.pairLink = link
	a.mu.Unlock()
	menu.Get().GoTo([]string{"settings", "sync", "+"})
	a.Changed()
	return true
}

// The mobile app loads its appearance after StartMenu, the desktop before.
var facePreference prefs.Group

func ShareAppearance(face prefs.Group) {
	menuMu.Lock()
	defer menuMu.Unlock()
	facePreference = face
	sharePreferencesLocked()
}
func sharePreferencesLocked() {
	if menuApp == nil || facePreference.Read == nil {
		return
	}
	store := menuApp.Store()
	appearance := prefs.Store{Groups: map[string]prefs.Group{"face": facePreference, "mask": ghost.MaskPreference()}, Refresh: menu.Refresh}
	voice := prefs.Store{Groups: map[string]prefs.Group{"voices": ghost.VoicePreference()}, Refresh: menu.Refresh}
	store.SharePreferences(contacts.Preferences{
		Appearance: appearance,
		Voice:      voice,
		Lock:       &prefs.Lock, Changes: prefs.Changes,
	})
	store.ConfigureCloud(appearance, voice)
}

func (a *homeApp) syncMenu() []menu.Item {
	store := a.Store()
	c := store.Circle()
	var st mine.Status
	if c != nil {
		st = c.Status()
	}
	sn := store.Snapshot()
	items := deviceRows(c, st.Devices, sn.Self, store.DeviceName())
	items = append(items, menu.Item{Key: "+", Act: menu.ActAdd, Bottom: true, Name: lang.T(lang.SyncAnother), Open: a.addDeviceMenu})
	// Keep a request visible if we returned from the invitation page.
	if st.Pending != nil {
		items = append(items, approvalItems(st.Pending)...)
	}
	items = append(items, menu.Item{Key: "sync-title", Role: menu.RoleSection, Text: lang.T(lang.SyncTitle), Apart: true})
	for _, option := range []struct {
		key   string
		label lang.Key
		group contacts.SyncGroup
	}{
		{"cards", lang.SyncCards, contacts.SyncContacts}, {"appearance", lang.GhostLook, contacts.SyncAppearance}, {"voice", lang.GhostVoice, contacts.SyncVoice},
	} {
		on := store.SyncEnabled(option.group)
		items = append(items, menu.Item{Key: option.key, Text: lang.T(option.label), State: menu.SwitchOf(on), Do: func() {
			if err := store.SetSyncEnabled(option.group, !on); err != nil {
				menu.Get().Blink(option.key)
			}
			a.Changed()
		}})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

func approvalItems(r *mine.Request) []menu.Item {
	return []menu.Item{
		{Key: "approve", Text: lang.T(lang.SyncAsk, r.Device.System+" · "+r.Device.Host), Do: func() { r.Answer(true) }},
		{Key: "reject", Text: lang.T(lang.SettingsCancel), Do: func() { r.Answer(false) }},
	}
}

func (a *homeApp) addDeviceMenu() []menu.Item {
	return a.pairingOptions(a.Store().Circle(), runtime.GOOS == "ios" || runtime.GOOS == "darwin" && !a.classicLook())
}

func (a *homeApp) pairingOptions(c *mine.Circle, canScan bool) []menu.Item {
	if c == nil {
		return []menu.Item{{Key: "offline", Text: lang.T(lang.SyncFailed)}, menu.BackItem(), menu.CloseItem()}
	}
	st := c.Status()
	var items []menu.Item
	a.mu.Lock()
	link, showCode := a.pairLink, a.showPairCode
	a.mu.Unlock()
	if r := st.Pending; r != nil {
		items = append(items, approvalItems(r)...)
	} else if st.Joining {
		items = append(items, menu.Item{Key: "waiting", Text: lang.T(lang.SyncLink), Busy: true})
	} else if link != "" {
		host, _, _ := strings.Cut(strings.TrimPrefix(link, mine.LinkPrefix), "#")
		clear := func() { a.mu.Lock(); a.pairLink = ""; a.mu.Unlock(); a.Changed() }
		items = append(items, menu.Item{Key: "join", Text: lang.T(lang.SyncAsk, host), Do: func() { clear(); c.Join(link) }}, menu.Item{Key: "cancel", Text: lang.T(lang.SettingsCancel), Do: clear})
	} else {
		if st.Failed {
			items = append(items, menu.Item{Key: "error", Text: lang.T(lang.SyncFailed)})
		}
		cancel := menu.Item{Key: "cancel-invite", Text: lang.T(lang.SettingsCancel), Do: c.CancelInvite}
		if st.Link != "" {
			if showCode {
				code := mine.InvitationCode(st.Link)
				items = append(items, menu.Item{Key: "pair-code", Text: code, Icon: "copy", Flash: lang.T(lang.HomeCopied), Do: func() {
					if c.Status().Link == st.Link {
						menu.Copy(code)
					}
				}})
			} else {
				items = append(items, menu.Item{Key: "qr", Text: "QR", Picture: true, Avatar: &menu.Avatar{UID: PairingQR, Tag: qrTag(st.Link)}})
			}
			return append(items, cancel, menu.BackItem(), menu.CloseItem())
		}
		invite := func(code bool) func() {
			return func() {
				a.mu.Lock()
				a.showPairCode = code
				a.mu.Unlock()
				c.Invite()
			}
		}
		items = append(items, menu.Item{Key: "qr-title", Role: menu.RoleSection, Text: lang.T(lang.SyncByQR)})
		if canScan {
			items = append(items, menu.Item{Key: "scan", Text: lang.T(lang.SyncScan), Field: &menu.Field{Placeholder: lang.T(lang.SyncScan), Choose: "pairing", Submit: func(s string) {
				if s != "" {
					a.openPair(s)
				}
			}}})
		}
		items = append(items,
			menu.Item{Key: "invite", Text: lang.T(lang.SyncShowQR), Do: invite(false)},
			menu.Item{Key: "code-title", Role: menu.RoleSection, Apart: true, Text: lang.T(lang.SyncByCode)},
			menu.Item{Key: "show-code", Text: lang.T(lang.SyncShowCode), Do: invite(true)},
			menu.Item{Key: "enter-code", Field: &menu.Field{Placeholder: lang.T(lang.SyncEntry), Submit: func(s string) {
				if !a.openPair(mine.InvitationFromCode(s)) {
					menu.Get().Blink("enter-code")
				}
			}}},
		)
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

func deviceTitle(d mine.Device) string {
	if d.Alias != "" {
		return d.Alias
	}
	if d.Name != "" {
		return d.Name
	}
	switch d.System {
	case "macOS":
		return "Mac"
	case "iOS":
		return "iPhone"
	case "iPadOS":
		return "iPad"
	case "Android":
		return lang.T(lang.HomePhone)
	case "Windows", "Linux":
		return lang.T(lang.HomeComputer)
	}
	return lang.T(lang.HomeDevice)
}

func deviceRows(c *mine.Circle, devices []mine.Device, self, name string) []menu.Item {
	var joined int64
	for _, d := range devices {
		if d.Host == self {
			joined = d.JoinedAt
			if d.Alias != "" {
				name = d.Alias
			}
			break
		}
	}
	if name == "" {
		name = lang.T(lang.HomeDevice)
	}
	items := []menu.Item{{Key: "devices", Role: menu.RoleSection, Text: lang.T(lang.SyncDevices)}, {Key: "self", Text: name}}
	used := map[string]bool{name: true}
	for _, d := range devices {
		if d.Host == self {
			continue
		}
		base := deviceTitle(d)
		title := base
		for n := 2; used[title]; n++ {
			title = fmt.Sprintf("%s %d", base, n)
		}
		used[title] = true
		// We became linked when the later member joined, not when the
		// first device originally created its roster.
		linked := max(joined, d.JoinedAt)
		items = append(items, menu.Item{Key: "device:" + d.Key, Text: title, Direct: true, Open: func() []menu.Item { return pairMenu(c, d, linked) }})
	}
	return items
}

func deviceDetails(c *mine.Circle, d mine.Device, linked int64) []menu.Item {
	items := []menu.Item{
		{Key: "label-title", Role: menu.RoleSection, Text: lang.T(lang.HomeLabel)},
		{Key: "device-name", Field: &menu.Field{Value: deviceTitle(d), Placeholder: lang.T(lang.HomeLabel), Set: func(v string) {
			if err := c.RenameDevice(d.Key, v); err != nil {
				menu.Get().Blink("device-name")
			}
		}}},
	}
	if d.System != "" {
		items = append(items, menu.Item{Key: "os-title", Role: menu.RoleSection, Apart: true, Text: lang.T(lang.SyncOS)},
			menu.Item{Key: "system", Text: strings.TrimSpace(d.System + " " + d.Version)})
	}
	if linked > 0 {
		items = append(items, menu.Item{Key: "linked-title", Role: menu.RoleSection, Apart: true, Text: lang.T(lang.SyncLinked)},
			menu.Item{Key: "linked", Text: time.UnixMilli(linked).Local().Format("02.01.2006 15:04")})
	}
	return append(items, menu.Item{Key: "address-title", Role: menu.RoleSection, Apart: true, Text: lang.T(lang.HomeAddress)},
		menu.Item{Key: "address", Text: d.Host, Icon: "copy", Flash: lang.T(lang.HomeCopied), Do: func() { menu.Copy(d.Host) }})
}

func pairMenu(c *mine.Circle, d mine.Device, linked int64) []menu.Item {
	r := c.Rules(d.Host)
	save := func(key string, next mine.PairRules) {
		if err := c.SetRules(d.Host, next); err != nil {
			menu.Get().Blink(key)
		}
	}
	items := deviceDetails(c, d, linked)
	return append(items,
		menu.Item{Key: "settings-title", Role: menu.RoleSection, Apart: true, Text: lang.T(lang.SyncTitle)},
		menu.Item{Key: "cards", Text: lang.T(lang.SyncCards), State: menu.SwitchOf(r.Contacts != mine.Disabled), Do: func() {
			next := c.Rules(d.Host)
			if next.Contacts == mine.Disabled {
				next.Contacts = mine.Automatic
			} else {
				next.Contacts = mine.Disabled
			}
			save("cards", next)
		}},
		menu.Item{Key: "appearance", Text: lang.T(lang.GhostLook), State: menu.SwitchOf(!r.NoAppearance), Do: func() {
			next := c.Rules(d.Host)
			next.NoAppearance = !r.NoAppearance
			save("appearance", next)
		}},
		menu.Item{Key: "voice", Text: lang.T(lang.GhostVoice), State: menu.SwitchOf(!r.NoVoice), Do: func() {
			next := c.Rules(d.Host)
			next.NoVoice = !r.NoVoice
			save("voice", next)
		}},
		menu.Item{Key: "remove", Apart: true, Text: lang.T(lang.HomeDelete), Danger: true, Confirm: lang.T(lang.HomeDeleteForever), Do: func() {
			if err := c.Remove(d.Key); err != nil {
				menu.Get().Blink("remove")
			}
		}}, menu.BackItem(), menu.CloseItem())
}
