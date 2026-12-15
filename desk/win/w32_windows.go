//go:build windows

package win

import (
	"image"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The few Win32 calls the window and the tray make, as Windows names them.

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	comctl32 = windows.NewLazySystemDLL("comctl32.dll")
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	uxtheme  = windows.NewLazySystemDLL("uxtheme.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")

	pRegisterClassEx         = user32.NewProc("RegisterClassExW")
	pCreateWindowEx          = user32.NewProc("CreateWindowExW")
	pDefWindowProc           = user32.NewProc("DefWindowProcW")
	pDestroyWindow           = user32.NewProc("DestroyWindow")
	pShowWindow              = user32.NewProc("ShowWindow")
	pSetFocus                = user32.NewProc("SetFocus")
	pSetParent               = user32.NewProc("SetParent")
	pSetWindowRgn            = user32.NewProc("SetWindowRgn")
	pSetWindowPos            = user32.NewProc("SetWindowPos")
	pSetCapture              = user32.NewProc("SetCapture")
	pReleaseCapture          = user32.NewProc("ReleaseCapture")
	pScreenToClient          = user32.NewProc("ScreenToClient")
	pMessageBeep             = user32.NewProc("MessageBeep")
	pSetForegroundWindow     = user32.NewProc("SetForegroundWindow")
	pGetMessage              = user32.NewProc("GetMessageW")
	pTranslateMessage        = user32.NewProc("TranslateMessage")
	pDispatchMessage         = user32.NewProc("DispatchMessageW")
	pIsDialogMessage         = user32.NewProc("IsDialogMessageW")
	pPostMessage             = user32.NewProc("PostMessageW")
	pSendMessage             = user32.NewProc("SendMessageW")
	pSetWindowText           = user32.NewProc("SetWindowTextW")
	pGetWindowText           = user32.NewProc("GetWindowTextW")
	pGetWindowTextLength     = user32.NewProc("GetWindowTextLengthW")
	pMoveWindow              = user32.NewProc("MoveWindow")
	pGetClientRect           = user32.NewProc("GetClientRect")
	pInvalidateRect          = user32.NewProc("InvalidateRect")
	pBeginPaint              = user32.NewProc("BeginPaint")
	pEndPaint                = user32.NewProc("EndPaint")
	pFillRect                = user32.NewProc("FillRect")
	pLoadCursor              = user32.NewProc("LoadCursorW")
	pLoadIcon                = user32.NewProc("LoadIconW")
	pCreatePopupMenu         = user32.NewProc("CreatePopupMenu")
	pAppendMenu              = user32.NewProc("AppendMenuW")
	pTrackPopupMenu          = user32.NewProc("TrackPopupMenu")
	pMessageBox              = user32.NewProc("MessageBoxW")
	pGetWindowRect           = user32.NewProc("GetWindowRect")
	pDestroyMenu             = user32.NewProc("DestroyMenu")
	pGetCursorPos            = user32.NewProc("GetCursorPos")
	pEnableWindow            = user32.NewProc("EnableWindow")
	pGetFocus                = user32.NewProc("GetFocus")
	pGetDpiForWindow         = user32.NewProc("GetDpiForWindow")
	pSetScrollInfo           = user32.NewProc("SetScrollInfo")
	pCreateIconIndirect      = user32.NewProc("CreateIconIndirect")
	pDestroyIcon             = user32.NewProc("DestroyIcon")
	pIsWindowVisible         = user32.NewProc("IsWindowVisible")
	pSetTimer                = user32.NewProc("SetTimer")
	pKillTimer               = user32.NewProc("KillTimer")
	pSystemParametersInfo    = user32.NewProc("SystemParametersInfoForDpi")
	pGetSysColorBrush        = user32.NewProc("GetSysColorBrush")
	pGetSysColor             = user32.NewProc("GetSysColor")
	pSetWindowLongPtr        = user32.NewProc("SetWindowLongPtrW")
	pCallWindowProc          = user32.NewProc("CallWindowProcW")
	pGetParent               = user32.NewProc("GetParent")
	pGetDlgCtrlID            = user32.NewProc("GetDlgCtrlID")
	pDrawText                = user32.NewProc("DrawTextW")
	pIsIconic                = user32.NewProc("IsIconic")
	pCreateFontIndirect      = gdi32.NewProc("CreateFontIndirectW")
	pDeleteObject            = gdi32.NewProc("DeleteObject")
	pSelectObject            = gdi32.NewProc("SelectObject")
	pCreateDIBSection        = gdi32.NewProc("CreateDIBSection")
	pCreateBitmap            = gdi32.NewProc("CreateBitmap")
	pStretchDIBits           = gdi32.NewProc("StretchDIBits")
	pSetBkMode               = gdi32.NewProc("SetBkMode")
	pSetTextColor            = gdi32.NewProc("SetTextColor")
	pSetStretchBltMode       = gdi32.NewProc("SetStretchBltMode")
	pShellNotifyIcon         = shell32.NewProc("Shell_NotifyIconW")
	pInitCommonControlsEx    = comctl32.NewProc("InitCommonControlsEx")
	pImageListCreate         = comctl32.NewProc("ImageList_Create")
	pImageListDraw           = comctl32.NewProc("ImageList_Draw")
	pImageListDestroy        = comctl32.NewProc("ImageList_Destroy")
	pImageListRemove         = comctl32.NewProc("ImageList_Remove")
	pImageListReplaceIcon    = comctl32.NewProc("ImageList_ReplaceIcon")
	pGetOpenFileName         = comdlg32.NewProc("GetOpenFileNameW")
	pSHBrowseForFolder       = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDList     = shell32.NewProc("SHGetPathFromIDListW")
	pCoInitializeEx          = ole32.NewProc("CoInitializeEx")
	pCoTaskMemFree           = ole32.NewProc("CoTaskMemFree")
	pGetModuleHandle         = kernel32.NewProc("GetModuleHandleW")
	pSetWindowTheme          = uxtheme.NewProc("SetWindowTheme")
	pDwmSetWindowAttribute   = dwmapi.NewProc("DwmSetWindowAttribute")
	pCreateSolidBrush        = gdi32.NewProc("CreateSolidBrush")
	pCreateDIBPatternBrushPt = gdi32.NewProc("CreateDIBPatternBrushPt")
	pSetBrushOrgEx           = gdi32.NewProc("SetBrushOrgEx")
	pGetViewportOrgEx        = gdi32.NewProc("GetViewportOrgEx")
	pCreatePen               = gdi32.NewProc("CreatePen")
	pCreateCompatibleDC      = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC                = gdi32.NewProc("DeleteDC")
	pGdiFlush                = gdi32.NewProc("GdiFlush")
	pCreateRoundRectRgn      = gdi32.NewProc("CreateRoundRectRgn")
	pSelectClipRgn           = gdi32.NewProc("SelectClipRgn")
	pRoundRect               = gdi32.NewProc("RoundRect")
	pGetDC                   = user32.NewProc("GetDC")
	pReleaseDC               = user32.NewProc("ReleaseDC")
	pBitBlt                  = gdi32.NewProc("BitBlt")
	pClientToScreen          = user32.NewProc("ClientToScreen")
	pIsZoomed                = user32.NewProc("IsZoomed")
	pMonitorFromWindow       = user32.NewProc("MonitorFromWindow")
	pMonitorFromRect         = user32.NewProc("MonitorFromRect")
	pGetMonitorInfo          = user32.NewProc("GetMonitorInfoW")
	pMoveToEx                = gdi32.NewProc("MoveToEx")
	pLineTo                  = gdi32.NewProc("LineTo")
	pEllipse                 = gdi32.NewProc("Ellipse")
	pDrawIconEx              = user32.NewProc("DrawIconEx")
	pDrawFocusRect           = user32.NewProc("DrawFocusRect")
)

