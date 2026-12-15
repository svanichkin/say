//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/desk/model"
)

// On a session's bus and a display of the test's own (SAY_BUS): Say started
// again shows the window of the one running, started with a say: link gives
// it the link; the panel's icon tells its menu, and what is chosen there is
// done.
func TestBus(t *testing.T) {
	const link = "say://⠜⡏⠚⣽⡯⠒⡋⣞⡫⣽⡿⣩⢇⠍⠤⢷"
	switch os.Getenv("SAY_BUS") {
	case "":
		t.Skip("SAY_BUS: a session's bus to try it on")
	case "again":
		if !Reopen("", "") || Reopen("/another/config.json", "") {
			os.Exit(3)
		}
		os.Exit(0)
	case "link":
		if !Reopen("", link) {
			os.Exit(3)
		}
		os.Exit(0)
	}
	told := make(chan string, 4)
	hear := func(want string) {
		t.Helper()
		select {
		case got := <-told:
			if got != want {
				t.Errorf("told %q, not %q", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%q not told", want)
		}
	}
	if Reopen("", "") {
		t.Fatal("Say is running here before it has started")
	}
	OnAgain(func() { told <- "again" })
	OnOpen(func(s string) { told <- s })
	time.Sleep(300 * time.Millisecond)
	start := func(how string) {
		t.Helper()
		again := exec.Command(os.Args[0], "-test.run", "TestBus")
		again.Env = append(os.Environ(), "SAY_BUS="+how)
		if out, err := again.CombinedOutput(); err != nil {
			t.Fatalf("started again (%s): %v %s", how, err, out)
		}
	}
	start("again")
	hear("again")
	start("link")
	hear(link)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 36, 36))); err != nil {
		t.Fatal(err)
	}
	Tray(true, b.Bytes(), func() { told <- "open" }, []model.Own{{Key: "open", Text: "Open Say"}, {Key: "quit", Text: "Quit", Do: func() { told <- "quit" }}})
	do(func() {})
	time.Sleep(300 * time.Millisecond)
	ask := func(path, method string, args ...string) string {
		t.Helper()
		out, err := exec.Command("gdbus", append([]string{"call", "--session", "--dest", baseID, "--object-path", path, "--method", method}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v %s", method, err, out)
		}
		return string(out)
	}
	if got := ask("/MenuBar", "com.canonical.dbusmenu.GetLayout", "0", "--", "-1", "[]"); !strings.Contains(got, "Open Say") || !strings.Contains(got, "Quit") {
		t.Errorf("the menu: %s", got)
	}
	if got := ask("/StatusNotifierItem", "org.freedesktop.DBus.Properties.GetAll", "org.kde.StatusNotifierItem"); !strings.Contains(got, "/MenuBar") {
		t.Errorf("the icon: %s", got)
	}
	ask("/StatusNotifierItem", "org.kde.StatusNotifierItem.Activate", "0", "0")
	hear("open")
	ask("/MenuBar", "com.canonical.dbusmenu.Event", "2", "clicked", "<0>", "0")
	hear("quit")
	Tray(false, nil, nil, nil)
	do(func() {})
}
