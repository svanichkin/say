package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

func TestOpenInviteCounter(t *testing.T) {
	startMenu(t)
	app, err := api.TheApp()
	if err != nil {
		t.Fatal(err)
	}
	st := app.Store()
	st.SetSelf("200::1")
	id, err := st.CreateInvitation("Group", 3, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	cards := menus.InviteCards()
	if len(cards) != 1 {
		t.Fatalf("expected one invitation, got %d", len(cards))
	}
	link := cards[0]
	secret := st.InvitationSecret(id)
	if !homeModel().Open([]string{"invite", link.Key}, true) {
		t.Fatal("open")
	}
	waitText := func(want string, end time.Time) {
		t.Helper()
		for {
			screen := strings.Join(rowsOf(homeANSI(165, 43), 43, 165), "\n")
			if strings.Contains(screen, want) {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("missing %q on %s", want, screen)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	for i, host := range []string{"201::2", "201::3"} {
		_, accept := st.AdmitCall(host, func(p []byte) bool { return bytes.Equal(p, secret) })
		if accept == nil || !accept() {
			t.Fatal(host)
		}
		waitText(lang.T(lang.InviteCountOf, i+1, 3), time.Now().Add(1500*time.Millisecond))
	}
	waitText(lang.T(lang.InviteExpired), time.Unix(link.Expires, 0).Add(2*time.Second))
	waitText(lang.T(lang.InviteCountOf, 2, 3), time.Now().Add(time.Second))
	layout := readHomeLayout(homeModel())
	for _, it := range layout.stack[len(layout.stack)-1].items {
		if it.Key == "copy" || it.Key == "share" || it.QRTag != "" {
			t.Fatalf("expired invitation still offers %q", it.Key)
		}
	}
}