type hwnd = uintptr

// Messages, styles and the rest, as the Windows headers have them.
const (
	wmDestroy        = 0x0002
	wmMove           = 0x0003
	wmSize           = 0x0005
	wmEnterSizeMove  = 0x0231
	wmExitSizeMove   = 0x0232
	wmPrintClient    = 0x0318
	wmSetFocus       = 0x0007
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmEraseBkgnd     = 0x0014
	wmShowWindow     = 0x0018
	wmSetFont        = 0x0030
	wmGetMinMaxInfo  = 0x0024
	wmNotify         = 0x004E
	wmKeyDown        = 0x0100
	wmChar           = 0x0102
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmHScroll        = 0x0114
	wmVScroll        = 0x0115
	wmCtlColorEdit   = 0x0133
	wmCtlColorBtn    = 0x0135
	wmCtlColorStat   = 0x0138
	wmMouseWheel     = 0x020A
	wmLButtonUp      = 0x0202
	wmLButtonDown    = 0x0201
	wmMouseMove      = 0x0200
	wmCaptureChanged = 0x0215
	wmRButtonUp      = 0x0205
	wmLButtonDblClk  = 0x0203
	wmContextMenu    = 0x007B
	wmDpiChanged     = 0x02E0
	wmApp            = 0x8000

	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsVScroll          = 0x00200000
	wsTabStop          = 0x00010000
	wsClipChildren     = 0x02000000
	wsClipSiblings     = 0x04000000

	swpNoSize, swpNoMove, swpShowWindow = 0x0001, 0x0002, 0x0040

	tbSetParent       = wmUser + 37
	wsBorder          = 0x00800000
	wsExClientEdge    = 0x00000200
	wsExControlParent = 0x00010000

	esAutoHScroll     = 0x0080
	bsPushButton      = 0x0000
	bsPushLike        = 0x1000
	esMultiline       = 0x0004
	esAutoVScroll     = 0x0040
	esReadOnly        = 0x0800
	emLineScroll      = 0x00B6
	srcCopy           = 0x00CC0020
	bsCheckBox        = 0x0002
	bsRadioButton     = 0x0004
	bsCommandLink     = 0x000E
	bsOwnerDraw       = 0x000B
	wmDrawItem        = 0x002B
	odsSelected       = 0x0001
	odsDisabled       = 0x0004
	odsFocus          = 0x0010
	odsNoFocusRect    = 0x0200
	dtLeft            = 0x0000
	dtCenter          = 0x0001
	dtVCenter         = 0x0004
	dtSingleLine      = 0x0020
	dtNoPrefix        = 0x0800
	dtCalcRect        = 0x0400
	ssNotify          = 0x0100
	dtWordBreak       = 0x0010
	dtEditControl     = 0x2000
	dtEndEllipsis     = 0x8000
	diNormal          = 0x0003
	psSolid           = 0
	colorHighlight    = 13
	lvmSetBkColor     = 0x1001
	lvmSetTextBkColor = 0x1026
	bsLeft            = 0x0100
	ssLeft            = 0x0000
	ssCenter          = 0x0001
	ssRight           = 0x0002
	ssBitmap          = 0x000E
	ssCenterImage     = 0x0200
	ssEndEllipsis     = 0x4000
	ssNoPrefix        = 0x0080
	tbsHorz           = 0x0000
	tbsNoTicks        = 0x0010
	tbsBoth           = 0x0008
	lbsNotify         = 0x0001
	lbsNoIntegral     = 0x0100
	lbsHasStrings     = 0x0040
	lbsOwnerFixed     = 0x0010
	swHide            = 0
	swMaximize        = 3
	swShow            = 5
	swRestore         = 9
	swShowNormal      = 1
	cwUseDefault      = 0x80000000
	idcArrow          = 32512
	idcSizeWE         = 32644
	colorWindow       = 5
	colorBtnFace      = 15
	colorGrayText     = 17
	colorWindowTxt    = 8
	transparent       = 1
	halftone          = 4

	bmGetCheck    = 0x00F0
	bmSetCheck    = 0x00F1
	bmSetImage    = 0x00F7
	bnClicked     = 0
	bcmSetNote    = 0x1609
	enChange      = 0x0300
	enKillFocus   = 0x0200
	emSetCue      = 0x1501
	emSetSel      = 0x00B1
	mbIconWarning = 0x30
	tbmGetPos     = 0x0400
	tbmSetPos     = 0x0405
	tbmSetRange   = 0x0406
	tbmSetPage    = 0x0415
	tbmSetLine    = 0x0417
	stmSetImage   = 0x0172
	imageBitmap   = 0
	imageIcon     = 1
	lbAddString   = 0x0180
	lbResetCont   = 0x0184
	lbSetCurSel   = 0x0186
	lbGetCurSel   = 0x0188
	lbSetItemH    = 0x01A0
	lbnSelChange  = 1
	idOK          = 1
	idCancel      = 2

	sbVert      = 1
	sifAll      = 0x17
	sbLineUp    = 0
	sbLineDown  = 1
	sbPageUp    = 2
	sbPageDown  = 3
	sbThumbTrk  = 5
	sbThumbPos  = 4
	sbTop       = 6
	sbBottom    = 7
	wheelDelta  = 120
	spiNCMetric = 0x0029

	mfString      = 0x0000
	mfGrayed      = 0x0001
	mfChecked     = 0x0008
	wmUser        = 0x0400
	mfSeparator   = 0x0800
	tpmReturnCmd  = 0x0100
	tpmRightAlign = 0x0008
	tpmRightBtn   = 0x0002

	nimAdd    = 0
	nimModify = 1
	nimDelete = 2
	nifMsg    = 0x01
	nifIcon   = 0x02
	nifTip    = 0x04
	nifInfo   = 0x10
	niifInfo  = 0x01

	iccStandard = 0x00004000 | 0x00000004 | 0x00000020 // standard, bar (trackbar), link

	dwmwaBackdrop = 38
	dwmsbtMain    = 2

	ofnFileMustExist = 0x00001000
	ofnPathMustExist = 0x00000800
	ofnExplorer      = 0x00080000
)

