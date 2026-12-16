//go:build windows

package main

import (
	"bytes"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const windowClassName = "DropTraceMainWindow"

var (
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procCallWindowProcW        = user32.NewProc("CallWindowProcW")
	procSetWindowLongPtrW      = user32.NewProc("SetWindowLongPtrW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procIsDialogMessageW       = user32.NewProc("IsDialogMessageW")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procSendMessageW           = user32.NewProc("SendMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procCreateIconIndirect     = user32.NewProc("CreateIconIndirect")
	procFindWindowW            = user32.NewProc("FindWindowW")
	procShowWindow             = user32.NewProc("ShowWindow")
	procIsIconic               = user32.NewProc("IsIconic")
	procMoveWindow             = user32.NewProc("MoveWindow")
	procSetWindowPos           = user32.NewProc("SetWindowPos")
	procGetClientRect          = user32.NewProc("GetClientRect")
	procInvalidateRect         = user32.NewProc("InvalidateRect")
	procBeginPaint             = user32.NewProc("BeginPaint")
	procEndPaint               = user32.NewProc("EndPaint")
	procFillRect               = user32.NewProc("FillRect")
	procDrawTextW              = user32.NewProc("DrawTextW")
	procSetTimer               = user32.NewProc("SetTimer")
	procKillTimer              = user32.NewProc("KillTimer")
	procGetDpiForWindow        = user32.NewProc("GetDpiForWindow")
	procGetDpiForSystem        = user32.NewProc("GetDpiForSystem")
	procLoadCursorW            = user32.NewProc("LoadCursorW")
	procTrackMouseEvent        = user32.NewProc("TrackMouseEvent")
	procGetWindowTextW         = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW   = user32.NewProc("GetWindowTextLengthW")
	procSetWindowTextW         = user32.NewProc("SetWindowTextW")
	procSystemParametersInfoW  = user32.NewProc("SystemParametersInfoW")
	procGetSysColor            = user32.NewProc("GetSysColor")
	procPrivateExtractIconsW   = user32.NewProc("PrivateExtractIconsW")
	procDrawIconEx             = user32.NewProc("DrawIconEx")
	procDestroyIcon            = user32.NewProc("DestroyIcon")

	procExtractIconExW   = shell32.NewProc("ExtractIconExW")
	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	procCreateBitmap           = gdi32.NewProc("CreateBitmap")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	procSetTextColor           = gdi32.NewProc("SetTextColor")
	procSetBkColor             = gdi32.NewProc("SetBkColor")
	procSetBkMode              = gdi32.NewProc("SetBkMode")
	procCreateFontW            = gdi32.NewProc("CreateFontW")

	procGdiplusStartup      = gdiplus.NewProc("GdiplusStartup")
	procGdipCreateFromHDC   = gdiplus.NewProc("GdipCreateFromHDC")
	procGdipDeleteGraphics  = gdiplus.NewProc("GdipDeleteGraphics")
	procGdipSetSmoothing    = gdiplus.NewProc("GdipSetSmoothingMode")
	procGdipCreateSolidFill = gdiplus.NewProc("GdipCreateSolidFill")
	procGdipDeleteBrush     = gdiplus.NewProc("GdipDeleteBrush")
	procGdipCreatePen1      = gdiplus.NewProc("GdipCreatePen1")
	procGdipDeletePen       = gdiplus.NewProc("GdipDeletePen")
	procGdipSetPenDashStyle = gdiplus.NewProc("GdipSetPenDashStyle")
	procGdipFillEllipseI    = gdiplus.NewProc("GdipFillEllipseI")
	procGdipDrawEllipseI    = gdiplus.NewProc("GdipDrawEllipseI")
	procGdipDrawLineI       = gdiplus.NewProc("GdipDrawLineI")
	procGdipDrawLinesI      = gdiplus.NewProc("GdipDrawLinesI")
	procGdipFillRectangleI  = gdiplus.NewProc("GdipFillRectangleI")
	procGdipDrawRectangleI  = gdiplus.NewProc("GdipDrawRectangleI")
	procGdipCreatePath      = gdiplus.NewProc("GdipCreatePath")
	procGdipAddPathArcI     = gdiplus.NewProc("GdipAddPathArcI")
	procGdipAddPathLine2I   = gdiplus.NewProc("GdipAddPathLine2I")
	procGdipClosePathFigure = gdiplus.NewProc("GdipClosePathFigure")
	procGdipFillPath        = gdiplus.NewProc("GdipFillPath")
	procGdipDrawPath        = gdiplus.NewProc("GdipDrawPath")
	procGdipDeletePath      = gdiplus.NewProc("GdipDeletePath")

	procInitCommonControlsEx  = comctl32.NewProc("InitCommonControlsEx")
	procImageListCreate       = comctl32.NewProc("ImageList_Create")
	procImageListDestroy      = comctl32.NewProc("ImageList_Destroy")
	procGetFocus              = user32.NewProc("GetFocus")
	procGetSaveFileNameW      = comdlg32.NewProc("GetSaveFileNameW")
	procSetWindowTheme        = uxtheme.NewProc("SetWindowTheme")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	procDwmFlush              = dwmapi.NewProc("DwmFlush")
	procUpdateWindow          = user32.NewProc("UpdateWindow")
)

const (
	wmSize           = 0x0005
	wmDestroy        = 0x0002
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmEraseBkgnd     = 0x0014
	wmSysColorChange = 0x0015
	wmEndSession     = 0x0016
	wmSettingChange  = 0x001A

	spiGetHighContrast = 0x0042
	spiSetHighContrast = 0x0043
	hcfHighContrastOn  = 0x00000001

	colorWindow        = 5
	colorWindowText    = 8
	colorHighlight     = 13
	colorHighlightText = 14
	colorBtnFace       = 15
	colorGrayText      = 17

	wmSetFont       = 0x0030
	wmGetMinMaxInfo = 0x0024
	wmDrawItem      = 0x002B
	wmNotify        = 0x004E
	wmCommand       = 0x0111
	wmTimer         = 0x0113
	wmCtlColorEdit  = 0x0133
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmLButtonDbl    = 0x0203
	wmRButtonUp     = 0x0205
	wmMouseLeave    = 0x02A3
	wmDpiChanged    = 0x02E0
	wmNull          = 0x0000
	wmApp           = 0x8000
	wmTray          = wmApp + 1
	wmCheckDone     = wmApp + 2
	wmShowApp       = wmApp + 3
	wmAnimFrame     = wmApp + 4

	nimAdd, nimModify, nimDelete = 0, 1, 2
	nifMessage, nifIcon, nifTip  = 0x1, 0x2, 0x4
	nifInfo, niifInfo            = 0x10, 0x1

	wsChild, wsVisible, wsTabStop = 0x40000000, 0x10000000, 0x00010000
	wsBorder, wsClipChildren      = 0x00800000, 0x02000000
	wsOverlappedWindow            = 0x00CF0000
	wsExControlParent             = 0x00010000
	cwUseDefault                  = 0x80000000
	bsOwnerDraw                   = 0xB
	esAutoHScroll                 = 0x80
	swHide, swShow, swRestore     = 0, 5, 9
	sizeMinimized                 = 1

	dtLeft, dtCenter, dtRight = 0, 1, 2
	dtVCenter, dtSingleLine   = 4, 0x20
	dtWordBreak, dtCalcRect   = 0x10, 0x400
	dtNoPrefix, dtEndEllipsis = 0x800, 0x8000

	odsSelected, odsFocus = 0x1, 0x10
	odsNoFocusRect        = 0x200
	tmeLeave              = 0x2

	gwlpWndProc = ^uintptr(3) // -4

	lvsReport, lvsSingleSel, lvsNoSort = 0x1, 0x4, 0x8000
	lvsNoColumnHeader                  = 0x4000
	lvmSetBkColor                      = 0x1001
	lvmSetImageList                    = 0x1003
	lvmGetItemRect                     = 0x100E
	lvmGetItemState                    = 0x102C
	lvmDeleteAllItems                  = 0x1009
	lvmSetColumnWidth                  = 0x101E
	lvmGetHeader                       = 0x101F
	lvmSetTextColor                    = 0x1024
	lvmSetTextBkColor                  = 0x1026
	lvmSetExtStyle                     = 0x1036
	lvmInsertItemW                     = 0x104D
	lvmInsertColumnW                   = 0x1061
	lvmSetItemTextW                    = 0x1074

	timerAnim, timerDelete = 1, 2
)

const (
	viewLive = iota
	viewHistory
	viewReport
	viewSettings
)

const (
	kindNav = iota
	kindSeg
	kindPrimary
	kindSecondary
	kindDanger
	kindCheck
)

const (
	idNavBase = 100 // + view

	idHist7, idHist30, idHist90              = 201, 202, 203
	idRep7, idRep30, idRep90, idRep365       = 211, 212, 213, 214
	idRepAll, idSavePDF, idSaveCSV           = 220, 221, 222
	idDonateReport                           = 223
	idAuto, idNotify, idDelete, idExit       = 301, 302, 303, 304
	idDonateSettings                         = 305
	idProStore                               = 307
	idFeedback, idMoreApps                   = 308, 309
	idRate                                   = 310
	idStartupSettings                        = 306
	idEditName, idEditProvider, idEditAcct   = 401, 402, 403
	idList                                   = 501
	idThemeSystem, idThemeLight, idThemeDark = 502, 503, 504
	menuOpen, menuExit                       = 1, 2
)

type winRect struct{ l, t, r, b int32 }

func (r winRect) w() int32 { return r.r - r.l }
func (r winRect) h() int32 { return r.b - r.t }
func (r winRect) has(x, y int32) bool {
	return x >= r.l && x < r.r && y >= r.t && y < r.b
}
func (r winRect) overlaps(o winRect) bool {
	return r.l < o.r && o.l < r.r && r.t < o.b && o.t < r.b
}
func intersectRect(a, b winRect) (winRect, bool) {
	r := winRect{max(a.l, b.l), max(a.t, b.t), min(a.r, b.r), min(a.b, b.b)}
	return r, r.l < r.r && r.t < r.b
}

type point struct{ x, y int32 }

type paintStruct struct {
	hdc      uintptr
	fErase   int32
	rc       winRect
	fRest    int32
	fUpdate  int32
	reserved [32]byte
}

type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type drawItemStruct struct {
	ctlType, ctlID, itemID, itemAction, itemState uint32
	hwndItem, hDC                                 uintptr
	rc                                            winRect
	itemData                                      uintptr
}

type lvColumn struct {
	mask             uint32
	fmt              int32
	cx               int32
	pszText          *uint16
	cchTextMax       int32
	iSubItem         int32
	iImage, iOrder   int32
	cxMin, cxDefault int32
	cxIdeal          int32
}

type lvItem struct {
	mask             uint32
	iItem, iSubItem  int32
	state, stateMask uint32
	pszText          *uint16
	cchTextMax       int32
	iImage           int32
	lParam           uintptr
	iIndent          int32
	iGroupId         int32
	cColumns         uint32
	puColumns        uintptr
	piColFmt         uintptr
	iGroup           int32
}

type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	Flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	FlagsEx           uint32
}

type trackMouse struct {
	cbSize, dwFlags uint32
	hwnd            uintptr
	hover           uint32
}

type initCommon struct{ size, icc uint32 }

type gdipInput struct {
	version  uint32
	callback uintptr
	noThread int32
	noCodecs int32
}

type highContrast struct {
	cbSize            uint32
	dwFlags           uint32
	lpszDefaultScheme uintptr
}

// These fail to compile if a Win32 structure doesn't have its documented 64-bit size.
const (
	_ = uint(976 - unsafe.Sizeof(notifyIconData{}))
	_ = uint(unsafe.Sizeof(notifyIconData{}) - 976)
	_ = uint(80 - unsafe.Sizeof(wndClassEx{}))
	_ = uint(unsafe.Sizeof(wndClassEx{}) - 80)
	_ = uint(48 - unsafe.Sizeof(winMsg{}))
	_ = uint(unsafe.Sizeof(winMsg{}) - 48)
	_ = uint(32 - unsafe.Sizeof(iconInfo{}))
	_ = uint(unsafe.Sizeof(iconInfo{}) - 32)
	_ = uint(64 - unsafe.Sizeof(drawItemStruct{}))
	_ = uint(unsafe.Sizeof(drawItemStruct{}) - 64)
	_ = uint(56 - unsafe.Sizeof(lvColumn{}))
	_ = uint(unsafe.Sizeof(lvColumn{}) - 56)
	_ = uint(88 - unsafe.Sizeof(lvItem{}))
	_ = uint(unsafe.Sizeof(lvItem{}) - 88)
	_ = uint(152 - unsafe.Sizeof(openFileName{}))
	_ = uint(unsafe.Sizeof(openFileName{}) - 152)
	_ = uint(72 - unsafe.Sizeof(paintStruct{}))
	_ = uint(unsafe.Sizeof(paintStruct{}) - 72)
	_ = uint(16 - unsafe.Sizeof(highContrast{}))
	_ = uint(unsafe.Sizeof(highContrast{}) - 16)
)

func ptr(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }
func wstr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

// ---- Colors ----

type palette struct {
	bg, surface, panel, input, ink, muted, line, track, accent, accentInk, up, down, warn, unk uint32
	upTint, warnTint, downTint, shadow                                                         uint32 // soft hero tints and card shadow
	dark, hc                                                                                   bool
}

var lightTheme = palette{
	bg: 0xE9EEF3, surface: 0xFFFFFF, panel: 0xFFFFFF, input: 0xE9EEF3,
	ink: 0x132230, muted: 0x4F5E6B, line: 0xDCE3EA, track: 0xDDE4EB,
	accent: 0x0A56BD, accentInk: 0xFFFFFF,
	up: 0x17744A, down: 0xC02E25, warn: 0xC98A12, unk: 0x6B7A84,
	upTint: 0xEAF6EF, warnTint: 0xFBF3E1, downTint: 0xFCECEA, shadow: 0x0F2133,
}
var darkTheme = palette{
	bg: 0x0F171D, surface: 0x1D2932, panel: 0x1D2932, input: 0x141E25,
	ink: 0xE9EFF2, muted: 0xA3B2BC, line: 0x2D3B45, track: 0x2A3843,
	accent: 0x5AB0FF, accentInk: 0x06182A,
	up: 0x54C991, down: 0xFF8378, warn: 0xE5A93B, unk: 0x9AA9B3,
	upTint: 0x17322A, warnTint: 0x2F2B1C, downTint: 0x372127, shadow: 0x000000,
	dark: true,
}

// mix blends a toward b; f=0 gives a, f=1 gives b.
func mix(a, b uint32, f float64) uint32 {
	ch := func(s uint) uint32 {
		x, y := float64((a>>s)&0xFF), float64((b>>s)&0xFF)
		return uint32(math.Round(x+(y-x)*f)) << s
	}
	return ch(16) | ch(8) | ch(0)
}

// relLuminance is the WCAG relative luminance of an 0xRRGGBB color.
func relLuminance(rgb uint32) float64 {
	lin := func(v uint32) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin((rgb>>16)&0xFF) + 0.7152*lin((rgb>>8)&0xFF) + 0.0722*lin(rgb&0xFF)
}

// contrastRatio is the WCAG contrast ratio between two colors (1 to 21).
func contrastRatio(a, b uint32) float64 {
	la, lb := relLuminance(a), relLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// tone returns a soft tonal fill of c over bg. High contrast keeps the plain system background.
func (t palette) tone(c, bg uint32, f float64) uint32 {
	if t.hc {
		return bg
	}
	return mix(bg, c, f)
}

// stateTint is the hero card fill for a connection state.
func (t palette) stateTint(state string) uint32 {
	if t.hc {
		return t.surface
	}
	switch state {
	case "online":
		return t.upTint
	case "outage":
		return t.downTint
	}
	return t.warnTint
}

func sysColor(index int32) uint32 {
	r, _, _ := procGetSysColor.Call(uintptr(index))
	c := uint32(r)
	return (c&0xFF)<<16 | c&0xFF00 | (c>>16)&0xFF
}

func colorLuminance(rgb uint32) float64 {
	r := float64((rgb>>16)&0xFF) / 255.0
	g := float64((rgb>>8)&0xFF) / 255.0
	b := float64(rgb&0xFF) / 255.0
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func systemHighContrast() bool {
	hc := highContrast{cbSize: uint32(unsafe.Sizeof(highContrast{}))}
	r, _, _ := procSystemParametersInfoW.Call(spiGetHighContrast, uintptr(hc.cbSize), uintptr(unsafe.Pointer(&hc)), 0)
	return r != 0 && hc.dwFlags&hcfHighContrastOn != 0
}

func highContrastPalette() palette {
	win := sysColor(colorWindow)
	text := sysColor(colorWindowText)
	hi := sysColor(colorHighlight)
	hiText := sysColor(colorHighlightText)
	btn := sysColor(colorBtnFace)
	gray := sysColor(colorGrayText)
	return palette{
		bg: win, surface: win, panel: win, input: win,
		ink: text, muted: gray, line: text, track: btn,
		accent: hi, accentInk: hiText,
		up: text, down: hi, warn: text, unk: gray,
		upTint: win, warnTint: win, downTint: win,
		dark: colorLuminance(win) < 0.5,
		hc:   true,
	}
}

func choosePalette(choice string, sysDark, highContrast bool, hc palette) palette {
	if highContrast {
		return hc
	}
	switch normalizeTheme(choice) {
	case ThemeLight:
		return lightTheme
	case ThemeDark:
		return darkTheme
	default:
		if sysDark {
			return darkTheme
		}
		return lightTheme
	}
}

func colorRef(c uint32) uintptr {
	return uintptr((c>>16)&0xFF | c&0xFF00 | (c&0xFF)<<16)
}
func argb(c uint32, a uint32) uintptr { return uintptr(a<<24 | c&0xFFFFFF) }

func systemUsesDark() bool {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, wstr(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`), 0, keyQuery, &k) != nil {
		return false
	}
	defer syscall.RegCloseKey(k)
	var v, size uint32 = 1, 4
	if syscall.RegQueryValueEx(k, wstr("AppsUseLightTheme"), nil, nil, (*byte)(unsafe.Pointer(&v)), &size) != nil {
		return false
	}
	return v == 0
}

// ---- Window state ----

type control struct {
	hwnd   uintptr
	id     int
	kind   int
	text   string
	view   int // -1 means every view
	on     bool
	hover  bool
	onCard bool
	orig   uintptr
}

type label struct {
	view  int
	text  string
	font  uintptr
	color *uint32
	r     winRect
	flags uintptr
}

type markRect struct {
	r    winRect
	text string
}

type winUI struct {
	store *Store
	mon   *Monitor

	startVisible bool
	visible      atomic.Bool
	hwnd         uintptr
	instance     uintptr
	brandIcon    uintptr // app icon drawn in the header, sized for the current DPI
	dpi          int32
	width        int32
	height       int32
	view         int
	theme        palette
	motion       bool

	taskbarCreated uint32
	icons          map[string]uintptr
	ready          chan struct{}
	timerOn        bool
	tick           int
	closeTipShown  bool

	memDC, memBmp, memOld uintptr
	memW, memH            int32
	pathDC, pathBmp       uintptr
	pathOld               uintptr
	pathKey               string
	animUntil             atomic.Int64
	animRunning           atomic.Bool
	framePending          atomic.Bool
	frameCount            int
	frameWindow           time.Time
	fps                   int
	bgBrush, inputBrush   uintptr

	fHero, fH2, fBody, fBold, fSmall, fFig, fTitle uintptr

	controls map[int]*control
	byHwnd   map[uintptr]*control
	labels   []label
	list     uintptr
	listImg  uintptr     // blank image list that sets the list's row height
	rows     [][3]string // list text, drawn by our own custom draw
	colX     [4]int32    // column edges, relative to the list's left side
	edits    map[int]uintptr

	rcHeader, rcNavStrip, rcStatus, rcHero, rcPath, rcGraph, rcFoot, rcContent, rcStrips winRect
	rcHistCard, rcListCard, rcRepCard1, rcRepCard2, rcSetCard1, rcSetCard2               winRect
	rcListHead, rcBrand                                                                  winRect
	repEditBoxes                                                                         [3]winRect
	heroHead, heroDetail                                                                 string
	heroOutage                                                                           bool
	livePadV                                                                             int32

	// Set by the check goroutine, read on the window thread.
	mu         sync.Mutex
	pendStatus Status
	pendPoints []CheckPoint
	pendAt     time.Time
	pendTitle  string
	pendBody   string

	status    Status
	points    []CheckPoint
	lastCheck time.Time
	trayState string
	trayTip   string
	lastKey   string

	histDays int
	stats    Stats
	outages  []Outage
	weekOut  []Outage
	coverage map[string]float64
	marks    []markRect
	repDays  int
	repAll   bool
	repMsg   string
	repErr   bool
	setMsg   string
	setInfo  bool // setMsg is a confirmation, not a problem
	armed    bool
	mouse    point
	mouseIn  bool
	tracking bool
}

var theUI *winUI

func newPlatformUI(store *Store, mon *Monitor, startVisible bool) PlatformUI {
	u := &winUI{store: store, mon: mon, startVisible: startVisible, icons: map[string]uintptr{}, ready: make(chan struct{}),
		controls: map[int]*control{}, byHwnd: map[uintptr]*control{}, edits: map[int]uintptr{},
		histDays: 30, repDays: 30, motion: true, view: viewLive}
	u.status = mon.Status()
	return u
}

func (u *winUI) S(v int32) int32 { return v * u.dpi / 96 }

func (u *winUI) WindowVisible() bool { return u.visible.Load() }

// Update hands the latest check to the window thread.
func (u *winUI) Update(st Status, pts []CheckPoint) {
	u.mu.Lock()
	u.pendStatus, u.pendAt = st, time.Now()
	u.pendPoints = append(u.pendPoints[:0], pts...)
	u.mu.Unlock()
	u.post()
}

// Notify shows a tray notification from any thread.
func (u *winUI) Notify(title, body string) {
	u.mu.Lock()
	u.pendTitle, u.pendBody = title, body
	u.mu.Unlock()
	u.post()
}

func (u *winUI) post() {
	<-u.ready
	_, _, _ = procPostMessageW.Call(u.hwnd, wmCheckDone, 0, 0)
}

// ---- Startup ----

func (u *winUI) Run() {
	runtime.LockOSThread()
	theUI = u

	var token uintptr
	in := gdipInput{version: 1}
	if r, _, _ := procGdiplusStartup.Call(uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&in)), 0); r != 0 {
		fatal(fmt.Sprintf("DropTrace couldn't start Windows graphics (GDI+ error %d).", r))
	}
	icc := initCommon{size: 8, icc: 0x1 | 0x4000} // list views and standard controls
	_, _, _ = procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))

	u.instance, _, _ = procGetModuleHandleW.Call(0)
	u.dpi = 96
	if procGetDpiForSystem.Find() == nil {
		if d, _, _ := procGetDpiForSystem.Call(); d != 0 {
			u.dpi = int32(d)
		}
	}
	u.loadTheme()

	var large, small uintptr
	if exe, err := os.Executable(); err == nil {
		_, _, _ = procExtractIconExW.Call(uintptr(unsafe.Pointer(wstr(exe))), 0,
			uintptr(unsafe.Pointer(&large)), uintptr(unsafe.Pointer(&small)), 1)
	}
	cursor, _, _ := procLoadCursorW.Call(0, 32512)
	wc := wndClassEx{style: 0x3, lpfnWndProc: syscall.NewCallback(windowProc), hInstance: u.instance,
		lpszClassName: wstr(windowClassName), hIcon: large, hIconSm: small, hCursor: cursor}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		fatal("DropTrace couldn't create its window: " + err.Error())
	}
	tb, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(wstr("TaskbarCreated"))))
	u.taskbarCreated = uint32(tb)

	hwnd, _, err := procCreateWindowExW.Call(wsExControlParent, uintptr(unsafe.Pointer(wstr(windowClassName))),
		uintptr(unsafe.Pointer(wstr("DropTrace"))), wsOverlappedWindow|wsClipChildren,
		cwUseDefault, cwUseDefault, uintptr(u.S(880)), uintptr(u.S(700)), 0, 0, u.instance, 0)
	if hwnd == 0 {
		fatal("DropTrace couldn't create its window: " + err.Error())
	}
	u.hwnd = hwnd
	if procGetDpiForWindow.Find() == nil {
		if d, _, _ := procGetDpiForWindow.Call(hwnd); d != 0 {
			u.dpi = int32(d)
		}
	}
	u.loadBrandIcon()
	u.applyTitleBar()
	u.makeFonts()
	u.createControls()
	u.applyListTheme()
	u.icons["online"] = makeIcon(0x24, 0x9A, 0x5E)
	u.icons["checking"] = makeIcon(0xE0, 0x9A, 0x12)
	u.icons["starting"] = u.icons["checking"]
	u.icons["outage"] = makeIcon(0xD6, 0x3A, 0x30)
	u.trayState, u.trayTip = "starting", "DropTrace: Running the first check."
	u.addTrayIcon()
	u.syncSettings()
	u.setView(viewLive)
	u.layout()
	setShutdownHook(u.store)
	close(u.ready)
	if u.startVisible {
		u.showApp()
	}

	var msg winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		if d, _, _ := procIsDialogMessageW.Call(u.hwnd, uintptr(unsafe.Pointer(&msg))); d != 0 {
			continue
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

var endSessionStore *Store

func setShutdownHook(s *Store) { endSessionStore = s }

func (u *winUI) loadTheme() {
	hc := systemHighContrast()
	var hcPal palette
	if hc {
		hcPal = highContrastPalette()
	}
	choice := ThemeSystem
	if u.store != nil {
		choice = u.store.Theme()
	}
	u.theme = choosePalette(choice, systemUsesDark(), hc, hcPal)
	if u.bgBrush != 0 {
		_, _, _ = procDeleteObject.Call(u.bgBrush)
		u.bgBrush = 0
	}
	if u.inputBrush != 0 {
		_, _, _ = procDeleteObject.Call(u.inputBrush)
		u.inputBrush = 0
	}
	u.bgBrush, _, _ = procCreateSolidBrush.Call(colorRef(u.theme.bg))
	u.inputBrush, _, _ = procCreateSolidBrush.Call(colorRef(u.theme.input))
	var on uint32 = 1
	u.motion = true
	if r, _, _ := procSystemParametersInfoW.Call(0x1042, 0, uintptr(unsafe.Pointer(&on)), 0); r != 0 {
		u.motion = on != 0 // Windows' "Animation effects" setting
	}
}

func (u *winUI) refreshTheme() {
	u.loadTheme()
	u.applyTitleBar()
	u.applyListTheme()
	for _, c := range u.controls {
		_, _, _ = procInvalidateRect.Call(c.hwnd, 0, 0)
	}
	for _, e := range u.edits {
		_, _, _ = procInvalidateRect.Call(e, 0, 1)
	}
	if u.list != 0 {
		_, _, _ = procInvalidateRect.Call(u.list, 0, 1)
	}
	u.invalidate(winRect{0, 0, u.width, u.height})
}

func (u *winUI) applyTitleBar() {
	var dark uint32
	if u.theme.dark {
		dark = 1
	}
	if procDwmSetWindowAttribute.Find() == nil {
		_, _, _ = procDwmSetWindowAttribute.Call(u.hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
		corner := uint32(2) // DWMWCP_ROUND on Windows 11; ignored on Windows 10
		_, _, _ = procDwmSetWindowAttribute.Call(u.hwnd, 33, uintptr(unsafe.Pointer(&corner)), 4)
	}
}

func (u *winUI) applyListTheme() {
	name := "Explorer"
	if u.theme.dark && !u.theme.hc {
		name = "DarkMode_Explorer"
	}
	if procSetWindowTheme.Find() == nil && u.list != 0 {
		_, _, _ = procSetWindowTheme.Call(u.list, uintptr(unsafe.Pointer(wstr(name))), 0)
	}
	t := u.theme
	send(u.list, lvmSetBkColor, 0, colorRef(t.surface))
	send(u.list, lvmSetTextBkColor, 0, colorRef(t.surface))
	send(u.list, lvmSetTextColor, 0, colorRef(t.ink))
}

//go:uintptrescapes
func send(h uintptr, msg uint32, w, l uintptr) uintptr {
	r, _, _ := procSendMessageW.Call(h, uintptr(msg), w, l)
	return r
}

func (u *winUI) makeFont(face string, size, weight int32) uintptr {
	h, _, _ := procCreateFontW.Call(uintptr(int64(-int64(u.S(size)))), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(wstr(face))))
	return h
}

// brandSize is the side of the app icon drawn in the header.
func (u *winUI) brandSize() int32 { return u.S(24) }

// loadBrandIcon (re)loads the header icon from the exe's own icon resource at the
// current DPI, so it matches the taskbar and title bar icon. PrivateExtractIconsW
// picks the best .ico frame for the exact size instead of stretching one.
func (u *winUI) loadBrandIcon() {
	if u.brandIcon != 0 {
		_, _, _ = procDestroyIcon.Call(u.brandIcon)
		u.brandIcon = 0
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	sz := uintptr(u.brandSize())
	var h uintptr
	_, _, _ = procPrivateExtractIconsW.Call(uintptr(unsafe.Pointer(wstr(exe))), 0, sz, sz,
		uintptr(unsafe.Pointer(&h)), 0, 1, 0)
	if h != 0 {
		u.brandIcon = h
	}
}

func (u *winUI) makeFonts() {
	for _, f := range []uintptr{u.fHero, u.fH2, u.fBody, u.fBold, u.fSmall, u.fFig, u.fTitle} {
		if f != 0 {
			_, _, _ = procDeleteObject.Call(f)
		}
	}
	u.fHero = u.makeFont("Bahnschrift SemiBold", 36, 600)
	u.fH2 = u.makeFont("Bahnschrift SemiBold", 20, 600)
	u.fTitle = u.makeFont("Bahnschrift SemiBold", 18, 600)
	u.fFig = u.makeFont("Bahnschrift SemiBold", 26, 600)
	u.fBody = u.makeFont("Segoe UI", 15, 400)
	u.fBold = u.makeFont("Segoe UI Semibold", 15, 600)
	u.fSmall = u.makeFont("Segoe UI", 13, 400)
	for _, c := range u.controls {
		send(c.hwnd, wmSetFont, u.fBody, 1)
	}
	for _, e := range u.edits {
		send(e, wmSetFont, u.fBody, 1)
	}
	if u.list != 0 {
		send(u.list, wmSetFont, u.fBody, 1)
		u.setListRowHeight()
	}
}

// setListRowHeight pads the list rows. A list view sizes its rows to fit its
// small image list, so a blank one-pixel-wide list sets the row height.
func (u *winUI) setListRowHeight() {
	img, _, _ := procImageListCreate.Call(1, uintptr(u.S(34)), 0x20, 1, 0) // ILC_COLOR32
	if img == 0 {
		return
	}
	send(u.list, lvmSetImageList, 1, img) // LVSIL_SMALL
	if u.listImg != 0 {
		_, _, _ = procImageListDestroy.Call(u.listImg)
	}
	u.listImg = img
}

// ---- Controls ----

var buttonProc = syscall.NewCallback(func(hwnd, msg, wParam, lParam uintptr) uintptr {
	u := theUI
	c := u.byHwnd[hwnd]
	if c == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return r
	}
	switch uint32(msg) {
	case wmMouseMove:
		if !c.hover {
			c.hover = true
			tm := trackMouse{dwFlags: tmeLeave, hwnd: hwnd}
			tm.cbSize = uint32(unsafe.Sizeof(tm))
			_, _, _ = procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tm)))
			_, _, _ = procInvalidateRect.Call(hwnd, 0, 0)
		}
	case wmMouseLeave:
		c.hover = false
		_, _, _ = procInvalidateRect.Call(hwnd, 0, 0)
	case wmEraseBkgnd:
		return 1
	case wmLButtonDbl: // treat fast repeat clicks as clicks
		msg = wmLButtonDown
	}
	r, _, _ := procCallWindowProcW.Call(c.orig, hwnd, msg, wParam, lParam)
	return r
})

// listCustomDraw paints the outage list's rows (NM_CUSTOMDRAW sent to the main window).
func (u *winUI) listCustomDraw(lParam uintptr) uintptr {
	stage := *(*uint32)(ptr(lParam + 24))
	switch stage {
	case 1: // CDDS_PREPAINT
		return 0x20 // CDRF_NOTIFYITEMDRAW
	case 0x10001: // CDDS_ITEMPREPAINT
		hdc := *(*uintptr)(ptr(lParam + 32))
		item := int(*(*uintptr)(ptr(lParam + 56)))
		rc := winRect{l: 0} // LVIR_BOUNDS
		if send(u.list, lvmGetItemRect, uintptr(item), uintptr(unsafe.Pointer(&rc))) == 0 {
			return 0
		}
		state := send(u.list, lvmGetItemState, uintptr(item), 0x3)
		focused, _, _ := procGetFocus.Call()
		u.drawListRow(hdc, item, rc, state&0x2 != 0, state&0x1 != 0 && focused == u.list)
		return 0x4 // CDRF_SKIPDEFAULT
	}
	return 0
}

func (u *winUI) drawListRow(dc uintptr, item int, rc winRect, selected, focus bool) {
	t := u.theme
	bg, ink, sub := t.surface, t.ink, t.muted
	if item%2 == 1 && !t.hc {
		bg = mix(t.surface, t.bg, 0.45)
	}
	u.fill(dc, rc, t.surface)
	g := newGfx(dc)
	defer g.close()
	inset := winRect{rc.l + u.S(2), rc.t + u.S(2), rc.r - u.S(2), rc.b - u.S(2)}
	switch {
	case selected && t.hc:
		bg, ink, sub = t.accent, t.accentInk, t.accentInk
	case selected:
		bg = mix(t.surface, t.accent, 0.16)
	}
	if bg != t.surface {
		g.roundRect(argb(bg, 255), 0, inset.l, inset.t, inset.w(), inset.h(), u.S(6))
	}
	if focus {
		g.roundRectStroke(0, argb(t.accent, 255), float32(max(1, u.S(2))), inset.l, inset.t, inset.w(), inset.h(), u.S(6))
	}
	if item < 0 || item >= len(u.rows) {
		return
	}
	row := u.rows[item]
	for col := 0; col < 3; col++ {
		r := winRect{rc.l + u.colX[col] + u.S(10), rc.t, rc.l + u.colX[col+1] - u.S(6), rc.b}
		font, color := u.fBody, ink
		if col == 1 {
			font = u.fBold
		}
		if col == 2 {
			color = sub
		}
		u.text(dc, row[col], font, color, r, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	}
}

func (u *winUI) addButton(id, kind, view int, text string) *control {
	h, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(wstr("BUTTON"))), uintptr(unsafe.Pointer(wstr(text))),
		wsChild|wsVisible|wsTabStop|bsOwnerDraw, 0, 0, 10, 10, u.hwnd, uintptr(id), u.instance, 0)
	c := &control{hwnd: h, id: id, kind: kind, text: text, view: view}
	u.controls[id] = c
	u.byHwnd[h] = c
	c.orig, _, _ = procSetWindowLongPtrW.Call(h, gwlpWndProc, buttonProc)
	send(h, wmSetFont, u.fBody, 1)
	return c
}

func (u *winUI) addEdit(id int) {
	h, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(wstr("EDIT"))), uintptr(unsafe.Pointer(wstr(""))),
		wsChild|wsTabStop|esAutoHScroll, 0, 0, 10, 10, u.hwnd, uintptr(id), u.instance, 0)
	send(h, wmSetFont, u.fBody, 1)
	u.edits[id] = h
}

func (u *winUI) createControls() {
	for i, name := range []string{"Live", "History", "Report", "Settings"} {
		u.addButton(idNavBase+i, kindNav, -1, name).onCard = true
	}
	u.addButton(idHist7, kindSeg, viewHistory, "7 days")
	u.addButton(idHist30, kindSeg, viewHistory, "30 days").on = true
	u.addButton(idHist90, kindSeg, viewHistory, "90 days")
	u.addButton(idRep7, kindSeg, viewReport, "7 days").onCard = true
	rep30 := u.addButton(idRep30, kindSeg, viewReport, "30 days")
	rep30.on, rep30.onCard = true, true
	u.addButton(idRep90, kindSeg, viewReport, "90 days").onCard = true
	u.addButton(idRep365, kindSeg, viewReport, "1 year").onCard = true
	u.addButton(idRepAll, kindCheck, viewReport, "Include all outages, not only provider-side ones").onCard = true
	u.addButton(idSavePDF, kindPrimary, viewReport, "Save PDF report").onCard = true
	u.addButton(idSaveCSV, kindSecondary, viewReport, "Save CSV").onCard = true
	if isPackaged() {
		u.addButton(idStartupSettings, kindSecondary, viewSettings, "Manage startup in Windows Settings").onCard = true
	} else {
		u.addButton(idAuto, kindCheck, viewSettings, "Start DropTrace with Windows").onCard = true
	}
	u.addButton(idNotify, kindCheck, viewSettings, "Notify me when an outage ends").onCard = true
	u.addButton(idThemeSystem, kindSeg, viewSettings, "Match Windows").onCard = true
	u.addButton(idThemeLight, kindSeg, viewSettings, "Light").onCard = true
	u.addButton(idThemeDark, kindSeg, viewSettings, "Dark").onCard = true
	u.addButton(idDelete, kindDanger, viewSettings, "Delete history").onCard = true
	u.addButton(idExit, kindSecondary, viewSettings, "Exit DropTrace").onCard = true
	u.addButton(idProStore, kindSecondary, viewSettings, "See DropTrace Pro").onCard = true
	u.addButton(idRate, kindSecondary, viewSettings, "Rate && review").onCard = true
	u.addButton(idFeedback, kindSecondary, viewSettings, "Send feedback").onCard = true
	u.addButton(idMoreApps, kindSecondary, viewSettings, "More from Second Shift").onCard = true
	if strings.HasPrefix(DonateURL, "https://") {
		u.addButton(idDonateReport, kindSecondary, viewReport, "Support on Ko-fi").onCard = true
		u.addButton(idDonateSettings, kindSecondary, viewSettings, "Support on Ko-fi").onCard = true
	}
	u.addEdit(idEditName)
	u.addEdit(idEditProvider)
	u.addEdit(idEditAcct)

	h, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(wstr("SysListView32"))), 0,
		wsChild|wsTabStop|lvsReport|lvsSingleSel|lvsNoSort|lvsNoColumnHeader, 0, 0, 10, 10, u.hwnd, idList, u.instance, 0)
	u.list = h
	send(h, lvmSetExtStyle, 0, 0x20|0x10000) // full-row select, double buffering
	send(h, wmSetFont, u.fBody, 1)
	u.setListRowHeight()
	for i, t := range listTitles {
		col := lvColumn{mask: 0x2 | 0x4 | 0x8, cx: 200, pszText: wstr(t), iSubItem: int32(i)}
		send(h, lvmInsertColumnW, uintptr(i), uintptr(unsafe.Pointer(&col)))
	}
}

var listTitles = [3]string{"Started", "Length", "Likely cause"}

func themeControlID(choice string) int {
	switch normalizeTheme(choice) {
	case ThemeLight:
		return idThemeLight
	case ThemeDark:
		return idThemeDark
	default:
		return idThemeSystem
	}
}

func (u *winUI) syncSettings() {
	if c := u.controls[idAuto]; c != nil {
		c.on = autostartEnabled()
	}
	u.controls[idNotify].on = u.store.NotifyEnabled()
	u.selectOne([]int{idThemeSystem, idThemeLight, idThemeDark}, themeControlID(u.store.Theme()))
}

func (u *winUI) setView(v int) {
	u.view = v
	for _, c := range u.controls {
		show := uintptr(swHide)
		if c.view == -1 || c.view == v {
			show = swShow
		}
		_, _, _ = procShowWindow.Call(c.hwnd, show)
		if c.kind == kindNav {
			c.on = c.id == idNavBase+v
			_, _, _ = procInvalidateRect.Call(c.hwnd, 0, 0)
		}
	}
	for _, e := range u.edits {
		show := uintptr(swHide)
		if v == viewReport {
			show = swShow
		}
		_, _, _ = procShowWindow.Call(e, show)
	}
	if v == viewHistory {
		u.refreshHistory()
	} else {
		_, _, _ = procShowWindow.Call(u.list, swHide)
	}
	u.layout()
	u.updateTimer()
	u.invalidate(winRect{0, 0, u.width, u.height})
}

func (u *winUI) move(id int, r winRect) {
	if c := u.controls[id]; c != nil {
		_, _, _ = procMoveWindow.Call(c.hwnd, uintptr(r.l), uintptr(r.t), uintptr(r.w()), uintptr(r.h()), 1)
	}
}

func (u *winUI) layout() {
	var c winRect
	_, _, _ = procGetClientRect.Call(u.hwnd, uintptr(unsafe.Pointer(&c)))
	u.width, u.height = c.r, c.b
	if u.width <= 0 || u.height <= 0 {
		return
	}
	gap := u.S(12)
	pad := u.S(12)
	left, right := gap, u.width-gap

	// Header: brand mark + name on the left, centered pill nav, pulse and status on the right.
	u.rcHeader = winRect{0, 0, u.width, u.S(52)}
	brand := winRect{0, 0, 1000, 100}
	u.measure("DropTrace", u.fTitle, &brand, dtSingleLine|dtNoPrefix)
	brandW := brand.w()
	if u.brandIcon != 0 {
		brandW += u.brandSize() + u.S(9)
	}
	u.rcBrand = winRect{left, 0, left + brandW, u.rcHeader.b}
	navW := u.S(76)
	// The strip's ends are half circles. Keep the first and last pill far enough in that
	// their square corners stay inside the curve, or they poke past the strip's edge.
	stripPad := u.S(8)
	stripW := 4*navW + 2*stripPad
	nx := (u.width - stripW) / 2
	if nx < u.rcBrand.r+u.S(16) {
		nx = u.rcBrand.r + u.S(16)
	}
	u.rcNavStrip = winRect{nx, u.S(8), nx + stripW, u.S(44)}
	for i := 0; i < 4; i++ {
		u.move(idNavBase+i, winRect{nx + stripPad + int32(i)*navW, u.S(12), nx + stripPad + int32(i+1)*navW, u.S(40)})
	}
	u.rcContent = winRect{0, u.rcHeader.b, u.width, u.height}
	u.labels = u.labels[:0]

	// Live view: one Status card (Hero + Path) and one Graph card.
	inL, inR := left+pad, right-pad
	heroL, heroR := u.heroTextCols(inL, inR)
	hr := winRect{heroL, 0, heroR, 1000}
	head := u.status.Headline
	if head == "" {
		head = "Running the first check."
	}
	u.measure(head, u.fHero, &hr, dtWordBreak|dtNoPrefix)
	det := winRect{heroL, 0, heroR, 1000}
	u.measure(u.status.Detail, u.fBody, &det, dtWordBreak|dtNoPrefix)
	outageH := int32(0)
	if u.status.Outage != nil {
		outageH = u.S(24)
	}
	oldHeroH := u.S(14) + hr.h() + u.S(6) + det.h() + u.S(26) + u.S(10)
	oldGraphH := (u.height - u.S(34)) - (u.rcHeader.b + oldHeroH + u.S(132))

	padV := pad
	interGap := gap
	divGap := u.S(10)
	pathH := u.S(114)
	u.rcFoot = winRect{0, u.height - u.S(30), u.width, u.height}
	heroTextH := hr.h() + u.S(6) + det.h() + outageH
	calcGraphH := func() int32 {
		statusH := padV + heroTextH + divGap + pathH + padV
		return u.rcFoot.t - (u.rcHeader.b + interGap + statusH + interGap)
	}
	// If wrapped text makes the graph shorter than in 0.3.7, shrink padding first.
	for calcGraphH() < oldGraphH && padV > u.S(4) {
		padV--
	}
	for calcGraphH() < oldGraphH && interGap > u.S(6) {
		interGap--
	}
	for calcGraphH() < oldGraphH && divGap > u.S(4) {
		divGap--
	}
	statusT := u.rcHeader.b + interGap
	statusH := padV + heroTextH + divGap + pathH + padV
	u.rcStatus = winRect{left, statusT, right, statusT + statusH}
	u.rcHero = winRect{inL, statusT + padV, inR, statusT + padV + heroTextH}
	u.rcPath = winRect{inL, u.rcHero.b + divGap, inR, u.rcHero.b + divGap + pathH}
	u.rcGraph = winRect{left, u.rcStatus.b + interGap, right, u.rcFoot.t}
	u.livePadV = padV
	u.heroHead, u.heroDetail, u.heroOutage = head, u.status.Detail, u.status.Outage != nil

	lb := func(view int, text string, font uintptr, color *uint32, r winRect, flags uintptr) {
		u.labels = append(u.labels, label{view, text, font, color, r, flags})
	}

	// History view: summary strip card + list card.
	y := u.rcHeader.b + gap
	segW, segGap := u.S(76), u.S(4)
	sx := right - (3*segW + 2*segGap)
	for i, id := range []int{idHist7, idHist30, idHist90} {
		bx := sx + int32(i)*(segW+segGap)
		u.move(id, winRect{bx, y, bx + segW, y + u.S(32)})
	}
	card1T := y + u.S(32) + gap
	stripsH := u.kpiH() + u.S(10) + 7*u.S(22) + u.S(20)
	u.rcStrips = winRect{inL, card1T + pad, inR, card1T + pad + stripsH}
	u.rcHistCard = winRect{left, card1T, right, u.rcStrips.b + pad}
	card2T := u.rcHistCard.b + gap
	card2B := u.height - gap
	if card2B-card2T < u.S(96) {
		card2B = card2T + u.S(96)
	}
	u.rcListCard = winRect{left, card2T, right, card2B}
	u.rcListHead = winRect{inL, u.rcListCard.t + u.S(8), inR, u.rcListCard.t + u.S(38)}
	lt := u.rcListHead.b + u.S(2)
	lh := u.rcListCard.b - u.S(8) - lt
	if lh < u.S(48) {
		lh = u.S(48)
	}
	listW := inR - inL
	_, _, _ = procMoveWindow.Call(u.list, uintptr(inL), uintptr(lt), uintptr(listW), uintptr(lh), 1)
	cw := listW - u.S(20) // room for the scroll bar
	u.colX = [4]int32{0, cw * 42 / 100, cw * 56 / 100, cw}
	send(u.list, lvmSetColumnWidth, 0, uintptr(u.colX[1]))
	send(u.list, lvmSetColumnWidth, 1, uintptr(u.colX[2]-u.colX[1]))
	send(u.list, lvmSetColumnWidth, 2, uintptr(u.colX[3]-u.colX[2]))

	// Report view: card 1 (provider details, period, options) + card 2 (export).
	y = u.rcHeader.b + gap
	lb(viewReport, "Report for your provider", u.fH2, &u.theme.ink, winRect{left, y, right, y + u.S(30)}, dtSingleLine|dtVCenter)
	y += u.S(32)
	repSub := "Save a PDF of the outages where your router was working but the internet wasn't."
	sr := winRect{left, 0, right, 1000}
	u.measure(repSub, u.fBody, &sr, dtWordBreak|dtNoPrefix)
	lb(viewReport, repSub, u.fBody, &u.theme.muted, winRect{left, y, right, y + sr.h()}, dtWordBreak)
	y += sr.h() + gap

	c1T := y
	y = c1T + pad
	fw := (inR - inL - 2*u.S(12)) / 3
	if fw > u.S(240) {
		fw = u.S(240)
	}
	for i, it := range []struct {
		id   int
		text string
	}{{idEditName, "Your name"}, {idEditProvider, "Internet provider"}, {idEditAcct, "Account number (optional)"}} {
		fx := inL + int32(i)*(fw+u.S(12))
		lb(viewReport, it.text, u.fBold, &u.theme.ink, winRect{fx, y, fx + fw, y + u.S(22)}, dtSingleLine|dtVCenter|dtEndEllipsis)
		box := winRect{fx, y + u.S(24), fx + fw, y + u.S(54)}
		u.repEditBoxes[i] = box
		_, _, _ = procMoveWindow.Call(u.edits[it.id], uintptr(box.l+u.S(7)), uintptr(box.t+u.S(4)), uintptr(box.w()-u.S(14)), uintptr(box.h()-u.S(8)), 1)
	}
	y += u.S(66)
	lb(viewReport, "Period", u.fBold, &u.theme.ink, winRect{inL, y, inR, y + u.S(22)}, dtSingleLine|dtVCenter)
	y += u.S(26)
	segW = u.S(78)
	for i, id := range []int{idRep7, idRep30, idRep90, idRep365} {
		bx := inL + int32(i)*(segW+segGap)
		u.move(id, winRect{bx, y, bx + segW, y + u.S(32)})
	}
	y += u.S(42)
	u.move(idRepAll, winRect{inL, y, inR, y + u.S(28)})
	y += u.S(28) + pad
	u.rcRepCard1 = winRect{left, c1T, right, y}

	c2T := u.rcRepCard1.b + gap
	y = c2T + pad
	lb(viewReport, "Export", u.fBold, &u.theme.ink, winRect{inL, y, inR, y + u.S(22)}, dtSingleLine|dtVCenter)
	y += u.S(28)
	u.move(idSavePDF, winRect{inL, y, inL + u.S(146), y + u.S(36)})
	u.move(idSaveCSV, winRect{inL + u.S(156), y, inL + u.S(256), y + u.S(36)})
	u.move(idDonateReport, winRect{inL + u.S(266), y, inL + u.S(416), y + u.S(36)})
	y += u.S(44)
	msgH := u.S(48)
	if u.repMsg != "" {
		mr := winRect{inL, 0, inR, 1000}
		u.measure(u.repMsg, u.fBody, &mr, dtWordBreak|dtNoPrefix)
		if mr.h() > msgH {
			msgH = mr.h()
		}
	}
	msgColor := &u.theme.muted
	if u.repErr {
		msgColor = &u.theme.down
	}
	lb(viewReport, u.repMsg, u.fBody, msgColor, winRect{inL, y, inR, y + msgH}, dtWordBreak|dtNoPrefix)
	y += msgH + pad
	u.rcRepCard2 = winRect{left, c2T, right, y}

	// Settings view: two-column card grid (Preferences | Data & About) + full-width setMsg.
	y = u.rcHeader.b + gap
	lb(viewSettings, "Settings", u.fH2, &u.theme.ink, winRect{left, y, right, y + u.S(28)}, dtSingleLine|dtVCenter)
	cardT := y + u.S(28) + u.S(10)
	colW := (right - left - gap) / 2
	c1L, c1R := left, left+colW
	c2L, c2R := c1R+gap, right

	lL, lR := c1L+pad, c1R-pad
	ly := cardT + pad
	lb(viewSettings, "Preferences", u.fBold, &u.theme.ink, winRect{lL, ly, lR, ly + u.S(22)}, dtSingleLine|dtVCenter)
	ly += u.S(28)
	if isPackaged() {
		btnW := min(u.S(290), lR-lL)
		u.move(idStartupSettings, winRect{lL, ly, lL + btnW, ly + u.S(34)})
		ly += u.S(38)
		sd := "Turn on DropTrace in Windows' Startup apps so it doesn't miss outages after a restart."
		sdr := winRect{lL, 0, lR, 1000}
		u.measure(sd, u.fSmall, &sdr, dtWordBreak|dtNoPrefix)
		lb(viewSettings, sd, u.fSmall, &u.theme.muted, winRect{lL, ly, lR, ly + sdr.h()}, dtWordBreak)
		ly += sdr.h() + u.S(10)
	} else {
		u.move(idAuto, winRect{lL, ly, lR, ly + u.S(28)})
		ly += u.S(28)
		sd := "DropTrace starts quietly in the tray when you sign in, so it doesn't miss outages after a restart."
		sdr := winRect{lL + u.toggleInset(), 0, lR, 1000}
		u.measure(sd, u.fSmall, &sdr, dtWordBreak|dtNoPrefix)
		lb(viewSettings, sd, u.fSmall, &u.theme.muted, winRect{lL + u.toggleInset(), ly, lR, ly + sdr.h()}, dtWordBreak)
		ly += sdr.h() + u.S(10)
	}
	u.move(idNotify, winRect{lL, ly, lR, ly + u.S(28)})
	ly += u.S(28)
	nd := "Shows how long the outage lasted and its likely cause."
	ndr := winRect{lL + u.toggleInset(), 0, lR, 1000}
	u.measure(nd, u.fSmall, &ndr, dtWordBreak|dtNoPrefix)
	lb(viewSettings, nd, u.fSmall, &u.theme.muted, winRect{lL + u.toggleInset(), ly, lR, ly + ndr.h()}, dtWordBreak)
	ly += ndr.h() + u.S(12)
	lb(viewSettings, "Appearance", u.fBold, &u.theme.ink, winRect{lL, ly, lR, ly + u.S(22)}, dtSingleLine|dtVCenter)
	ly += u.S(26)
	availSeg := lR - lL - 2*segGap
	wSys := availSeg * 42 / 100
	wOther := (availSeg - wSys) / 2
	u.move(idThemeSystem, winRect{lL, ly, lL + wSys, ly + u.S(32)})
	u.move(idThemeLight, winRect{lL + wSys + segGap, ly, lL + wSys + segGap + wOther, ly + u.S(32)})
	u.move(idThemeDark, winRect{lL + wSys + 2*segGap + wOther, ly, lR, ly + u.S(32)})
	ly += u.S(42)
	privTxt := "Closing this window keeps DropTrace logging in the tray. Choose Exit DropTrace to stop it.\n\nYour history stays on this PC. DropTrace checks your router, 1.1.1.1, 8.8.8.8 and 9.9.9.9, and looks up three website names, but sends none of your data anywhere."
	pr := winRect{lL, 0, lR, 1000}
	u.measure(privTxt, u.fSmall, &pr, dtWordBreak|dtNoPrefix)
	lb(viewSettings, privTxt, u.fSmall, &u.theme.muted, winRect{lL, ly, lR, ly + pr.h()}, dtWordBreak|dtNoPrefix)
	ly += pr.h() + pad

	rL, rR := c2L+pad, c2R-pad
	ry := cardT + pad
	lb(viewSettings, "Data & About", u.fBold, &u.theme.ink, winRect{rL, ry, rR, ry + u.S(22)}, dtSingleLine|dtVCenter)
	ry += u.S(28)
	delW := min(u.S(250), rR-rL)
	u.move(idDelete, winRect{rL, ry, rL + delW, ry + u.S(34)})
	ry += u.S(40)
	exitW := min(u.S(126), rR-rL)
	u.move(idExit, winRect{rL, ry, rL + exitW, ry + u.S(34)})
	if u.controls[idDonateSettings] != nil {
		donW := min(u.S(146), rR-(rL+exitW+u.S(8)))
		u.move(idDonateSettings, winRect{rL + exitW + u.S(8), ry, rL + exitW + u.S(8) + donW, ry + u.S(34)})
	}
	ry += u.S(42)
	proTxt := "Need more detail? DropTrace Pro adds packet loss and jitter tracking, problem patterns, and Wi-Fi and route tools."
	proR := winRect{rL, 0, rR, 1000}
	u.measure(proTxt, u.fSmall, &proR, dtWordBreak|dtNoPrefix)
	lb(viewSettings, proTxt, u.fSmall, &u.theme.muted, winRect{rL, ry, rR, ry + proR.h()}, dtWordBreak|dtNoPrefix)
	ry += proR.h() + u.S(8)
	proW := min(u.S(146), rR-rL)
	moreW := min(u.S(190), rR-rL)
	u.move(idProStore, winRect{rL, ry, rL + proW, ry + u.S(32)})
	ry += u.S(38)
	u.move(idMoreApps, winRect{rL, ry, rL + moreW, ry + u.S(32)})
	ry += u.S(38)
	rateW := min(u.S(146), rR-rL)
	fbW := min(u.S(126), rR-(rL+rateW+u.S(8)))
	u.move(idRate, winRect{rL, ry, rL + rateW, ry + u.S(32)})
	u.move(idFeedback, winRect{rL + rateW + u.S(8), ry, rL + rateW + u.S(8) + fbW, ry + u.S(32)})
	ry += u.S(40)
	aboutTxt := "Questions or problems? Email support@secondshift.software.\n\n" + historyLine() + "Version " + Version
	abR := winRect{rL, 0, rR, 1000}
	u.measure(aboutTxt, u.fSmall, &abR, dtWordBreak|dtNoPrefix)
	lb(viewSettings, aboutTxt, u.fSmall, &u.theme.muted, winRect{rL, ry, rR, ry + abR.h()}, dtWordBreak|dtNoPrefix)
	ry += abR.h() + pad

	cardB := max(ly, ry)
	u.rcSetCard1 = winRect{c1L, cardT, c1R, cardB}
	u.rcSetCard2 = winRect{c2L, cardT, c2R, cardB}
	if u.setMsg != "" {
		msgColor := &u.theme.down
		if u.setInfo {
			msgColor = &u.theme.ink
		}
		lb(viewSettings, u.setMsg, u.fBody, msgColor, winRect{left, cardB + u.S(8), right, u.height - u.S(6)}, dtWordBreak|dtNoPrefix)
	}
}

// Geometry shared by layout and painting.
func (u *winUI) kpiH() int32        { return u.S(64) } // History KPI tiles
func (u *winUI) toggleW() int32     { return u.S(38) } // pill switch track
func (u *winUI) toggleInset() int32 { return u.S(2) + u.toggleW() + u.S(10) }
func (u *winUI) heroBadge() int32   { return u.S(40) }

// heroTextCols returns the hero text column: a status badge sits to the left
// and the live response time to the right.
func (u *winUI) heroTextCols(inL, inR int32) (int32, int32) {
	l, r := inL+u.heroBadge()+u.S(14), inR-u.S(112)
	if r-l < u.S(200) {
		r = inR
	}
	return l, r
}

func (u *winUI) measure(s string, font uintptr, r *winRect, flags uintptr) {
	if u.memDC == 0 {
		u.ensureBuffer()
	}
	if u.memDC == 0 {
		return
	}
	old, _, _ := procSelectObject.Call(u.memDC, font)
	_, _, _ = procDrawTextW.Call(u.memDC, uintptr(unsafe.Pointer(wstr(s))), ^uintptr(0), uintptr(unsafe.Pointer(r)), flags|dtCalcRect)
	_, _, _ = procSelectObject.Call(u.memDC, old)
}

// ---- Data ----

func (u *winUI) refreshHistory() {
	now := time.Now()
	u.stats = u.store.StatsFor(u.histDays, now)
	u.outages = u.store.Outages(now.Add(-time.Duration(u.histDays) * 24 * time.Hour))
	u.weekOut = u.store.Outages(now.AddDate(0, 0, -7))
	u.coverage = u.store.DayCoverage(now.AddDate(0, 0, -7))
	send(u.list, lvmDeleteAllItems, 0, 0)
	u.rows = u.rows[:0]
	for i, o := range u.outages {
		length := "Still down"
		if o.End != nil {
			length = formatDuration(o.Duration(now))
		}
		cause := CauseInfoFor(o.Cause).Label
		if o.Note != "" {
			cause += " (end time approximate)"
		}
		startText := o.Start.Local().Format("Mon, Jan 2, 3:04:05 PM")
		u.rows = append(u.rows, [3]string{startText, length, cause})
		start := wstr(startText)
		it := lvItem{mask: 1, iItem: int32(i), pszText: start}
		send(u.list, lvmInsertItemW, 0, uintptr(unsafe.Pointer(&it)))
		for col, text := range []string{length, cause} {
			sub := lvItem{mask: 1, iSubItem: int32(col + 1), pszText: wstr(text)}
			send(u.list, lvmSetItemTextW, uintptr(i), uintptr(unsafe.Pointer(&sub)))
		}
		runtime.KeepAlive(start)
	}
	show := uintptr(swHide)
	if u.view == viewHistory && len(u.outages) > 0 {
		show = swShow
	}
	_, _, _ = procShowWindow.Call(u.list, show)
}

func (u *winUI) takeUpdate() {
	u.mu.Lock()
	had := !u.pendAt.IsZero()
	if had {
		u.status, u.lastCheck = u.pendStatus, u.pendAt
		u.points = append(u.points[:0], u.pendPoints...)
		u.pendAt = time.Time{}
	}
	title, body := u.pendTitle, u.pendBody
	u.pendTitle, u.pendBody = "", ""
	u.mu.Unlock()

	if title != "" {
		u.balloon(title, body)
	}
	if !had {
		return
	}
	if u.status.Headline != u.heroHead || u.status.Detail != u.heroDetail || (u.status.Outage != nil) != u.heroOutage {
		u.layout()
		u.invalidate(u.rcContent)
	}
	state := u.status.State
	tip := "DropTrace: " + u.status.Headline
	if len(tip) > 120 {
		tip = tip[:120]
	}
	if state != u.trayState || tip != u.trayTip {
		u.trayState, u.trayTip = state, tip
		u.notifyIcon(nimModify, nifIcon|nifTip, func(n *notifyIconData) {
			n.hIcon = u.iconFor(state)
			copyUTF16(n.szTip[:], tip)
		})
	}
	id := int64(0)
	if u.status.Outage != nil {
		id = u.status.Outage.ID
	}
	key := fmt.Sprintf("%s/%d", state, id)
	if key != u.lastKey {
		u.lastKey = key
		if u.view == viewHistory {
			u.refreshHistory()
			u.invalidate(u.rcContent)
		}
	}
	if u.WindowVisible() {
		if u.view == viewLive {
			u.invalidate(u.rcStatus)
			u.invalidate(u.rcGraph)
			u.invalidate(u.rcFoot)
			if u.motion {
				u.animUntil.Store(time.Now().Add(time.Duration(animSeconds * float64(time.Second))).UnixNano())
				u.runAnimation()
			}
		}
		u.invalidate(u.rcHeader)
	}
}

func (u *winUI) invalidate(r winRect) {
	_, _, _ = procInvalidateRect.Call(u.hwnd, uintptr(unsafe.Pointer(&r)), 0)
}

func (u *winUI) updateTimer() {
	want := u.WindowVisible() && u.view == viewLive && u.motion
	if want && !u.timerOn {
		_, _, _ = procSetTimer.Call(u.hwnd, timerAnim, 100, 0)
	} else if !want && u.timerOn {
		_, _, _ = procKillTimer.Call(u.hwnd, timerAnim)
	}
	u.timerOn = want
}

func (u *winUI) onTick() {
	u.tick++
	u.invalidate(u.rcGraph) // the graph scrolls about 10 times a second
	if u.tick%10 == 0 && u.status.Outage != nil {
		u.invalidate(u.rcStatus)
	}
}

// runAnimation draws the dot in step with the display, and only while it's moving.
func (u *winUI) runAnimation() {
	if !u.animRunning.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer u.animRunning.Store(false)
		for time.Now().UnixNano() < u.animUntil.Load() && u.WindowVisible() {
			start := time.Now()
			flushed := false
			if procDwmFlush.Find() == nil {
				r, _, _ := procDwmFlush.Call()
				flushed = r == 0
			}
			if elapsed := time.Since(start); !flushed || elapsed < 6*time.Millisecond {
				wait := 6*time.Millisecond - elapsed
				if !flushed {
					wait = 16*time.Millisecond - elapsed
				}
				if wait > 0 {
					time.Sleep(wait)
				}
			}
			if u.framePending.CompareAndSwap(false, true) {
				_, _, _ = procPostMessageW.Call(u.hwnd, wmAnimFrame, 0, 0)
			}
		}
	}()
}

// ---- Drawing helpers ----

func (u *winUI) fill(dc uintptr, r winRect, c uint32) {
	b, _, _ := procCreateSolidBrush.Call(colorRef(c))
	_, _, _ = procFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), b)
	_, _, _ = procDeleteObject.Call(b)
}

func (u *winUI) text(dc uintptr, s string, font uintptr, color uint32, r winRect, flags uintptr) {
	old, _, _ := procSelectObject.Call(dc, font)
	_, _, _ = procSetTextColor.Call(dc, colorRef(color))
	_, _, _ = procSetBkMode.Call(dc, 1)
	_, _, _ = procDrawTextW.Call(dc, uintptr(unsafe.Pointer(wstr(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|dtNoPrefix)
	_, _, _ = procSelectObject.Call(dc, old)
}

type gfx uintptr

func newGfx(dc uintptr) gfx {
	var g uintptr
	_, _, _ = procGdipCreateFromHDC.Call(dc, uintptr(unsafe.Pointer(&g)))
	_, _, _ = procGdipSetSmoothing.Call(g, 4)
	return gfx(g)
}
func (g gfx) close() { _, _, _ = procGdipDeleteGraphics.Call(uintptr(g)) }

func (g gfx) circle(c uintptr, cx, cy, r int32) {
	var b uintptr
	_, _, _ = procGdipCreateSolidFill.Call(c, uintptr(unsafe.Pointer(&b)))
	_, _, _ = procGdipFillEllipseI.Call(uintptr(g), b, uintptr(cx-r), uintptr(cy-r), uintptr(2*r), uintptr(2*r))
	_, _, _ = procGdipDeleteBrush.Call(b)
}

func (g gfx) rect(c uintptr, x, y, w, h int32) {
	var b uintptr
	_, _, _ = procGdipCreateSolidFill.Call(c, uintptr(unsafe.Pointer(&b)))
	_, _, _ = procGdipFillRectangleI.Call(uintptr(g), b, uintptr(x), uintptr(y), uintptr(w), uintptr(h))
	_, _, _ = procGdipDeleteBrush.Call(b)
}

func (g gfx) pen(c uintptr, w float32, dash bool) uintptr {
	var p uintptr
	_, _, _ = procGdipCreatePen1.Call(c, uintptr(math.Float32bits(w)), 2, uintptr(unsafe.Pointer(&p)))
	if dash {
		_, _, _ = procGdipSetPenDashStyle.Call(p, 1)
	}
	return p
}

func (g gfx) ring(c uintptr, w float32, cx, cy, r int32) {
	p := g.pen(c, w, false)
	_, _, _ = procGdipDrawEllipseI.Call(uintptr(g), p, uintptr(cx-r), uintptr(cy-r), uintptr(2*r), uintptr(2*r))
	_, _, _ = procGdipDeletePen.Call(p)
}

func (g gfx) line(c uintptr, w float32, dash bool, x1, y1, x2, y2 int32) {
	p := g.pen(c, w, dash)
	_, _, _ = procGdipDrawLineI.Call(uintptr(g), p, uintptr(x1), uintptr(y1), uintptr(x2), uintptr(y2))
	_, _, _ = procGdipDeletePen.Call(p)
}

func (g gfx) poly(c uintptr, w float32, pts []point) {
	if len(pts) < 2 {
		return
	}
	p := g.pen(c, w, false)
	_, _, _ = procGdipDrawLinesI.Call(uintptr(g), p, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	_, _, _ = procGdipDeletePen.Call(p)
}

// fillPoly fills a closed polygon.
func (g gfx) fillPoly(c uintptr, pts []point) {
	if len(pts) < 3 {
		return
	}
	var path uintptr
	_, _, _ = procGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&path)))
	if path == 0 {
		return
	}
	defer procGdipDeletePath.Call(path)
	_, _, _ = procGdipAddPathLine2I.Call(path, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	_, _, _ = procGdipClosePathFigure.Call(path)
	var b uintptr
	_, _, _ = procGdipCreateSolidFill.Call(c, uintptr(unsafe.Pointer(&b)))
	_, _, _ = procGdipFillPath.Call(uintptr(g), b, path)
	_, _, _ = procGdipDeleteBrush.Call(b)
}

func (g gfx) roundRectStroke(fill, border uintptr, borderW float32, x, y, w, h, r int32) {
	if w < 1 || h < 1 {
		return
	}
	if r < 1 {
		if fill != 0 {
			g.rect(fill, x, y, w, h)
		}
		if border != 0 && w > 1 && h > 1 {
			p := g.pen(border, borderW, false)
			_, _, _ = procGdipDrawRectangleI.Call(uintptr(g), p, uintptr(x), uintptr(y), uintptr(w-1), uintptr(h-1))
			_, _, _ = procGdipDeletePen.Call(p)
		}
		return
	}
	rw, rh := w, h
	if border != 0 {
		rw, rh = w-1, h-1
	}
	if rw < 1 || rh < 1 {
		return
	}
	if 2*r > rw {
		r = rw / 2
	}
	if 2*r > rh {
		r = rh / 2
	}
	d := 2 * r
	if d < 2 {
		if fill != 0 {
			g.rect(fill, x, y, w, h)
		}
		return
	}
	var path uintptr
	_, _, _ = procGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&path)))
	if path == 0 {
		return
	}
	defer procGdipDeletePath.Call(path)
	_, _, _ = procGdipAddPathArcI.Call(path, uintptr(x), uintptr(y), uintptr(d), uintptr(d), uintptr(math.Float32bits(180)), uintptr(math.Float32bits(90)))
	_, _, _ = procGdipAddPathArcI.Call(path, uintptr(x+rw-d), uintptr(y), uintptr(d), uintptr(d), uintptr(math.Float32bits(270)), uintptr(math.Float32bits(90)))
	_, _, _ = procGdipAddPathArcI.Call(path, uintptr(x+rw-d), uintptr(y+rh-d), uintptr(d), uintptr(d), uintptr(math.Float32bits(0)), uintptr(math.Float32bits(90)))
	_, _, _ = procGdipAddPathArcI.Call(path, uintptr(x), uintptr(y+rh-d), uintptr(d), uintptr(d), uintptr(math.Float32bits(90)), uintptr(math.Float32bits(90)))
	_, _, _ = procGdipClosePathFigure.Call(path)
	if fill != 0 {
		var b uintptr
		_, _, _ = procGdipCreateSolidFill.Call(fill, uintptr(unsafe.Pointer(&b)))
		_, _, _ = procGdipFillPath.Call(uintptr(g), b, path)
		_, _, _ = procGdipDeleteBrush.Call(b)
	}
	if border != 0 {
		p := g.pen(border, borderW, false)
		_, _, _ = procGdipDrawPath.Call(uintptr(g), p, path)
		_, _, _ = procGdipDeletePen.Call(p)
	}
}

func (g gfx) roundRect(fill, border uintptr, x, y, w, h, r int32) {
	g.roundRectStroke(fill, border, 1, x, y, w, h, r)
}

func (u *winUI) ensureBuffer() {
	if u.hwnd == 0 {
		return
	}
	var c winRect
	_, _, _ = procGetClientRect.Call(u.hwnd, uintptr(unsafe.Pointer(&c)))
	if c.r < 1 {
		c.r = 1
	}
	if c.b < 1 {
		c.b = 1
	}
	if u.memDC != 0 && u.memW == c.r && u.memH == c.b {
		return
	}
	if u.memDC != 0 {
		_, _, _ = procSelectObject.Call(u.memDC, u.memOld)
		_, _, _ = procDeleteObject.Call(u.memBmp)
		_, _, _ = procDeleteDC.Call(u.memDC)
	}
	var ps paintStruct
	_ = ps
	screen, _, _ := procGetDC.Call(u.hwnd)
	u.memDC, _, _ = procCreateCompatibleDC.Call(screen)
	u.memBmp, _, _ = procCreateCompatibleBitmap.Call(screen, uintptr(c.r), uintptr(c.b))
	u.memOld, _, _ = procSelectObject.Call(u.memDC, u.memBmp)
	_, _, _ = procReleaseDC.Call(u.hwnd, screen)
	u.memW, u.memH = c.r, c.b
}

var (
	procGetDC     = user32.NewProc("GetDC")
	procReleaseDC = user32.NewProc("ReleaseDC")
)

// ---- Painting ----

func (u *winUI) drawCard(dc uintptr, r winRect) { u.drawCardFill(dc, r, u.theme.surface) }

// drawCardFill draws a raised card: a layered soft shadow, then the card with a
// hairline edge. High contrast gets a plain 1px window-text outline instead.
func (u *winUI) drawCardFill(dc uintptr, r winRect, fill uint32) {
	if r.w() < 1 || r.h() < 1 {
		return
	}
	g := newGfx(dc)
	defer g.close()
	t := u.theme
	rad := u.S(10)
	if t.hc {
		g.roundRect(argb(fill, 255), argb(t.ink, 255), r.l, r.t, r.w(), r.h(), rad)
		return
	}
	// Widest and faintest first; each layer sits lower than the card so light falls from above.
	for _, s := range []struct{ spread, drop, alpha int32 }{{3, 3, 8}, {2, 2, 14}, {0, 1, 22}} {
		e, d := u.S(s.spread), u.S(s.drop)
		g.roundRect(argb(t.shadow, uint32(s.alpha)), 0, r.l-e, r.t-e+d, r.w()+2*e, r.h()+2*e, rad+e)
	}
	g.roundRect(argb(fill, 255), argb(t.line, 255), r.l, r.t, r.w(), r.h(), rad)
}

func (u *winUI) paint() {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(u.hwnd, uintptr(unsafe.Pointer(&ps)))
	u.ensureBuffer()
	d := ps.rc
	dc := u.memDC
	if u.rcHeader.overlaps(d) {
		u.paintHeader(dc)
	}
	switch u.view {
	case viewLive:
		if bgR, ok := intersectRect(u.rcContent, d); ok {
			u.fill(dc, bgR, u.theme.bg)
		}
		if u.rcStatus.overlaps(d) {
			u.paintStatus(dc)
		}
		if u.rcGraph.overlaps(d) {
			u.paintGraph(dc)
		}
		if u.rcFoot.overlaps(d) {
			u.paintFoot(dc)
		}
	case viewHistory:
		if u.rcContent.overlaps(d) {
			u.fill(dc, u.rcContent, u.theme.bg)
			u.paintHistory(dc)
		}
	default:
		if u.rcContent.overlaps(d) {
			u.fill(dc, u.rcContent, u.theme.bg)
			switch u.view {
			case viewReport:
				u.drawCard(dc, u.rcRepCard1)
				u.drawCard(dc, u.rcRepCard2)
				g := newGfx(dc)
				t := u.theme
				for _, box := range u.repEditBoxes {
					edge := t.tone(t.ink, t.line, 0.15) // a touch firmer than the card hairline
					g.roundRect(argb(t.input, 255), argb(edge, 255), box.l, box.t, box.w(), box.h(), u.S(6))
				}
				g.close()
			case viewSettings:
				u.drawCard(dc, u.rcSetCard1)
				u.drawCard(dc, u.rcSetCard2)
			}
			for _, l := range u.labels {
				if l.view == u.view && l.text != "" {
					u.text(dc, l.text, l.font, *l.color, l.r, l.flags)
				}
			}
		}
	}
	_, _, _ = procBitBlt.Call(hdc, uintptr(d.l), uintptr(d.t), uintptr(d.w()), uintptr(d.h()), dc, uintptr(d.l), uintptr(d.t), 0x00CC0020)
	_, _, _ = procEndPaint.Call(u.hwnd, uintptr(unsafe.Pointer(&ps)))
}

func (u *winUI) stateColor() uint32 {
	switch u.status.State {
	case "online":
		return u.theme.up
	case "outage":
		return u.theme.down
	}
	return u.theme.warn
}

func (u *winUI) paintHeader(dc uintptr) {
	t := u.theme
	left := u.S(12)
	u.fill(dc, u.rcHeader, t.bg)

	// Brand: the app's own icon (same resource as the taskbar/title bar), then the name.
	// Drawn with plain GDI before GDI+ takes the DC.
	titleX := u.rcBrand.l
	if u.brandIcon != 0 {
		sz := u.brandSize()
		mx, my := u.rcBrand.l, (u.rcHeader.b-sz)/2
		_, _, _ = procDrawIconEx.Call(dc, uintptr(mx), uintptr(my), u.brandIcon, uintptr(sz), uintptr(sz), 0, 0, 3 /*DI_NORMAL*/)
		titleX = mx + sz + u.S(9)
	}

	g := newGfx(dc)
	defer g.close()
	u.text(dc, "DropTrace", u.fTitle, t.ink, winRect{titleX, 0, u.rcBrand.r + u.S(4), u.rcHeader.b}, dtSingleLine|dtVCenter)

	ns := u.rcNavStrip
	edge := argb(t.line, 255)
	if t.hc {
		edge = argb(t.ink, 255)
	}
	g.roundRect(argb(t.surface, 255), edge, ns.l, ns.t, ns.w(), ns.h(), ns.h()/2)

	// A pulse fires on every finished check, so you can see that it's running.
	right := u.width - left
	txt := "Waiting for the first check"
	if !u.lastCheck.IsZero() {
		txt = "Checking every second"
		if !u.WindowVisible() {
			txt = "Checking in the tray"
		}
		if showFPS {
			txt = fmt.Sprintf("%d frames/s in 2s window", u.fps)
		}
	}
	tw := winRect{0, 0, 1000, 100}
	u.measure(txt, u.fSmall, &tw, dtSingleLine|dtNoPrefix)
	if right-tw.w()-u.S(22) < ns.r+u.S(12) {
		return // too narrow; the nav wins
	}
	u.text(dc, txt, u.fSmall, t.muted, winRect{right - tw.w() - u.S(2), 0, right, u.rcHeader.b}, dtRight|dtSingleLine|dtVCenter)
	cx, cy := right-tw.w()-u.S(14), u.rcHeader.b/2
	since := time.Since(u.lastCheck).Seconds()
	col := u.stateColor()
	g.circle(argb(col, 255), cx, cy, u.S(5))
	if u.motion && since >= 0 && since < 0.7 && !u.lastCheck.IsZero() {
		p := since / 0.7
		g.ring(argb(col, uint32(200*(1-p))), float32(u.S(2)), cx, cy, u.S(5)+int32(p*float64(u.S(9))))
	}
}

func (u *winUI) paintStatus(dc uintptr) {
	t := u.theme
	tint := t.stateTint(u.status.State)
	u.drawCardFill(dc, u.rcStatus, tint)
	left, right := u.heroTextCols(u.rcHero.l, u.rcHero.r)
	y := u.rcHero.t
	u.paintHeroBadge(dc, tint)
	if right < u.rcHero.r {
		u.paintHeroFigure(dc, right+u.S(12), u.rcHero.r)
	}
	head := u.heroHead
	hr := winRect{left, y, right, u.rcHero.b}
	calc := hr
	u.measure(head, u.fHero, &calc, dtWordBreak|dtNoPrefix)
	u.text(dc, head, u.fHero, t.ink, hr, dtWordBreak)
	y = calc.b + u.S(6)
	dr := winRect{left, y, right, u.rcHero.b}
	calc = dr
	u.measure(u.status.Detail, u.fBody, &calc, dtWordBreak|dtNoPrefix)
	u.text(dc, u.status.Detail, u.fBody, t.muted, dr, dtWordBreak)
	y = calc.b + u.S(4)
	if o := u.status.Outage; o != nil {
		s := fmt.Sprintf("Down for %s, since %s", formatDuration(time.Since(o.Start)), o.Start.Local().Format("3:04:05 PM"))
		u.text(dc, s, u.fBold, t.ink, winRect{left, y, right, y + u.S(22)}, dtSingleLine)
	}
	divY := (u.rcHero.b + u.rcPath.t) / 2
	divCol := t.line
	if !t.hc {
		divCol = mix(tint, t.ink, 0.12)
	}
	u.fill(dc, winRect{u.rcHero.l, divY, u.rcHero.r, divY + 1}, divCol)
	u.paintPath(dc)
}

// paintHeroBadge draws the round state glyph left of the headline.
func (u *winUI) paintHeroBadge(dc uintptr, tint uint32) {
	t := u.theme
	col := u.stateColor()
	d := u.heroBadge()
	cx, cy := u.rcHero.l+d/2, u.rcHero.t+u.S(24)
	g := newGfx(dc)
	defer g.close()
	if !t.hc {
		g.circle(argb(col, 46), cx, cy, d/2+u.S(5))
	}
	g.circle(argb(col, 255), cx, cy, d/2)
	mark := argb(tint, 255)
	w := float32(max(1, u.S(3)))
	s := u.S(7)
	switch u.status.State {
	case "online":
		g.poly(mark, w, []point{{cx - s, cy}, {cx - u.S(2), cy + s - u.S(2)}, {cx + s + u.S(1), cy - s + u.S(2)}})
	case "outage":
		g.line(mark, w, false, cx-s+u.S(1), cy-s+u.S(1), cx+s-u.S(1), cy+s-u.S(1))
		g.line(mark, w, false, cx-s+u.S(1), cy+s-u.S(1), cx+s-u.S(1), cy-s+u.S(1))
	case "starting":
		for i := int32(-1); i <= 1; i++ {
			g.circle(mark, cx+i*u.S(7), cy, u.S(2))
		}
	default: // checking: a check failed or the connection is coming back
		g.line(mark, w, false, cx, cy-s, cx, cy+u.S(2))
		g.circle(mark, cx, cy+s-u.S(1), u.S(2))
	}
}

// latest returns the newest response time and whether the newest check got a reply.
func (u *winUI) latest() (ms int, ok bool) {
	ms, ok = -1, true
	for _, p := range u.points {
		if p.Ms >= 0 || !p.OK {
			ms, ok = p.Ms, p.OK
		}
	}
	return ms, ok
}

// paintHeroFigure shows the live response time at the right of the hero.
func (u *winUI) paintHeroFigure(dc uintptr, l, r int32) {
	t := u.theme
	ms, ok := u.latest()
	fig, col := "--", t.muted
	switch {
	case !ok:
		fig, col = "No reply", t.down
	case ms >= 0 && ms < 1:
		fig, col = "<1 ms", t.ink
	case ms >= 0:
		fig, col = fmt.Sprintf("%d ms", ms), t.ink
	}
	y := u.rcHero.t + u.S(4)
	u.text(dc, fig, u.fFig, col, winRect{l, y, r, y + u.S(36)}, dtRight|dtSingleLine|dtVCenter|dtEndEllipsis)
	u.text(dc, "response time", u.fSmall, t.muted, winRect{l, y + u.S(36), r, y + u.S(56)}, dtRight|dtSingleLine|dtEndEllipsis)
}

const (
	animSeconds = 0.9  // how long frames are drawn after each check
	dotTravel   = 0.7  // how long the dot takes to move along the path
	rippleTime  = 0.35 // how long a stop's ring lasts
)

// dotProgress eases the dot in and out, which reads as smoother than a constant speed.
func dotProgress(t float64) float64 { return (1 - math.Cos(math.Pi*t)) / 2 }

// dotTimeAt returns when the dot reaches a fraction of its trip.
func dotTimeAt(frac float64) float64 { return math.Acos(1-2*frac) / math.Pi }

func (u *winUI) pathX(i int) int32 {
	span := u.rcPath.w() / 4
	return u.rcPath.l + u.S(16) + int32(i)*span
}

func (u *winUI) hopColor(state string) uint32 {
	switch state {
	case "up":
		return u.theme.up
	case "down":
		return u.theme.down
	}
	return u.theme.unk
}

// drawPathLayer draws the parts that only change when a check result changes.
func (u *winUI) drawPathLayer() {
	if u.width < 1 || u.rcPath.b < 1 {
		return
	}
	cardBg := u.theme.stateTint(u.status.State) // must match the hero card behind it
	var key strings.Builder
	fmt.Fprintf(&key, "%d %d %d %x %x %x %x %x %v|", u.width, u.height, u.dpi,
		cardBg, u.theme.ink, u.theme.up, u.theme.down, u.theme.line, u.theme.hc)
	for _, h := range u.status.Hops {
		key.WriteString(h.State + h.Detail + "|")
	}
	fmt.Fprintf(&key, "%d %d %d %d", u.rcPath.l, u.rcPath.t, u.rcPath.r, u.rcPath.b)
	if key.String() == u.pathKey && u.pathDC != 0 {
		return
	}
	u.pathKey = key.String()
	if u.pathDC != 0 {
		_, _, _ = procSelectObject.Call(u.pathDC, u.pathOld)
		_, _, _ = procDeleteObject.Call(u.pathBmp)
		_, _, _ = procDeleteDC.Call(u.pathDC)
	}
	screen, _, _ := procGetDC.Call(u.hwnd)
	u.pathDC, _, _ = procCreateCompatibleDC.Call(screen)
	u.pathBmp, _, _ = procCreateCompatibleBitmap.Call(screen, uintptr(u.width), uintptr(u.rcPath.b))
	u.pathOld, _, _ = procSelectObject.Call(u.pathDC, u.pathBmp)
	_, _, _ = procReleaseDC.Call(u.hwnd, screen)

	dc := u.pathDC
	u.fill(dc, u.rcPath, cardBg)
	hops := u.status.Hops
	if len(hops) != 4 {
		return
	}
	span := u.rcPath.w() / 4
	cy := u.rcPath.t + u.S(24)
	r := u.S(15)
	g := newGfx(dc)
	defer g.close()
	t := u.theme
	for i := 0; i < 3; i++ {
		a, b := hops[i], hops[i+1]
		switch {
		case b.State == "up" && a.State == "up":
			g.line(argb(t.up, 255), float32(u.S(4)), false, u.pathX(i), cy, u.pathX(i+1), cy)
		case a.State == "down" || b.State == "down":
			g.line(argb(t.down, 255), float32(u.S(3)), true, u.pathX(i), cy, u.pathX(i+1), cy)
		default:
			idle := t.line
			if !t.hc {
				idle = mix(cardBg, t.ink, 0.18)
			}
			g.line(argb(idle, 255), float32(u.S(4)), false, u.pathX(i), cy, u.pathX(i+1), cy)
		}
	}
	for i, h := range hops {
		x := u.pathX(i)
		c := u.hopColor(h.State)
		g.circle(argb(cardBg, 255), x, cy, r)
		if h.State == "down" {
			g.circle(argb(c, 255), x, cy, r)
		} else {
			g.ring(argb(c, 255), float32(u.S(4)), x, cy, r-u.S(2))
		}
		mark := argb(c, 255)
		s := u.S(5)
		switch h.State {
		case "up":
			g.line(mark, float32(u.S(2)), false, x-s, cy, x-u.S(1), cy+s-u.S(1))
			g.line(mark, float32(u.S(2)), false, x-u.S(1), cy+s-u.S(1), x+s+u.S(1), cy-s+u.S(1))
		case "down":
			cross := argb(cardBg, 255)
			g.line(cross, float32(u.S(2)), false, x-s, cy-s, x+s, cy+s)
			g.line(cross, float32(u.S(2)), false, x-s, cy+s, x+s, cy-s)
		default:
			u.text(dc, "?", u.fBold, c, winRect{x - r, cy - r, x + r, cy + r}, dtCenter|dtVCenter|dtSingleLine)
		}
		tx := u.rcPath.l + int32(i)*span
		tr := winRect{tx, cy + u.S(21), tx + span - u.S(10), cy + u.S(43)}
		u.text(dc, h.Name, u.fBold, t.ink, tr, dtSingleLine|dtEndEllipsis)
		dr := winRect{tx, tr.b, tx + span - u.S(10), u.rcPath.b}
		u.text(dc, h.Detail, u.fSmall, t.muted, dr, dtWordBreak)
	}
}

func (u *winUI) paintPath(dc uintptr) {
	u.drawPathLayer()
	r0 := u.rcPath
	_, _, _ = procBitBlt.Call(dc, uintptr(r0.l), uintptr(r0.t), uintptr(r0.w()), uintptr(r0.h()), u.pathDC, uintptr(r0.l), uintptr(r0.t), 0x00CC0020)
	hops := u.status.Hops
	if len(hops) != 4 || !u.motion || u.lastCheck.IsZero() {
		return
	}
	since := time.Since(u.lastCheck).Seconds()
	if since < 0 || since >= animSeconds {
		return
	}

	// How far the latest check got along the path.
	reach := 0
	for i := 1; i < 4; i++ {
		if hops[i].State == "down" {
			reach = i
			break
		}
		if hops[i].State == "up" || (i == 1 && hops[2].State == "up") {
			reach = i
		}
	}
	t := u.theme
	cy := u.rcPath.t + u.S(24)
	start, end := u.pathX(0), u.pathX(reach)
	g := newGfx(dc)
	defer g.close()

	for i := 0; i <= reach; i++ {
		arrive := 0.0
		if end > start {
			arrive = dotTravel * dotTimeAt(float64(u.pathX(i)-start)/float64(end-start))
		}
		age := since - arrive
		if age >= 0 && age < rippleTime {
			q := age / rippleTime
			g.ring(argb(u.hopColor(hops[i].State), uint32(170*(1-q))), float32(u.S(2)), u.pathX(i), cy, u.S(15)+int32(q*float64(u.S(10))))
		}
	}
	if since >= dotTravel || end <= start {
		return
	}
	at := func(s float64) int32 {
		if s < 0 {
			s = 0
		}
		return start + int32(float64(end-start)*dotProgress(s/dotTravel))
	}
	// A short fading trail keeps the fast middle of the trip from looking like jumps.
	for i := 4; i >= 1; i-- {
		g.circle(argb(t.accent, uint32(110-i*22)), at(since-float64(i)*0.012), cy, u.S(6)-int32(i)*u.S(6)/8)
	}
	g.circle(argb(t.accent, 255), at(since), cy, u.S(6))
}

func (u *winUI) paintGraph(dc uintptr) {
	t := u.theme
	u.drawCard(dc, u.rcGraph)
	padH := u.S(12)
	padV := u.livePadV
	if padV < u.S(6) {
		padV = u.S(6)
	}
	left, right := u.rcGraph.l+padH, u.rcGraph.r-padH
	top := u.rcGraph.t + padV
	u.text(dc, "Internet response time, last 2 minutes", u.fBold, t.ink, winRect{left, top, right - u.S(150), top + u.S(24)}, dtSingleLine|dtVCenter|dtEndEllipsis)

	now := time.Now()
	const window = 120.0
	gut := u.S(60)
	pl, pr := left+gut, right
	pt, pb := top+u.S(28), u.rcGraph.b-padV-u.S(20)
	if pb-pt < u.S(20) || pr-pl < u.S(50) {
		return
	}
	xOf := func(tm time.Time) int32 {
		return pr - int32(now.Sub(tm).Seconds()/window*float64(pr-pl))
	}
	lastMs, lastOK := u.latest()
	scale := GraphScale(u.points, now)
	yOf := func(ms int) int32 { return pb - int32(float64(ms)/float64(scale)*float64(pb-pt)) }

	g := newGfx(dc)
	defer g.close()

	// Live readout in a pill badge.
	now2, pillInk := "Waiting for checks", t.muted
	if !lastOK {
		now2, pillInk = "No response", t.down
	} else if lastMs >= 0 {
		now2, pillInk = msText(lastMs)+" now", t.accent
	}
	pw := winRect{0, 0, 1000, 100}
	u.measure(now2, u.fBold, &pw, dtSingleLine|dtNoPrefix)
	pill := winRect{right - pw.w() - u.S(24), top, right, top + u.S(24)}
	if t.hc {
		g.roundRect(argb(t.surface, 255), argb(t.ink, 255), pill.l, pill.t, pill.w(), pill.h(), pill.h()/2)
		pillInk = t.ink
	} else {
		g.roundRect(argb(t.tone(pillInk, t.surface, 0.12), 255), 0, pill.l, pill.t, pill.w(), pill.h(), pill.h()/2)
	}
	u.text(dc, now2, u.fBold, pillInk, pill, dtCenter|dtVCenter|dtSingleLine)

	for i, ms := range []int{0, scale / 2, scale} {
		y := yOf(ms)
		col := argb(t.line, 255)
		if !t.hc && i > 0 {
			col = argb(t.line, 150) // the baseline stays solid; the rest are soft guides
		}
		g.line(col, 1, i > 0 && !t.hc, pl, y, pr, y)
		u.text(dc, fmt.Sprintf("%d ms", ms), u.fSmall, t.muted, winRect{left, y - u.S(10), pl - u.S(8), y + u.S(10)}, dtRight|dtSingleLine|dtVCenter)
	}
	u.text(dc, "2 min ago", u.fSmall, t.muted, winRect{pl, pb + u.S(3), pl + u.S(120), pb + u.S(21)}, dtSingleLine)
	u.text(dc, "1 min ago", u.fSmall, t.muted, winRect{(pl+pr)/2 - u.S(60), pb + u.S(3), (pl+pr)/2 + u.S(60), pb + u.S(21)}, dtSingleLine|dtCenter)
	u.text(dc, "Now", u.fSmall, t.muted, winRect{pr - u.S(60), pb + u.S(3), pr, pb + u.S(21)}, dtRight|dtSingleLine)

	var seg []point
	var head *point
	var prev time.Time
	flush := func() {
		if len(seg) >= 2 && !t.hc {
			// Close the line down to the baseline and fill it softly.
			area := append(seg[:len(seg):len(seg)], point{seg[len(seg)-1].x, pb}, point{seg[0].x, pb})
			g.fillPoly(argb(t.accent, 40), area)
		}
		g.poly(argb(t.accent, 255), float32(u.S(2)), seg)
		seg = seg[:0]
	}
	for i, p := range u.points {
		x := xOf(p.T)
		if x < pl {
			prev = p.T
			continue
		}
		if !p.OK {
			next := now
			if i+1 < len(u.points) {
				next = u.points[i+1].T
			}
			nx := xOf(next)
			if nx > pr {
				nx = pr
			}
			w := nx - x
			if w < u.S(2) {
				w = u.S(2)
			}
			g.rect(argb(t.down, 70), x, pt, w, pb-pt)
			g.rect(argb(t.down, 255), x, pt, w, u.S(3))
			flush()
			prev = p.T
			continue
		}
		if p.Ms < 0 {
			continue
		}
		if !prev.IsZero() && p.T.Sub(prev) > 12*time.Second {
			flush()
		}
		ms := p.Ms
		if ms > scale {
			ms = scale
		}
		pnt := point{x, yOf(ms)}
		seg = append(seg, pnt)
		head = &pnt
		prev = p.T
	}
	flush()
	if head != nil && lastOK {
		g.circle(argb(t.accent, 255), head.x, head.y, u.S(4))
	}
	if len(u.points) == 0 {
		u.text(dc, "The first checks will appear here.", u.fBody, t.muted, winRect{pl, pt, pr, pb}, dtCenter|dtVCenter|dtSingleLine)
	}

	// Hover shows the exact value at that moment.
	if u.mouseIn && u.mouse.x >= pl && u.mouse.x <= pr && u.mouse.y >= pt && u.mouse.y <= pb {
		bestD := int32(1 << 30)
		var best *CheckPoint
		for i := range u.points {
			d := xOf(u.points[i].T) - u.mouse.x
			if d < 0 {
				d = -d
			}
			if d < bestD {
				bestD, best = d, &u.points[i]
			}
		}
		if best != nil && bestD < u.S(24) {
			bx := xOf(best.T)
			g.line(argb(t.ink, 120), 1, false, bx, pt, bx, pb)
			val := "No response"
			if best.OK {
				val = "Reachable"
				if best.Ms >= 0 {
					val = msText(best.Ms)
				}
			}
			u.tip(dc, best.T.Format("3:04:05 PM")+": "+val, bx, pt+u.S(6))
		}
	}
}

// tip draws a small label that stays inside the window.
func (u *winUI) tip(dc uintptr, s string, x, y int32) {
	r := winRect{0, 0, u.S(340), 200}
	u.measure(s, u.fSmall, &r, dtWordBreak|dtNoPrefix)
	w, h := r.w()+u.S(16), r.h()+u.S(10)
	l := x + u.S(8)
	if l+w > u.width-u.S(8) {
		l = x - w - u.S(8)
	}
	if l < u.S(8) {
		l = u.S(8)
	}
	box := winRect{l, y, l + w, y + h}
	t := u.theme
	g := newGfx(dc)
	g.roundRect(argb(t.ink, 255), argb(t.line, 255), box.l, box.t, box.w(), box.h(), u.S(6))
	g.close()
	box.l += u.S(8)
	box.t += u.S(5)
	u.text(dc, s, u.fSmall, t.bg, box, dtWordBreak)
}

func (u *winUI) paintHistory(dc uintptr) {
	t := u.theme
	gap := u.S(12)
	pad := u.S(12)
	y := u.rcHeader.b + gap
	titleR := u.width - gap - (3*u.S(76) + 2*u.S(4)) - gap
	u.text(dc, "History", u.fH2, t.ink, winRect{gap, y, titleR, y + u.S(32)}, dtSingleLine|dtVCenter)

	u.drawCard(dc, u.rcHistCard)
	u.drawCard(dc, u.rcListCard)

	s := u.stats
	up := "Not enough data"
	if s.UptimePercent != nil {
		up = fmt.Sprintf("%.2f%%", *s.UptimePercent)
	}
	longest := "None"
	if s.Count > 0 {
		longest = formatDuration(time.Duration(s.LongestSeconds) * time.Second)
	}
	word := "outages"
	if s.Count == 1 {
		word = "outage"
	}
	figs := [][2]string{{itoa(s.Count), word}, {formatDuration(time.Duration(s.DowntimeSeconds) * time.Second), "total downtime"},
		{longest, "longest outage"}, {up, "available while monitored"}, {formatDuration(time.Duration(s.MonitoredSeconds) * time.Second), "monitored"}}
	inL, inR := u.rcStrips.l, u.rcStrips.r
	fy := u.rcStrips.t
	g := newGfx(dc)
	defer g.close()

	// KPI tiles.
	tileGap := u.S(8)
	fw := (inR - inL - 4*tileGap) / 5
	tileBg := t.tone(t.ink, t.surface, 0.04)
	for i, f := range figs {
		x := inL + int32(i)*(fw+tileGap)
		var edge uintptr
		if t.hc {
			edge = argb(t.ink, 255)
		}
		g.roundRect(argb(tileBg, 255), edge, x, fy, fw, u.kpiH(), u.S(8))
		tx := winRect{x + u.S(10), fy + u.S(6), x + fw - u.S(8), fy + u.S(36)}
		u.text(dc, f[0], u.fFig, t.ink, tx, dtSingleLine|dtVCenter|dtEndEllipsis)
		u.text(dc, f[1], u.fSmall, t.muted, winRect{tx.l, fy + u.S(36), tx.r, fy + u.kpiH() - u.S(4)}, dtSingleLine|dtEndEllipsis)
	}

	// One row per day, with outages marked by time of day.
	u.marks = u.marks[:0]
	now := time.Now()
	labelW := u.S(96)
	tl, tr := inL+labelW, inR
	ty := fy + u.kpiH() + u.S(10)
	for i := 0; i < 7; i++ {
		d := time.Date(now.Year(), now.Month(), now.Day()-i, 0, 0, 0, 0, now.Location())
		next := d.AddDate(0, 0, 1)
		length := next.Sub(d).Seconds()
		ry := ty + int32(i)*u.S(22)
		u.text(dc, d.Format("Mon, Jan 2"), u.fSmall, t.muted, winRect{inL, ry, tl - u.S(6), ry + u.S(20)}, dtSingleLine|dtVCenter)
		bar := winRect{tl, ry + u.S(5), tr, ry + u.S(17)}
		rad := bar.h() / 2
		has := u.coverage[d.Format("2006-01-02")] > 0
		for _, o := range u.weekOut {
			end := now
			if o.End != nil {
				end = *o.End
			}
			if end.After(d) && o.Start.Before(next) {
				has = true
			}
		}
		// Unmonitored time gets a faint track; monitored time a solid one.
		if t.hc {
			g.roundRect(0, argb(t.muted, 255), bar.l, bar.t, bar.w(), bar.h(), rad)
		} else {
			g.roundRect(argb(mix(t.surface, t.track, 0.45), 255), 0, bar.l, bar.t, bar.w(), bar.h(), rad)
		}
		if has {
			fillR := bar
			if i == 0 {
				fillR.r = tl + int32(now.Sub(d).Seconds()/length*float64(tr-tl))
			}
			var edge uintptr
			if t.hc && t.track == t.surface {
				edge = argb(t.line, 255)
			}
			g.roundRect(argb(t.track, 255), edge, fillR.l, fillR.t, fillR.w(), fillR.h(), rad)
		}
		for _, o := range u.weekOut {
			end := now
			if o.End != nil {
				end = *o.End
			}
			if !end.After(d) || !o.Start.Before(next) {
				continue
			}
			a, b := o.Start, end
			if a.Before(d) {
				a = d
			}
			if b.After(next) {
				b = next
			}
			x1 := tl + int32(a.Sub(d).Seconds()/length*float64(tr-tl))
			x2 := tl + int32(b.Sub(d).Seconds()/length*float64(tr-tl))
			if x2-x1 < u.S(3) {
				x2 = x1 + u.S(3)
			}
			if x2 > tr {
				x1, x2 = max(tl, tr-(x2-x1)), tr
			}
			mr := winRect{x1, bar.t, x2, bar.b}
			g.roundRect(argb(t.down, 255), 0, mr.l, mr.t, mr.w(), mr.h(), min(rad, mr.w()/2))
			hit := mr
			hit.l -= u.S(3)
			hit.r += u.S(3)
			u.marks = append(u.marks, markRect{hit, fmt.Sprintf("%s. Down %s. %s.", o.Start.Local().Format("Mon, Jan 2, 3:04 PM"), formatDuration(o.Duration(now)), CauseInfoFor(o.Cause).Label)})
		}
	}
	ay := ty + 7*u.S(22)
	for i, name := range []string{"12 AM", "6 AM", "12 PM", "6 PM", "12 AM"} {
		x := tl + int32(i)*(tr-tl)/4
		flags := uintptr(dtCenter)
		r := winRect{x - u.S(40), ay, x + u.S(40), ay + u.S(20)}
		if i == 0 {
			r.l, flags = x, dtLeft
		}
		if i == 4 {
			r.r, flags = x, dtRight
		}
		u.text(dc, name, u.fSmall, t.muted, r, flags|dtSingleLine)
	}
	if len(u.outages) == 0 {
		u.text(dc, "No outages logged in this period. DropTrace adds them here when your connection drops.", u.fBody, t.muted,
			winRect{u.rcListCard.l + pad, u.rcListCard.t + pad, u.rcListCard.r - pad, u.rcListCard.b - pad}, dtWordBreak)
	} else {
		// Our own header row, aligned with the columns drawListRow uses.
		h := u.rcListHead
		for col, title := range listTitles {
			r := winRect{h.l + u.colX[col] + u.S(10), h.t, h.l + u.colX[col+1] - u.S(6), h.b}
			u.text(dc, title, u.fBold, t.muted, r, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		}
		u.fill(dc, winRect{h.l, h.b - 1, h.r, h.b}, t.line)
	}
	if u.mouseIn {
		for _, mk := range u.marks {
			if mk.r.has(u.mouse.x, u.mouse.y) {
				u.tip(dc, mk.text, u.mouse.x, mk.r.t-u.S(30))
				break
			}
		}
	}
}

func (u *winUI) paintFoot(dc uintptr) {
	u.fill(dc, u.rcFoot, u.theme.bg)
	m := u.S(12)
	u.text(dc, "Checks run every second while this window is open and every 3 seconds in the tray.", u.fSmall, u.theme.muted,
		winRect{m, u.rcFoot.t, u.width - m, u.rcFoot.b}, dtSingleLine|dtVCenter|dtEndEllipsis)
}

func (u *winUI) controlParentBg(c *control) uint32 {
	if c.onCard {
		return u.theme.surface
	}
	return u.theme.bg
}

func (u *winUI) drawButton(di *drawItemStruct) {
	c := u.byHwnd[di.hwndItem]
	if c == nil {
		return
	}
	t := u.theme
	dc := di.hDC
	r := di.rc
	pressed := di.itemState&odsSelected != 0
	focus := di.itemState&odsFocus != 0 && di.itemState&odsNoFocusRect == 0 // keyboard use only
	parentBg := u.controlParentBg(c)
	u.fill(dc, r, parentBg)
	g := newGfx(dc)
	defer g.close()
	font := u.fBody
	hcEdge := t.hc && t.track == t.surface // high contrast themes where fills can't show state
	rad := u.S(8)
	switch c.kind {
	case kindNav:
		rad = r.h() / 2
		col := t.muted
		var pillFill, pillEdge uintptr
		switch {
		case c.on:
			pillFill, col, font = argb(t.accent, 255), t.accentInk, u.fBold
		case pressed && hcEdge:
			pillEdge, col = argb(t.ink, 255), t.ink
		case pressed:
			pillFill, col = argb(t.tone(t.ink, parentBg, 0.14), 255), t.ink
		case c.hover && hcEdge:
			pillEdge, col = argb(t.accent, 255), t.ink
		case c.hover:
			pillFill, col = argb(t.tone(t.ink, parentBg, 0.07), 255), t.ink
		}
		if pillFill != 0 || pillEdge != 0 {
			g.roundRect(pillFill, pillEdge, r.l, r.t, r.w(), r.h(), rad)
		}
		u.text(dc, c.text, font, col, r, dtCenter|dtVCenter|dtSingleLine)
	case kindSeg:
		// Tonal chips: no outline outside high contrast, the chosen one in the accent.
		bg, ink, edge := t.tone(t.ink, parentBg, 0.06), t.ink, t.tone(t.ink, parentBg, 0.06)
		if t.hc {
			edge = t.line
		}
		switch {
		case c.on && pressed:
			bg, ink, edge, font = t.ink, parentBg, t.ink, u.fBold
		case c.on:
			bg, ink, edge, font = t.accent, t.accentInk, t.accent, u.fBold
		case pressed:
			bg = t.tone(t.ink, parentBg, 0.16)
			if t.hc {
				edge = t.muted
			} else {
				edge = bg
			}
		case c.hover && hcEdge:
			edge = t.accent
		case c.hover:
			bg = t.tone(t.ink, parentBg, 0.11)
			edge = bg
		}
		g.roundRect(argb(bg, 255), argb(edge, 255), r.l, r.t, r.w(), r.h(), rad)
		u.text(dc, c.text, font, ink, r, dtCenter|dtVCenter|dtSingleLine|dtEndEllipsis)
	case kindPrimary, kindSecondary, kindDanger:
		// Primary is solid accent; secondary and danger are tonal fills of their ink color.
		base := t.accent
		if c.kind == kindDanger {
			base = t.down
		}
		bg, ink, edge := t.tone(base, parentBg, 0.07), base, t.tone(base, parentBg, 0.07)
		if t.hc {
			edge = base
		}
		if c.kind == kindPrimary {
			bg, ink, edge = t.accent, t.accentInk, t.accent
			if c.hover && !pressed && !t.hc {
				bg = mix(t.accent, t.ink, 0.12)
				edge = bg
			}
		} else if pressed {
			bg = t.tone(base, parentBg, 0.14)
			if !t.hc {
				edge = bg
			} else {
				bg = t.line
			}
		} else if c.hover {
			if hcEdge {
				edge = t.accent
			} else {
				bg = t.tone(base, parentBg, 0.10)
				if !t.hc {
					edge = bg
				}
			}
		}
		if pressed && c.kind == kindPrimary {
			bg, ink, edge = t.ink, parentBg, t.ink
		}
		g.roundRect(argb(bg, 255), argb(edge, 255), r.l, r.t, r.w(), r.h(), rad)
		u.text(dc, c.text, u.fBold, ink, r, dtCenter|dtVCenter|dtSingleLine|dtEndEllipsis)
	case kindCheck:
		// Pill switch: same hit area as before, label after the switch.
		rad = r.h() / 2
		tw, th := u.toggleW(), u.S(20)
		bx := winRect{r.l + u.S(2), r.t + (r.h()-th)/2, r.l + u.S(2) + tw, r.t + (r.h()-th)/2 + th}
		knobR := u.S(6)
		var trackFill, trackEdge, knob uint32
		if c.on {
			trackFill, trackEdge, knob = t.accent, t.accent, t.accentInk
			if c.hover && !t.hc {
				trackFill = mix(t.accent, t.ink, 0.12)
				trackEdge = trackFill
			}
		} else {
			trackFill, trackEdge, knob = parentBg, t.muted, t.muted
			if c.hover || pressed {
				trackEdge, knob = t.ink, t.ink
				if !t.hc {
					trackFill = t.tone(t.ink, parentBg, 0.06)
				}
			}
		}
		if pressed {
			knobR = u.S(7)
		}
		g.roundRectStroke(argb(trackFill, 255), argb(trackEdge, 255), float32(max(1, u.S(1))), bx.l, bx.t, bx.w(), bx.h(), bx.h()/2)
		kx := bx.l + bx.h()/2
		if c.on {
			kx = bx.r - bx.h()/2
		}
		g.circle(argb(knob, 255), kx, bx.t+bx.h()/2, knobR)
		tr := r
		tr.l = r.l + u.toggleInset()
		u.text(dc, c.text, u.fBody, t.ink, tr, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	}
	if focus {
		fc := t.accent
		if c.kind == kindPrimary || ((c.kind == kindSeg || c.kind == kindNav) && c.on) {
			fc = t.ink
		}
		if c.kind == kindCheck {
			rad = u.S(6)
		}
		g.roundRectStroke(0, argb(fc, 255), float32(max(1, u.S(2))), r.l+1, r.t+1, r.w()-2, r.h()-2, rad)
	}
}

// ---- Actions ----

func (u *winUI) selectOne(ids []int, chosen int) {
	for _, id := range ids {
		c := u.controls[id]
		c.on = id == chosen
		_, _, _ = procInvalidateRect.Call(c.hwnd, 0, 0)
	}
}

func (u *winUI) setCheck(id int, on bool) {
	c := u.controls[id]
	c.on = on
	_, _, _ = procInvalidateRect.Call(c.hwnd, 0, 0)
}

func (u *winUI) showSettingsMsg(s string) {
	u.setMsg, u.setInfo = s, false
	u.layout()
	u.invalidate(u.rcContent)
}

func (u *winUI) showReportMsg(s string, isErr bool) {
	u.repMsg, u.repErr = s, isErr
	u.layout()
	u.invalidate(u.rcContent)
}

func (u *winUI) editText(id int) string {
	h := u.edits[id]
	n, _, _ := procGetWindowTextLengthW.Call(h)
	buf := make([]uint16, n+1)
	_, _, _ = procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func (u *winUI) saveDialog(title, filter, ext, name string) (string, bool) {
	buf := make([]uint16, 1024)
	copyUTF16(buf, name)
	f, _ := syscall.UTF16FromString(strings.ReplaceAll(filter, "|", "\x01"))
	for i := range f {
		if f[i] == 1 {
			f[i] = 0
		}
	}
	f = append(f, 0)
	ofn := openFileName{hwndOwner: u.hwnd, lpstrFilter: &f[0], nFilterIndex: 1, lpstrFile: &buf[0], nMaxFile: uint32(len(buf)),
		lpstrTitle: wstr(title), lpstrDefExt: wstr(ext), lpstrInitialDir: wstr(dialogStartDir()), Flags: 0x2 | 0x8 | 0x800}
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	return syscall.UTF16ToString(buf), r != 0
}

func (u *winUI) savePDF() {
	path, ok := u.saveDialog("Save outage report", "PDF report (*.pdf)|*.pdf|", "pdf", "Internet outage report.pdf")
	if !ok {
		return
	}
	d := BuildReport(u.store, ReportOptions{Name: u.editText(idEditName), Provider: u.editText(idEditProvider),
		Account: u.editText(idEditAcct), Days: u.repDays, ProviderOnly: !u.repAll}, time.Now())
	if err := os.WriteFile(path, RenderPDF(d), 0o644); err != nil {
		u.showReportMsg("DropTrace couldn't save the report. Choose another folder and try again. "+err.Error(), true)
		return
	}
	u.showReportMsg("Saved "+filepath.Base(path)+" and opened it.", false)
	// Ask before the PDF viewer opens, so the box isn't hidden behind it.
	u.askForReviewOnce()
	shellOpen(path)
}

func (u *winUI) saveCSV() {
	path, ok := u.saveDialog("Save outage history", "CSV file (*.csv)|*.csv|", "csv", "DropTrace outages.csv")
	if !ok {
		return
	}
	var b bytes.Buffer
	err := WriteCSV(&b, u.store, u.repDays, time.Now())
	if err == nil {
		err = os.WriteFile(path, b.Bytes(), 0o644)
	}
	if err != nil {
		u.showReportMsg("DropTrace couldn't save the CSV. Choose another folder and try again. "+err.Error(), true)
		return
	}
	u.showReportMsg("Saved "+filepath.Base(path)+".", false)
}

func (u *winUI) onCommand(id int) {
	if id >= idNavBase && id < idNavBase+4 {
		u.setView(id - idNavBase)
		return
	}
	days := map[int]int{idHist7: 7, idHist30: 30, idHist90: 90}
	if d, ok := days[id]; ok {
		u.histDays = d
		u.selectOne([]int{idHist7, idHist30, idHist90}, id)
		u.refreshHistory()
		u.invalidate(u.rcContent)
		return
	}
	days = map[int]int{idRep7: 7, idRep30: 30, idRep90: 90, idRep365: 365}
	if d, ok := days[id]; ok {
		u.repDays = d
		u.selectOne([]int{idRep7, idRep30, idRep90, idRep365}, id)
		return
	}
	themes := map[int]string{idThemeSystem: ThemeSystem, idThemeLight: ThemeLight, idThemeDark: ThemeDark}
	if choice, ok := themes[id]; ok {
		if err := u.store.SetTheme(choice); err != nil {
			u.showSettingsMsg("DropTrace couldn't save that setting. " + err.Error())
			return
		}
		u.selectOne([]int{idThemeSystem, idThemeLight, idThemeDark}, id)
		u.showSettingsMsg("")
		u.refreshTheme()
		return
	}
	switch id {
	case idRepAll:
		u.repAll = !u.repAll
		u.setCheck(id, u.repAll)
	case idSavePDF:
		u.savePDF()
	case idSaveCSV:
		u.saveCSV()
	case idDonateReport, idDonateSettings:
		shellOpen(DonateURL)
	case idProStore:
		shellOpen(ProStoreURL)
	case idFeedback:
		u.sendFeedback()
	case idRate:
		u.openLink(ReviewURL)
	case idMoreApps:
		shellOpen(MoreAppsURL)
	case idStartupSettings:
		shellOpen("ms-settings:startupapps")
	case idAuto:
		want := !u.controls[idAuto].on
		if err := setAutostart(want); err != nil {
			u.showSettingsMsg("Windows didn't allow the startup change. " + err.Error())
			return
		}
		u.setCheck(idAuto, want)
		u.showSettingsMsg("")
	case idNotify:
		want := !u.controls[idNotify].on
		if err := u.store.SetNotify(want); err != nil {
			u.showSettingsMsg("DropTrace couldn't save that setting. " + err.Error())
			return
		}
		u.setCheck(idNotify, want)
		u.showSettingsMsg("")
	case idDelete:
		c := u.controls[idDelete]
		if !u.armed {
			u.armed = true
			c.text = "Click again to delete all history"
			_, _, _ = procSetWindowTextW.Call(c.hwnd, uintptr(unsafe.Pointer(wstr(c.text))))
			_, _, _ = procInvalidateRect.Call(c.hwnd, 0, 0)
			_, _, _ = procSetTimer.Call(u.hwnd, timerDelete, 5000, 0)
			return
		}
		u.disarmDelete()
		if err := u.store.Clear(); err != nil {
			u.showSettingsMsg("DropTrace couldn't delete the history. " + err.Error())
			return
		}
		u.showSettingsMsg("History deleted.")
	case idExit:
		_, _, _ = procDestroyWindow.Call(u.hwnd)
	}
}

func (u *winUI) disarmDelete() {
	u.armed = false
	_, _, _ = procKillTimer.Call(u.hwnd, timerDelete)
	c := u.controls[idDelete]
	c.text = "Delete history"
	_, _, _ = procSetWindowTextW.Call(c.hwnd, uintptr(unsafe.Pointer(wstr(c.text))))
	_, _, _ = procInvalidateRect.Call(c.hwnd, 0, 0)
}

func (u *winUI) showApp() {
	iconic, _, _ := procIsIconic.Call(u.hwnd)
	if iconic != 0 {
		_, _, _ = procShowWindow.Call(u.hwnd, swRestore)
	} else {
		_, _, _ = procShowWindow.Call(u.hwnd, swShow)
	}
	_, _, _ = procSetForegroundWindow.Call(u.hwnd)
	u.visible.Store(true)
	u.updateTimer()
	if u.view == viewHistory {
		u.refreshHistory()
	}
	// People who never save a report get the one-time question after a week of use,
	// when they open the window and nothing is going wrong.
	if u.status.Outage == nil && u.store.MonitoredDays() >= reviewAfterDays {
		u.askForReviewOnce()
	}
	u.invalidate(winRect{0, 0, u.width, u.height})
}

// ---- Tray ----

func copyUTF16(dst []uint16, s string) {
	v, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	if len(v) > len(dst) {
		v = v[:len(dst)]
		v[len(v)-1] = 0
	}
	copy(dst, v)
}

// makeIcon draws a filled status dot, so no image files are needed.
func makeIcon(r, g, b byte) uintptr {
	const size = 32
	pixels := make([]byte, size*size*4)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := float64(x)-15.5, float64(y)-15.5
			dist2 := dx*dx + dy*dy
			alpha := 0.0
			switch {
			case dist2 <= 13.5*13.5:
				alpha = 1
			case dist2 <= 14.5*14.5:
				alpha = 0.5
			}
			i := (y*size + x) * 4
			// Icon bitmaps are BGRA with straight (not premultiplied) alpha.
			pixels[i], pixels[i+1], pixels[i+2] = b, g, r
			pixels[i+3] = byte(255 * alpha)
		}
	}
	mask := make([]byte, size*size/8)
	color, _, _ := procCreateBitmap.Call(size, size, 1, 32, uintptr(unsafe.Pointer(&pixels[0])))
	maskBmp, _, _ := procCreateBitmap.Call(size, size, 1, 1, uintptr(unsafe.Pointer(&mask[0])))
	info := iconInfo{fIcon: 1, hbmMask: maskBmp, hbmColor: color}
	h, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&info)))
	return h
}

func (u *winUI) iconFor(state string) uintptr {
	if h := u.icons[state]; h != 0 {
		return h
	}
	return u.icons["checking"]
}

func (u *winUI) notifyIcon(op uintptr, flags uint32, fill func(*notifyIconData)) bool {
	nid := notifyIconData{hWnd: u.hwnd, uID: 1, uFlags: flags, uCallbackMessage: wmTray}
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	if fill != nil {
		fill(&nid)
	}
	r, _, _ := procShellNotifyIconW.Call(op, uintptr(unsafe.Pointer(&nid)))
	return r != 0
}

func (u *winUI) addTrayIcon() {
	state, tip := u.trayState, u.trayTip
	ok := u.notifyIcon(nimAdd, nifMessage|nifIcon|nifTip, func(n *notifyIconData) {
		n.hIcon = u.iconFor(state)
		copyUTF16(n.szTip[:], tip)
	})
	if !ok {
		log.Print("tray icon not added; will retry when the taskbar is ready")
	}
}

func (u *winUI) balloon(title, body string) {
	u.notifyIcon(nimModify, nifInfo, func(n *notifyIconData) {
		copyUTF16(n.szInfoTitle[:], title)
		copyUTF16(n.szInfo[:], body)
		n.dwInfoFlags = niifInfo
	})
}

func (u *winUI) showMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(menu)
	_, _, _ = procAppendMenuW.Call(menu, 0, menuOpen, uintptr(unsafe.Pointer(wstr("Open DropTrace"))))
	_, _, _ = procAppendMenuW.Call(menu, 0, menuExit, uintptr(unsafe.Pointer(wstr("Exit"))))
	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// Without this, the menu won't close when someone clicks elsewhere.
	_, _, _ = procSetForegroundWindow.Call(u.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, 0x0100|0x0002, uintptr(pt.x), uintptr(pt.y), 0, u.hwnd, 0)
	_, _, _ = procPostMessageW.Call(u.hwnd, wmNull, 0, 0)
	switch cmd {
	case menuOpen:
		u.showApp()
	case menuExit:
		_, _, _ = procDestroyWindow.Call(u.hwnd)
	}
}

// ---- Messages ----

func windowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	u := theUI
	if u == nil || u.hwnd == 0 {
		switch uint32(msg) {
		case wmGetMinMaxInfo, wmSize, wmPaint:
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return r
	}
	switch uint32(msg) {
	case wmPaint:
		u.paint()
		return 0
	case wmEraseBkgnd:
		return 1
	case wmSize:
		if wParam == sizeMinimized {
			u.visible.Store(false)
		} else if wParam == 0 || wParam == 2 {
			if !u.visible.Load() {
				if v, _, _ := procIsWindowVisible.Call(hwnd); v != 0 {
					u.visible.Store(true)
				}
			}
			u.layout()
			u.invalidate(winRect{0, 0, u.width, u.height})
		}
		u.updateTimer()
		return 0
	case wmGetMinMaxInfo:
		info := (*[10]int32)(ptr(lParam))
		info[6], info[7] = u.S(720), u.S(600)
		return 0
	case wmTimer:
		switch wParam {
		case timerAnim:
			u.onTick()
		case timerDelete:
			u.disarmDelete()
		}
		return 0
	case wmDrawItem:
		u.drawButton((*drawItemStruct)(ptr(lParam)))
		return 1
	case wmNotify:
		from := *(*uintptr)(ptr(lParam))
		code := *(*uint32)(ptr(lParam + 16))
		if from == u.list && u.list != 0 && code == 0xFFFFFFF4 { // NM_CUSTOMDRAW
			return u.listCustomDraw(lParam)
		}
	case wmCommand:
		if (wParam>>16)&0xFFFF == 0 {
			u.onCommand(int(wParam & 0xFFFF))
		}
		return 0
	case wmCtlColorEdit:
		_, _, _ = procSetTextColor.Call(wParam, colorRef(u.theme.ink))
		_, _, _ = procSetBkColor.Call(wParam, colorRef(u.theme.input))
		return u.inputBrush
	case wmMouseMove:
		u.mouse = point{int32(int16(lParam & 0xFFFF)), int32(int16((lParam >> 16) & 0xFFFF))}
		u.mouseIn = true
		if !u.tracking {
			u.tracking = true
			tm := trackMouse{dwFlags: tmeLeave, hwnd: hwnd}
			tm.cbSize = uint32(unsafe.Sizeof(tm))
			_, _, _ = procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tm)))
		}
		if u.view == viewLive {
			u.invalidate(u.rcGraph)
		} else if u.view == viewHistory {
			u.invalidate(u.rcStrips)
		}
		return 0
	case wmMouseLeave:
		u.mouseIn, u.tracking = false, false
		if u.view == viewLive {
			u.invalidate(u.rcGraph)
		} else if u.view == viewHistory {
			u.invalidate(u.rcStrips)
		}
		return 0
	case wmDpiChanged:
		u.dpi = int32(wParam & 0xFFFF)
		r := (*winRect)(ptr(lParam))
		_, _, _ = procSetWindowPos.Call(hwnd, 0, uintptr(r.l), uintptr(r.t), uintptr(r.w()), uintptr(r.h()), 0x4|0x10)
		u.makeFonts()
		u.loadBrandIcon()
		u.layout()
		u.invalidate(winRect{0, 0, u.width, u.height})
		return 0
	case wmSysColorChange:
		u.refreshTheme()
		return 0
	case wmSettingChange:
		if wParam == spiSetHighContrast || systemHighContrast() != u.theme.hc {
			u.refreshTheme()
			return 0
		}
		if lParam != 0 {
			name := syscall.UTF16ToString((*[64]uint16)(ptr(lParam))[:])
			if name == "ImmersiveColorSet" && !systemHighContrast() && u.store.Theme() == ThemeSystem {
				u.refreshTheme()
			}
		}
	case wmCheckDone:
		u.takeUpdate()
		return 0
	case wmAnimFrame:
		u.framePending.Store(false)
		if u.view == viewLive && u.WindowVisible() {
			u.invalidate(u.rcPath)
			u.invalidate(u.rcHeader)
			_, _, _ = procUpdateWindow.Call(hwnd)
			u.countFrame()
		}
		return 0
	case wmShowApp:
		u.showApp()
		return 0
	case wmTray:
		switch uint32(lParam) {
		case wmLButtonUp:
			u.showApp()
		case wmRButtonUp:
			u.showMenu()
		}
		return 0
	case wmClose:
		_, _, _ = procShowWindow.Call(hwnd, swHide)
		u.visible.Store(false)
		u.updateTimer()
		if !u.closeTipShown {
			u.closeTipShown = true
			u.balloon("DropTrace is still logging", "It keeps running in the tray. Right-click the tray icon and choose Exit to stop it.")
		}
		return 0
	case wmEndSession:
		if wParam != 0 && endSessionStore != nil {
			_ = endSessionStore.Save()
		}
		return 0
	case wmDestroy:
		u.notifyIcon(nimDelete, 0, nil)
		if u.brandIcon != 0 {
			_, _, _ = procDestroyIcon.Call(u.brandIcon)
			u.brandIcon = 0
		}
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	if u.taskbarCreated != 0 && uint32(msg) == u.taskbarCreated {
		u.addTrayIcon() // Explorer restarted or the taskbar just became ready
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

var procIsWindowVisible = user32.NewProc("IsWindowVisible")

func (u *winUI) countFrame() {
	u.frameCount++
	if time.Since(u.frameWindow) < 2*time.Second {
		return
	}
	u.fps = u.frameCount * 1000 / max(int(time.Since(u.frameWindow).Milliseconds()), 1)
	u.frameCount, u.frameWindow = 0, time.Now()
}

func historyLine() string {
	if isPackaged() {
		return "" // the note above already says history stays on this PC
	}
	return "History is stored in " + dataDir() + "\n"
}

// openLink opens a link the person picked. If Windows can't, it says where to go instead.
func (u *winUI) openLink(url string) {
	verb, _ := syscall.UTF16PtrFromString("open")
	target, _ := syscall.UTF16PtrFromString(url)
	r, _, _ := procShellExecuteW.Call(u.hwnd, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
	if r > 32 {
		return
	}
	switch {
	case strings.HasPrefix(url, "mailto:"):
		u.showSettingsMsg("Windows couldn't open an email app. You can write to " + SupportEmail + ".")
	case strings.HasPrefix(url, "ms-windows-store:"):
		u.showSettingsMsg("Windows couldn't open the Microsoft Store. You can rate DropTrace on its Store page.")
	default:
		u.showSettingsMsg("Windows couldn't open your browser. The page is " + url)
	}
}

// sendFeedback lets the person pick how to send feedback, without forcing a desktop
// email app on people who use webmail.
func (u *winUI) sendFeedback() {
	switch askFeedback(u.hwnd) {
	case feedbackWeb:
		u.openLink(FeedbackURL)
	case feedbackCopyEmail:
		if copyText(u.hwnd, SupportEmail) {
			u.showSettingsMsg("Copied " + SupportEmail + ". Paste it into your email.")
			u.setInfo = true
		} else {
			u.showSettingsMsg("Couldn't copy " + SupportEmail + ". Another app may be using the clipboard.")
		}
	case feedbackMailApp:
		u.openLink(FeedbackMailto())
	}
}

// askForReviewOnce shows the one-time Rate it / Send feedback / Not now box. It records
// that before opening, so nothing can make it come back, whatever the person picks.
func (u *winUI) askForReviewOnce() {
	dir := dataDir()
	if !ReviewPromptDue(dir) || !MarkReviewPromptShown(dir) {
		return
	}
	switch askReview(u.hwnd) {
	case reviewRate:
		u.openLink(ReviewURL)
	case reviewFeedback:
		u.sendFeedback()
	}
}
