package home_test

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/svanichkin/say/core/home"
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/ui"
)

func TestZZRealProbe(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "dan.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:DAN\nN:Higgins;Daniel;;;\nFN:Daniel Higgins\nitem1.URL:say:[201::1]\nEND:VCARD\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "p.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:P\nFN:paHoaMoon\nitem1.URL:say:[201::2]\nEND:VCARD\n"), 0o644)
	a := home.New(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	ui.SetPixelMode()
	ui.ShotSetup()
	ui.SetHome(a.Root, a.Paste, func() {})
	menu.Get().Show(true)
	defer func() { ui.SetHome(nil, nil, nil); menu.Get().Show(false) }()
	pressKeys(t, '\r') // Contacts: our card chosen, its card at the right
	in := gui.Input{Accents: ui.Accents, Chat: ui.ChatAccent, Brick: ui.BrickColour, Seeds: ui.FrameSeeds}
	img, err := gui.Shot(ui.Shot(130, 34), 130, 34, 16, 32, in, true)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := os.Create("/private/tmp/claude-502/-Users-alien-Vault-Projects-Self-Golang-Say-say/7dd2794c-cba7-4399-8602-4b2411a0b483/scratchpad/real.png")
	png.Encode(f, img)
	f.Close()
}