// The list view (the first column's list).
const (
	lvsReport           = 0x0001
	lvsSingleSel        = 0x0004
	lvsShowSelAlways    = 0x0008
	lvsNoColumnHeader   = 0x4000
	lvsExFullRowSelect  = 0x0020
	lvsExDoubleBuffer   = 0x00010000
	lvmFirst            = 0x1000
	lvmDeleteAllItems   = lvmFirst + 9
	lvmSetItemState     = lvmFirst + 43
	lvmSetExtendedStyle = lvmFirst + 54
	lvmInsertItem       = lvmFirst + 77
	lvmInsertColumn     = lvmFirst + 97
	lvifText            = 0x0001
	lvcfWidth           = 0x0002
	lvisFocused         = 0x0001
	lvisSelected        = 0x0002
	lvnItemChanged      = ^uint32(100) // LVN_FIRST - 1: -101
	cdrfSkipDefault     = 0x04
	ildTransparent      = 1
	wmQueryUIState      = 0x0129
	uisfHideFocus       = 1
	lvmSetImageList     = lvmFirst + 3
	lvmGetItemRect      = lvmFirst + 14
	lvmEnsureVisible    = lvmFirst + 19
	lvmRedrawItems      = lvmFirst + 21
	lvmSetColumnWidth   = lvmFirst + 30
	lvmSetTextColor     = lvmFirst + 36
	lvmGetItemState     = lvmFirst + 44
	lvmSetItemText      = lvmFirst + 116
	lvsilSmall          = 1
	ilcColor32          = 0x20
	nmClick             = ^uint32(1)  // NM_CLICK: -2
	nmCustomDraw        = ^uint32(11) // NM_CUSTOMDRAW: -12
	cddsPrePaint        = 1
	wmSetRedraw         = 0x000B
)

