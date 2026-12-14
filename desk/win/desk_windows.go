//go:build windows

package win

import (
	"syscall"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/skin"
)

// NewTray is Say's icon as the desk's tray (skin.Tray), the same in either
// look: a click does open (Say's window in the look in use), a right click
// lists own (Open Say, Quit); the model changed: Say's window drawn again.
func NewTray(open func(), own []model.Own) skin.Tray { return iconTray{open, own} }

type iconTray struct {
	open func()
	own  []model.Own
}

func (t iconTray) Start() {
	open := t.open
	HandleTray(func() { go open() }, t.own) // off the window's thread: it may wait for it
}

func (iconTray) Stop()    {}
func (iconTray) Changed() { Changed() }
func (iconTray) Close()   {}

// At is the keys of the menu's column Say's window shows (nil: it is not on
// the screen): the other look goes on from there.
func At() []string {
	got := make(chan []string, 1)
	do(func() {
		if !wnd.shown || wnd.m == nil {
			got <- nil
			return
		}
		cs := wnd.m.Columns()
		got <- append([]string{}, cs[len(cs)-1].Keys...)
	})
	return <-got
}

// Restore resumes the menu where the other look was left.
func Restore(state model.Navigation) {
	do(func() {
		if wnd.m != nil {
			if nav.way.Restore(state) && state.Editing {
				restoreEdit(state)
			}
		}
	})
}

// ChooseFile shows Windows' chooser of files of a kind ("image": pictures;
// "": any) over Say's window and gives the path chosen to done (not called:
// none chosen).
func ChooseFile(kind string, done func(path string)) {
	if kind == "folder" {
		chooseFolder(done)
		return
	}
	do(func() {
		filter := "*.*\x00*.*\x00\x00"
		if kind == "image" {
			filter = "*.jpg; *.jpeg; *.png; *.heic\x00*.jpg;*.jpeg;*.png;*.heic\x00\x00"
		}
		buf := make([]uint16, 1024)
		f := syscall.StringToUTF16(filter)
		ofn := openFileName{Owner: wnd.main, Filter: &f[0], File: &buf[0], MaxFile: uint32(len(buf)),
			Flags: ofnExplorer | ofnFileMustExist | ofnPathMustExist}
		ofn.StructSize = uint32(unsafe.Sizeof(ofn))
		if call(pGetOpenFileName, ptr(&ofn)) == 0 {
			return
		}
		path := syscall.UTF16ToString(buf)
		go done(path)
	})
}

// notify shows Windows' notification from Say's icon (a call coming in
// while the window is not in front): its title, its text.
func notify(title, body string) {
	if !tray.on {
		return
	}
	nid := notifyIconData{Wnd: runner, ID: 1, Flags: nifInfo, InfoFlags: niifInfo}
	nid.Size = uint32(unsafe.Sizeof(nid))
	copy(nid.InfoTitle[:63], syscall.StringToUTF16(title))
	copy(nid.Info[:255], syscall.StringToUTF16(body))
	call(pShellNotifyIcon, nimModify, ptr(&nid))
}

// chooseFolder is Windows' chooser of folders; the path chosen goes to done
// (none: nothing).
func chooseFolder(done func(path string)) {
	do(func() {
		call(pCoInitializeEx, 0, coinitApartment) // the new dialog's COM, on the window's thread (again: nothing)
		name := make([]uint16, 260)
		bi := browseInfo{Owner: wnd.main, DisplayName: &name[0], Flags: bifReturnOnlyFSDirs | bifNewDialogStyle}
		pidl := call(pSHBrowseForFolder, ptr(&bi))
		if pidl == 0 {
			return
		}
		defer call(pCoTaskMemFree, pidl)
		buf := make([]uint16, 1024)
		if call(pSHGetPathFromIDList, pidl, ptr(&buf[0])) == 0 {
			return
		}
		path := syscall.UTF16ToString(buf)
		go done(path)
	})
}
