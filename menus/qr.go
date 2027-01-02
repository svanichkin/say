package menus

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"strings"

	"github.com/skip2/go-qrcode"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// MenuQR tells the screens to display the image without portrait effects.
const MenuQR = "menu:qr"
const inviteQRPrefix = "invite:"

func qrTag(link string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(link))) }

func qrItem(tag string) menu.Item {
	return menu.Item{Key: "qr", Text: "QR", Picture: true, Avatar: &menu.Avatar{UID: MenuQR, Tag: tag}}
}

// Resolve only a link as it is now, of the requested kind: an invitation
// any active link's, the pairing the circle's. The menu and the image cache
// hold no copy of a secret in their keys.
func (a *homeApp) qrLink(tag string) string {
	var link string
	if digest, invite := strings.CutPrefix(tag, inviteQRPrefix); invite {
		tag = digest
		link = a.inviteQRLink(digest)
	} else if circle := a.Store().Circle(); circle != nil {
		link = circle.Status().Link
	}
	if link == "" || qrTag(link) != tag {
		return ""
	}
	return link
}

func (a *homeApp) qrPicture(tag string) []byte {
	if link := a.qrLink(tag); link != "" {
		return qrPNG(link)
	}
	return nil
}

// QRModules encodes the active link directly for a terminal. The landing
// page accepts the same Braille fragment as a copied link, without % escapes.
func QRModules(tag string, maxSide int) [][]bool {
	a, err := theMenu()
	if err != nil || tag == "" {
		return nil
	}
	link := a.qrLink(tag)
	if link == "" {
		return nil
	}
	return terminalModules(link, maxSide)
}

func terminalModules(link string, maxSide int) [][]bool {
	candidates := []string{link}
	if strings.HasPrefix(link, InvitePage+"#") {
		if raw, err := url.PathUnescape(link); err == nil {
			candidates[0] = raw
			// As in passInvitation, only the optional display name may be omitted.
			if ds, pass, err := contacts.ParseInviteTargets(raw); err == nil && len(ds) > 0 {
				if short := passLink("", ds[0], pass, nil, ds[1:]...); short != "" && short != raw {
					candidates = append(candidates, short)
				}
			}
		}
	}
	var best *qrcode.QRCode
	for _, candidate := range candidates {
		for _, level := range []qrcode.RecoveryLevel{qrcode.Medium, qrcode.Low} {
			code, err := qrcode.New(candidate, level)
			if err != nil {
				continue
			}
			if best == nil || code.VersionNumber < best.VersionNumber {
				best = code
			}
			// Version 1 has 21 modules plus a four-module border on both sides.
			if 17+4*code.VersionNumber+8 <= maxSide {
				return code.Bitmap()
			}
		}
	}
	if best != nil {
		return best.Bitmap()
	}
	return nil
}

// inviteQRLink is the QR's link of the active invitation whose digest is
// digest ("": none such, or no one may call us).
func (a *homeApp) inviteQRLink(digest string) string {
	if a.noOneCalls() {
		return ""
	}
	st := a.Store()
	for _, in := range st.Invitations() {
		if !in.Active {
			continue
		}
		if pass := st.InvitationSecret(in.ID); pass != nil {
			if link := a.passInvitation(true, pass); link != "" && qrTag(link) == digest {
				return link
			}
		}
	}
	return ""
}

// qrCode is link's code (nil: too long for any). An invitation to many
// devices outgrows the usual correction level: then the lowest one.
func qrCode(link string) *qrcode.QRCode {
	for _, level := range []qrcode.RecoveryLevel{qrcode.Medium, qrcode.Low} {
		if code, err := qrcode.New(link, level); err == nil {
			return code
		}
	}
	return nil
}

// Keep the encoder's four-module quiet zone and square pixels.
func qrPNG(link string) []byte {
	code := qrCode(link)
	if code == nil {
		return nil
	}
	data, _ := code.PNG(-8)
	return data
}