// A toolbar.
const (
	tbstyleFlat        = 0x0800
	tbstyleTransparent = 0x8000
	tbstyleList        = 0x1000 // a button's words beside its picture
	ccsNoResize        = 0x0004
	ccsNoParentAlign   = 0x0008
	ccsNoDivider       = 0x0040
	btnsCheckGroup     = 0x06
	btnsAutoSize       = 0x10
	btnsShowText       = 0x40
	tbstateEnabled     = 0x04
	tbCheckButton      = 0x0402
	tbIsChecked        = 0x040A
	tbDeleteButton     = 0x0416
	tbButtonStructSize = 0x041E
	tbSetImageList     = 0x0430
	tbAutoSize         = 0x0421
	tbAddButtons       = 0x0444
	tbGetMaxSize       = 0x0453
	tbSetPadding       = 0x0457
	cddsItemPrePaint   = 0x00010001
	cdrfNotifyItem     = 0x20
	cdisSelected       = 0x01
	cdisChecked        = 0x08
	cdisHot            = 0x40
	tbcdrfNoEdges      = 0x00010000
	tbcdrfNoOffset     = 0x00040000
	tbcdrfNoBackground = 0x00400000
	tbcdrfUseColours   = 0x00800000
)

// tbButton is TBBUTTON.
type tbButton struct {
	Bitmap, Command int32
	State, Style    byte
	_               [6]byte
	Data            uintptr
	Text            *uint16
}

