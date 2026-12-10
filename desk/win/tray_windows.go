//go:build windows

package win

import (
	"bytes"
	"image"
	"image/draw"
	_ "image/png"
	"syscall"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
)

// Say's icon in the notification area: a click does what the look in use
// does (Say's window shown), a right click shows its own items (Open Say,
// Quit) as Windows' menu.

var tray struct {
	on    bool
	icon  uintptr
	click func()
	own   []model.Own
}

// Tray puts Say's icon (a PNG) in the notification area, or takes it away.
func Tray(on bool, png []byte) {
	do(func() {
		if png != nil {
			if img, _, err := image.Decode(bytes.NewReader(png)); err == nil {
				if tray.icon != 0 {
					call(pDestroyIcon, tray.icon)
				}
				tray.icon = iconOf(img)
			}
		}
		nid := notifyIconData{Wnd: runner, ID: 1, Flags: nifMsg | nifIcon | nifTip, CallbackMessage: wmTray, Icon: tray.icon}
		nid.Size = uint32(unsafe.Sizeof(nid))
		copy(nid.Tip[:127], syscall.StringToUTF16("Say"))
		switch {
		case on && !tray.on:
			call(pShellNotifyIcon, nimAdd, ptr(&nid))
		case on:
			call(pShellNotifyIcon, nimModify, ptr(&nid))
		case tray.on:
			call(pShellNotifyIcon, nimDelete, ptr(&nid))
		}
		tray.on = on
	})
}

// HandleTray: a click on the icon does click; its right click lists own.
func HandleTray(click func(), own []model.Own) {
	do(func() { tray.click, tray.own = click, own })
}

func trayMessage(m uint32) {
	switch m {
	case wmLButtonUp:
		if tray.click != nil {
			tray.click()
		}
	case wmRButtonUp, wmContextMenu:
		menu := call(pCreatePopupMenu)
		for i, o := range tray.own {
			call(pAppendMenu, menu, mfString, uintptr(i+1), uintptr(unsafe.Pointer(utf16(o.Text))))
		}
		var p point
		call(pGetCursorPos, ptr(&p))
		call(pSetForegroundWindow, runner) // the menu closes as it is left (Windows' own rule)
		i := int(call(pTrackPopupMenu, menu, tpmReturnCmd|tpmRightBtn, uintptr(p.X), uintptr(p.Y), 0, runner, 0))
		call(pDestroyMenu, menu)
		if i > 0 && i <= len(tray.own) && tray.own[i-1].Do != nil {
			go tray.own[i-1].Do() // off the window's thread: it may wait for it
		}
	}
}

// iconOf is img as Windows' icon: its pixels with their alpha (32 bits),
// the mask all drawn.
func iconOf(img image.Image) uintptr {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	color := dibOf(rgba)
	mask := call(pCreateBitmap, uintptr(w), uintptr(h), 1, 1, 0)
	ii := iconInfo{IsIcon: 1, Mask: mask, Color: color}
	icon := call(pCreateIconIndirect, ptr(&ii))
	call(pDeleteObject, color)
	call(pDeleteObject, mask)
	return icon
}

// dibOf is img as a 32-bit top-down bitmap of Windows' (BGRA, the alpha
// multiplied in, as icons and AlphaBlend want it).
func dibOf(img *image.RGBA) uintptr {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp := call(pCreateDIBSection, 0, ptr(&bi), 0, ptr(&bits), 0, 0)
	if bmp == 0 || bits == nil {
		return bmp
	}
	out := unsafe.Slice((*byte)(bits), w*h*4)
	for i := 0; i < w*h; i++ {
		r, g, b, a := img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3]
		out[i*4] = byte(int(b) * int(a) / 255)
		out[i*4+1] = byte(int(g) * int(a) / 255)
		out[i*4+2] = byte(int(r) * int(a) / 255)
		out[i*4+3] = a
	}
	return bmp
}
