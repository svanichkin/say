//go:build windows

package win

import (
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// say: links on Windows: the scheme is this user's (HKCU\Software\Classes\
// say), its command this Say.exe with the link; a Say started so while
// another runs gives the link to it (Reopen: WM_COPYDATA to its runner) and
// ends.

const (
	wmCopyData = 0x004A
	linkData   = 0x5341594C // "SAYL": a say: link in WM_COPYDATA
)

type copyData struct {
	data uintptr
	size uint32
	ptr  uintptr
}

var (
	openMu sync.Mutex
	opened func(string)
)

// OnOpen gives f the say: links another Say started with hands over.
func OnOpen(f func(link string)) {
	openMu.Lock()
	opened = f
	openMu.Unlock()
}

// copied is a WM_COPYDATA's link (the runner's message), handed to OnOpen's.
func copied(lp uintptr) {
	cd := (*copyData)(unsafe.Pointer(lp))
	if cd.data != linkData || cd.size == 0 || cd.size > 4096 {
		return
	}
	link := string(unsafe.Slice((*byte)(unsafe.Pointer(cd.ptr)), cd.size))
	openMu.Lock()
	f := opened
	openMu.Unlock()
	if f != nil {
		go f(link)
	}
}

// sendLink gives the runner w the link (true: it took it).
func sendLink(w uintptr, link string) bool {
	b := []byte(link)
	cd := copyData{data: linkData, size: uint32(len(b)), ptr: uintptr(unsafe.Pointer(&b[0]))}
	return call(pSendMessage, w, wmCopyData, 0, uintptr(unsafe.Pointer(&cd))) != 0
}

// ClaimLinks makes say: links this Say's: the scheme in the user's classes,
// written at each start (the program may have moved).
func ClaimLinks() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	set := func(path, name, value string) error {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\say`+path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		return k.SetStringValue(name, value)
	}
	for _, v := range [][3]string{
		{"", "", "URL:Say"},
		{"", "URL Protocol", ""},
		{`\DefaultIcon`, "", `"` + exe + `",0`},
		{`\shell\open\command`, "", `"` + exe + `" "%1"`},
	} {
		if err := set(v[0], v[1], v[2]); err != nil {
			return err
		}
	}
	return nil
}