// nmBarDraw is NMTBCUSTOMDRAW: a toolbar, or its button, about to be drawn.
type nmBarDraw struct {
	nmListDraw
	Mono, Lines, Pen uintptr
	Text             uint32
	BtnFace          uint32
	BtnHighlight     uint32
	HotTrack         uint32
	TextRc           rect
	StringMode       int32
	HotStringMode    int32
	ListGap          int32
}

// nmListDraw is NMCUSTOMDRAW: a list about to be drawn.
type nmListDraw struct {
	Hdr   nmHdr
	Stage uint32
	DC    uintptr
	Rc    rect
	Spec  uintptr
	State uint32
	Param uintptr
}

type lvColumn struct {
	Mask      uint32
	Fmt       int32
	Cx        int32
	Text      *uint16
	TextMax   int32
	SubItem   int32
	Image     int32
	Order     int32
	CxMin     int32
	CxDefault int32
	CxIdeal   int32
}

type lvItem struct {
	Mask      uint32
	Item      int32
	SubItem   int32
	State     uint32
	StateMask uint32
	Text      *uint16
	TextMax   int32
	Image     int32
	Param     uintptr
	Indent    int32
	GroupID   int32
	Columns   uint32
	ColFmt    uintptr
	Group     int32
}

type nmHdr struct {
	From hwnd
	ID   uintptr
	Code uint32
}

type nmListView struct {
	Hdr      nmHdr
	Item     int32
	SubItem  int32
	NewState uint32
	OldState uint32
	Changed  uint32
	Action   point
	Param    uintptr
}

type point struct{ X, Y int32 }

type rect struct{ Left, Top, Right, Bottom int32 }

// drawItem is DRAWITEMSTRUCT: an owner-drawn control to be drawn.
type drawItem struct {
	Type, ID, Item, Action, State uint32
	Ctl                           hwnd
	DC                            uintptr
	Rc                            rect
	Data                          uintptr
}

