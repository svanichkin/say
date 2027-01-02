package menus

import (
	"fmt"
	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/ghost"
	"github.com/svanichkin/saycore/prefs"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/mine"
)

// PairingCode filters camera results before dismissing the scanner.
func PairingCode(link string) bool {
	_, _, ok := mine.ParseInvitation(link)
	return ok
}

func PairingHint() string        { return lang.T(lang.SyncAim) }
func PairingCameraError() string { return lang.T(lang.HomePhotoNoCamera) }

// ScannedPair accepts only device invitations, never arbitrary camera URLs.
func ScannedPair(link string) bool {
	a, err := theMenu()
	return err == nil && a.openPair(link)
}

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
	if menuApp == nil {
		return
	}
	store := menuApp.Store()
	appearance := prefs.Store{Groups: map[string]prefs.Group{"mask": ghost.MaskPreference()}, Refresh: menu.Refresh}
	if facePreference.Read != nil {
		appearance.Groups["face"] = facePreference
		go applySharedLook()
	}
	voice := prefs.Store{Groups: map[string]prefs.Group{"voices": ghost.VoicePreference()}, Refresh: menu.Refresh}
	store.SharePreferences(contacts.Preferences{
		General: menuPreferences(), Appearance: appearance,
		Voice: voice,
		Lock:  &prefs.Lock, Changes: prefs.Changes,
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
	classic := a.classicLook()
	var items []menu.Item
	if !classic {
		items = append(items, menu.Item{Key: "devices", Role: menu.RoleSection, Text: lang.T(lang.SyncDevices)})
	}
	items = append(items, deviceRows(c, st.Devices, sn.Self, store.DeviceName(), classic)...)
	if n := store.PendingRenewals(); n > 0 {
		items = append(items, menu.Item{Key: "renewals", Text: lang.T(lang.SyncRenewals, n)})
	}
	add := menu.Item{Key: "+", Act: menu.ActAdd, Bottom: true, Name: lang.T(lang.SyncAnother), Open: a.addDeviceMenu}
	if !classic {
		items = append(items, add)
	}
	// Keep a request visible if we returned from the invitation page.
	if st.Pending != nil {
		items = append(items, approvalItems(st.Pending)...)
	}
	if !classic {
		items = append(items, menu.Item{Key: "sync-title", Role: menu.RoleSection, Text: lang.T(lang.SyncTitle), Apart: true})
	}
	for _, option := range []struct {
		key   string
		label lang.Key
		group contacts.SyncGroup
	}{
		{"cards", lang.SyncCards, contacts.SyncContacts}, {"appearance", lang.GhostLook, contacts.SyncAppearance}, {"voice", lang.GhostVoice, contacts.SyncVoice},
	} {
		on := store.SyncEnabled(option.group)
		items = append(items, menu.Item{Key: option.key, Text: lang.T(option.label), Apart: classic && option.group == contacts.SyncContacts, State: menu.SwitchOf(on), Do: func() {
			if err := store.SetSyncEnabled(option.group, !on); err != nil {
				menu.Get().Blink(option.key)
			}
			a.Changed()
		}})
	}
	if classic {
		// The classic footer is the uninterrupted group of bottom actions.
		items = append(items, add)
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
	return a.pairingOptions(a.Store().Circle(), runtime.GOOS == "ios" || runtime.GOOS == "darwin")
}

func (a *homeApp) pairingOptions(c *mine.Circle, canScan bool) []menu.Item {
	if c == nil {
		return []menu.Item{{Key: "offline", Text: lang.T(lang.SyncFailed)}, menu.BackItem(), menu.CloseItem()}
	}
	st := c.Status()
	var items []menu.Item
	a.mu.Lock()
	link := a.pairLink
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
		items = append(items, menu.Item{Key: "qr-title", Role: menu.RoleSection, Text: lang.T(lang.SyncByQR)})
		if canScan {
			field := &menu.Field{Placeholder: lang.T(lang.SyncScan), Submit: func(s string) { a.openPair(s) }}
			scan := menu.Item{Key: "scan", Icon: "scan-qr", Text: lang.T(lang.SyncScan)}
			if runtime.GOOS == "darwin" && a.classicLook() {
				// The selected row owns the preview above this menu.
				scan.Camera, scan.Whole = true, true
			} else if runtime.GOOS == "ios" && a.classicLook() {
				// The classic phone window has no native navigation stack.
				field.Choose = "pairing"
				scan.Field = field
			} else {
				scan.Open = func() []menu.Item {
					return []menu.Item{{Key: "pair-camera", Field: field}, menu.BackItem(), menu.CloseItem()}
				}
			}
			items = append(items, scan)
		}
		items = append(items,
			a.pairingQRPage(c),
			menu.Item{Key: "code-title", Role: menu.RoleSection, Apart: true, Text: lang.T(lang.SyncByCode)},
		)
		copyCode := a.pairingCodeAction(c)
		entry := menu.Item{Key: "enter-code", Field: &menu.Field{
			Placeholder: lang.T(lang.SyncEntry), Typed: true,
			Preview: func(code string) {
				if mine.InvitationCodeReady(code) {
					a.checkPairCode(code)
				}
			},
			Submit: a.checkPairCode,
		}}
		if a.classicLook() {
			copyCode.Text, copyCode.Icon = "", ""
			copyCode.Act, copyCode.Bottom = menu.ActCopy, true
			items = append(items, entry, copyCode)
		} else {
			items = append(items, copyCode, entry)
		}
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

func (a *homeApp) checkPairCode(code string) {
	if code != "" && !a.openPair(mine.InvitationFromCode(code)) {
		menu.Get().Flash("enter-code", lang.T(lang.SyncInvalidCode))
	}
}

// Resolve only on activation. Copy and share reuse the current invitation.
func (a *homeApp) pairingCodeAction(c *mine.Circle) menu.Item {
	code := func() string {
		a.pairPreview.Lock()
		a.pairPreview.tag = ""
		link := c.Status().Link
		if link == "" {
			c.Invite()
			link = c.Status().Link
		}
		a.pairPreview.Unlock()
		text := mine.InvitationCode(link)
		if text == "" {
			menu.Get().Flash("copy-code", lang.T(lang.SyncFailed))
		}
		return text
	}
	it := menu.Item{Key: "copy-code", Text: lang.T(lang.SyncCopyCode), Icon: "copy", Flash: lang.T(lang.HomeCopied), Do: func() {
		if text := code(); text != "" {
			menu.Copy(text)
		}
	}}
	if !a.classicLook() {
		it.Link = code
	}
	return it
}

// Moving focus away revokes only a link made for this preview.
// A separately copied code remains valid.
type pairingPreview struct {
	sync.Mutex
	tag string
}

func (a *homeApp) pairingQRPage(c *mine.Circle) menu.Item {
	page := menu.Item{Key: "invite", Text: lang.T(lang.SyncShowQR)}
	if !a.classicLook() {
		page.Enter, page.Leave = c.Invite, c.CancelInvite
		page.Open = func() []menu.Item {
			content := menu.Item{Key: "offline", Text: lang.T(lang.SyncFailed)}
			if link := c.Status().Link; link != "" {
				content = qrItem(qrTag(link))
			}
			return []menu.Item{content, menu.BackItem(), menu.CloseItem()}
		}
		return page
	}
	page.HoverQR = true
	if link := c.Status().Link; link != "" {
		page.QRTag = qrTag(link)
	}
	p := &a.pairPreview
	page.Hover = func() {
		p.Lock()
		defer p.Unlock()
		if c.Status().Link == "" {
			c.Invite()
			if link := c.Status().Link; link != "" {
				p.tag = qrTag(link)
			}
		}
	}
	page.Unhover = func() {
		p.Lock()
		defer p.Unlock()
		if p.tag != "" && p.tag == qrTag(c.Status().Link) {
			c.CancelInvite()
		}
		p.tag = ""
	}
	return page
}

func deviceTitle(d mine.Device) string {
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

func deviceRows(c *mine.Circle, devices []mine.Device, self, name string, classic bool) []menu.Item {
	var joined int64
	for _, d := range devices {
		if d.Host == self {
			joined = d.JoinedAt
			break
		}
	}
	if name == "" {
		name = lang.T(lang.HomeDevice)
	}
	items := []menu.Item{{Key: "self", Text: name}}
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
		items = append(items, menu.Item{Key: "device:" + d.Key, Text: title, Open: func() []menu.Item { return pairMenu(c, d, linked, classic) }})
	}
	return items
}

func deviceDetails(d mine.Device, linked int64, classic bool) []menu.Item {
	var items []menu.Item
	add := func(section string, title lang.Key, key, value string) {
		if !classic {
			items = append(items, menu.Item{Key: section, Role: menu.RoleSection, Apart: len(items) > 0, Text: lang.T(title)})
		}
		row := menu.Item{Key: key, Text: value}
		// Classic device links are selectable, read-only values.
		if classic || key == "address" {
			row.Icon, row.Flash = "copy", lang.T(lang.HomeCopied)
			row.Do = func() { menu.Copy(value) }
		}
		items = append(items, row)
	}
	add("label-title", lang.HomeLabel, "device-name", deviceTitle(d))
	if d.System != "" {
		add("os-title", lang.SyncOS, "system", strings.TrimSpace(d.System+" "+d.Version))
	}
	if linked > 0 {
		add("linked-title", lang.SyncLinked, "linked", time.UnixMilli(linked).Local().Format("02.01.2006 15:04"))
	}
	add("address-title", lang.HomeAddress, "address", d.Host)
	return items
}

func pairMenu(c *mine.Circle, d mine.Device, linked int64, classic bool) []menu.Item {
	remove := deleteItem(func() {
		if err := c.Remove(d.Key); err != nil {
			menu.Get().Blink("remove")
		}
	})
	remove.Key = "remove"
	if !classic {
		remove.Act, remove.Bottom = "", false
		remove.Text, remove.Apart = lang.T(lang.HomeDelete), true
	}
	return append(deviceDetails(d, linked, classic), remove, menu.BackItem(), menu.CloseItem())
}
