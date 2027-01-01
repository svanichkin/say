package menus

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/skip2/go-qrcode"
	"github.com/svanichkin/say/menus/menu"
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
func (a *homeApp) qrPicture(tag string) []byte {
	var link string
	if digest, invite := strings.CutPrefix(tag, inviteQRPrefix); invite {
		tag = digest
		link = a.inviteQRLink(digest)
	} else if circle := a.Store().Circle(); circle != nil {
		link = circle.Status().Link
	}
	if link == "" || qrTag(link) != tag {
		return nil
	}
	return qrPNG(link)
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