type msg struct {
	Hwnd    hwnd
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type paintStruct struct {
	Hdc       uintptr
	Erase     int32
	Paint     rect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

type logFont struct {
	Height         int32
	Width          int32
	Escapement     int32
	Orientation    int32
	Weight         int32
	Italic         byte
	Underline      byte
	StrikeOut      byte
	CharSet        byte
	OutPrecision   byte
	ClipPrecision  byte
	Quality        byte
	PitchAndFamily byte
	FaceName       [32]uint16
}

type nonClientMetrics struct {
	Size            uint32
	BorderWidth     int32
	ScrollWidth     int32
	ScrollHeight    int32
	CaptionWidth    int32
	CaptionHeight   int32
	CaptionFont     logFont
	SmCaptionWidth  int32
	SmCaptionHeight int32
	SmCaptionFont   logFont
	MenuWidth       int32
	MenuHeight      int32
	MenuFont        logFont
	StatusFont      logFont
	MessageFont     logFont
	PaddedBorder    int32
}

type scrollInfo struct {
	Size     uint32
	Mask     uint32
	Min      int32
	Max      int32
	Page     uint32
	Pos      int32
	TrackPos int32
}

type notifyIconData struct {
	Size            uint32
	Wnd             hwnd
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GuidItem        windows.GUID
	BalloonIcon     uintptr
}

type iconInfo struct {
	IsIcon int32
	X, Y   uint32
	Mask   uintptr
	Color  uintptr
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type initCommonControlsEx struct {
	Size uint32
	ICC  uint32
}

// browseInfo is BROWSEINFOW: the folder chooser's (SHBrowseForFolderW).
type browseInfo struct {
	Owner       hwnd
	Root        uintptr
	DisplayName *uint16
	Title       *uint16
	Flags       uint32
	Callback    uintptr
	Param       uintptr
	Image       int32
}

const (
	bifReturnOnlyFSDirs = 0x0001
	bifNewDialogStyle   = 0x0040 // resizable, with a new folder's button (COM on the thread)
	coinitApartment     = 0x2
)

type openFileName struct {
	StructSize    uint32
	Owner         hwnd
	Instance      uintptr
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	Hook          uintptr
	TemplateName  *uint16
	Reserved      uintptr
	Reserved2     uint32
	FlagsEx       uint32
}

func call(p *windows.LazyProc, a ...uintptr) uintptr {
	r, _, _ := p.Call(a...)
	return r
}

// callAt calls the function at address p (one Windows gives by number alone).
func callAt(p uintptr, a ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(p, a...)
	return r
}

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

// ptr is v's address for Windows. v must not live on a goroutine's stack:
// Windows calls back into Go (the window procedures) while it still holds
// the address, a callback can grow the stack, and a grown stack is moved, so
// Windows would read and write where v no longer is (memory of others
// spoilt: a crash somewhere else). Kept here, v is on the heap, which does
// not move, and alive while Windows may still use it (the last ones given).
func ptr[T any](v *T) uintptr {
	given.Lock()
	given.last[given.at%len(given.last)] = v
	given.at++
	given.Unlock()
	return uintptr(unsafe.Pointer(v))
}

// given is what ptr gave Windows lately.
var given struct {
	sync.Mutex
	last [256]any
	at   int
}

func loword(v uintptr) uint16 { return uint16(v & 0xffff) }
func hiword(v uintptr) uint16 { return uint16((v >> 16) & 0xffff) }

func send(w hwnd, m uint32, wp, lp uintptr) uintptr { return call(pSendMessage, w, uintptr(m), wp, lp) }

// setText sets w's text (the same: nothing, nothing drawn again).
func setText(w hwnd, s string) {
	if text(w) != s {
		call(pSetWindowText, w, uintptr(unsafe.Pointer(utf16(s))))
	}
}

func text(w hwnd) string {
	n := call(pGetWindowTextLength, w)
	buf := make([]uint16, n+1)
	call(pGetWindowText, w, ptr(&buf[0]), n+1)
	return syscall.UTF16ToString(buf)
}

// move puts w at x, y, width x height (where it is already: nothing, nothing
// drawn again).
func move(w hwnd, x, y, width, height int) {
	at := rect{int32(x), int32(y), int32(width), int32(height)}
	if placed[w] == at {
		return
	}
	placed[w] = at
	call(pMoveWindow, w, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 1)
	// Moved on its page (not with it, scrolled): what is behind it is another
	// piece of the pattern.
	if on, _ := standsOn(w); on != stood[w] {
		stood[w] = on
		invalidate(w)
	}
}

// forget: w is destroyed, its handle may come again, for another.
func forget(w hwnd) {
	untip(w)
	delete(placed, w)
	delete(stood, w)
}

var placed = map[hwnd]rect{}       // where move put each window (the UI thread's)
var stood = map[hwnd]image.Point{} // where that is on its page (standsOn)

func clientSize(w hwnd) (int, int) {
	var r rect
	call(pGetClientRect, w, ptr(&r))
	return int(r.Right - r.Left), int(r.Bottom - r.Top)
}

func enable(w hwnd, on bool) { call(pEnableWindow, w, b2u(on)) }

func b2u(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// at is the struct Windows put at address p (a message's lParam).
func at[T any](p uintptr) *T { return (*T)(unsafe.Add(unsafe.Pointer(nil), p)) }
