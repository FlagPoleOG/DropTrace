//go:build windows

package main

import (
	"bytes"
	"fmt"
	"log"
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
	viewCount
)

const appName = "DropTrace"

const (
	kindNav = iota
	kindSeg
	kindPrimary
	kindSecondary
	kindDanger
	kindCheck
	kindQuiet // outlined, for things that are there if you want them
	kindTheme // a small picture of a theme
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
	idThemeDim                               = 505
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

func sysColor(index int32) uint32 {
	r, _, _ := procGetSysColor.Call(uintptr(index))
	c := uint32(r)
	return (c&0xFF)<<16 | c&0xFF00 | (c>>16)&0xFF
}

func systemHighContrast() bool {
	hc := highContrast{cbSize: uint32(unsafe.Sizeof(highContrast{}))}
	r, _, _ := procSystemParametersInfoW.Call(spiGetHighContrast, uintptr(hc.cbSize), uintptr(unsafe.Pointer(&hc)), 0)
	return r != 0 && hc.dwFlags&hcfHighContrastOn != 0
}

func highContrastPalette() palette {
	return hcPalette(sysColor(colorWindow), sysColor(colorWindowText), sysColor(colorHighlight), sysColor(colorHighlightText))
}

func colorRef(c uint32) uintptr {
	return uintptr((c>>16)&0xFF | c&0xFF00 | (c&0xFF)<<16)
}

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
	hwnd    uintptr
	id      int
	kind    int
	text    string
	view    int // -1 means every view
	on      bool
	hover   bool
	onField bool // drawn on the color field, not in the working area
	orig    uintptr
	at      winRect
}

type winUI struct {
	store *Store
	mon   *Monitor

	startVisible bool
	visible      atomic.Bool
	hwnd         uintptr
	instance     uintptr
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
	fieldDC, fieldBmp     uintptr // a kept picture of the color field
	fieldOld              uintptr
	fieldBmpW, fieldBmpH  int32
	fieldStale            bool
	dryPlace              bool // work out places without moving anything
	c                     canvas
	animUntil             atomic.Int64
	animRunning           atomic.Bool
	framePending          atomic.Bool
	frameCount            int
	frameWindow           time.Time
	fps                   int
	inputBrush            uintptr
	fBody                 uintptr // for the edit boxes and what screen readers see

	controls map[int]*control
	byHwnd   map[uintptr]*control
	labels   []label
	list     uintptr
	listImg  uintptr     // blank image list that sets the list's row height
	rows     [][3]string // list text, drawn by our own custom draw
	colX     [3]float64  // where each column's text starts
	edits    map[int]uintptr

	// Places, in 100% pixels.
	w, h, fieldH, segX, settingsMid float64
	inputs                          map[int]layoutBox
	previewBox                      layoutBox
	preview                         ReportData
	previewBars                     []float64
	previewWhen                     string
	heroHead                        string // what the live layout was made for
	heroLines                       int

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
	marks    []markBox
	todayOut []Outage
	todayAt  time.Time // when todayOut was read
	longest  time.Duration
	repDays  int
	repAll   bool
	repMsg   string
	repErr   bool
	setMsg   string
	setInfo  bool // setMsg is a confirmation, not a problem
	armed    bool
	mouse    pt
	mouseIn  bool
	tracking bool
}

var theUI *winUI

func newPlatformUI(store *Store, mon *Monitor, startVisible bool) PlatformUI {
	u := &winUI{store: store, mon: mon, startVisible: startVisible, icons: map[string]uintptr{}, ready: make(chan struct{}),
		controls: map[int]*control{}, byHwnd: map[uintptr]*control{}, edits: map[int]uintptr{}, inputs: map[int]layoutBox{},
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

	startGDIPlus()
	loadFonts()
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
	u.applyTitleBar()
	u.createControls()
	u.makeFonts()
	u.applyListTheme()
	u.icons["online"] = makeIcon(0x24, 0x9A, 0x5E)
	u.icons["checking"] = makeIcon(0xE0, 0x9A, 0x12)
	u.icons["starting"] = u.icons["checking"]
	u.icons["outage"] = makeIcon(0xD6, 0x3A, 0x30)
	u.trayState, u.trayTip = "starting", "DropTrace: Running the first check."
	u.addTrayIcon()
	u.syncSettings()
	u.setView(viewLive)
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
	u.theme = choosePalette(choice, u.status.State, systemUsesDark(), hc, hcPal)
	u.c.dropBrushes()
	if u.inputBrush != 0 {
		_, _, _ = procDeleteObject.Call(u.inputBrush)
	}
	u.inputBrush, _, _ = procCreateSolidBrush.Call(colorRef(u.theme.surface))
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
	u.layout() // the words on it carry their colors
	for _, c := range u.controls {
		_, _, _ = procInvalidateRect.Call(c.hwnd, 0, 0)
	}
	for _, e := range u.edits {
		_, _, _ = procInvalidateRect.Call(e, 0, 1)
	}
	if u.list != 0 {
		_, _, _ = procInvalidateRect.Call(u.list, 0, 1)
	}
	u.invalidateAll()
}

// applyTitleBar colors the title bar to match the field. Windows 11 takes any color.
// Windows 10 refuses, and gets its plain dark or light bar.
func (u *winUI) applyTitleBar() {
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	set := func(attr uintptr, v uint32) bool {
		r, _, _ := procDwmSetWindowAttribute.Call(u.hwnd, attr, uintptr(unsafe.Pointer(&v)), 4)
		return int32(r) >= 0
	}
	t := u.theme
	const windowsOwn = 0xFFFFFFFF
	caption, text := uint32(colorRef(t.field)), uint32(colorRef(t.fieldInk))
	if t.hc {
		caption, text = windowsOwn, windowsOwn
	}
	dark := t.dark
	if set(35, caption) && !t.hc {
		dark = t.fieldDark() // picks light or dark window buttons
	}
	set(36, text)
	var d uint32
	if dark {
		d = 1
	}
	set(20, d)
	set(33, 2) // DWMWCP_ROUND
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
	send(u.list, lvmSetBkColor, 0, colorRef(t.bg))
	send(u.list, lvmSetTextBkColor, 0, colorRef(t.bg))
	send(u.list, lvmSetTextColor, 0, colorRef(t.ink))
}

//go:uintptrescapes
func send(h uintptr, msg uint32, w, l uintptr) uintptr {
	r, _, _ := procSendMessageW.Call(h, uintptr(msg), w, l)
	return r
}

func (u *winUI) makeFonts() {
	if u.fBody != 0 {
		_, _, _ = procDeleteObject.Call(u.fBody)
	}
	u.fBody, _, _ = procCreateFontW.Call(uintptr(int64(-int64(u.S(15)))), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(wstr(body))))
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
	img, _, _ := procImageListCreate.Call(1, uintptr(u.S(rowH)), 0x20, 1, 0) // ILC_COLOR32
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
		u.addButton(idNavBase+i, kindNav, -1, name).onField = true
	}
	u.addButton(idHist7, kindSeg, viewHistory, "7 days").onField = true
	h30 := u.addButton(idHist30, kindSeg, viewHistory, "30 days")
	h30.on, h30.onField = true, true
	u.addButton(idHist90, kindSeg, viewHistory, "90 days").onField = true
	u.addButton(idRep7, kindSeg, viewReport, "7 days")
	u.addButton(idRep30, kindSeg, viewReport, "30 days").on = true
	u.addButton(idRep90, kindSeg, viewReport, "90 days")
	u.addButton(idRep365, kindSeg, viewReport, "1 year")
	u.addButton(idRepAll, kindCheck, viewReport, "Include all outages, not only provider-side ones")
	u.addButton(idSavePDF, kindPrimary, viewReport, "Save PDF report")
	u.addButton(idSaveCSV, kindQuiet, viewReport, "Save CSV")
	if isPackaged() {
		u.addButton(idStartupSettings, kindQuiet, viewSettings, "Manage startup in Windows Settings")
	} else {
		u.addButton(idAuto, kindCheck, viewSettings, "Start DropTrace with Windows")
	}
	u.addButton(idNotify, kindCheck, viewSettings, "Notify me when an outage ends")
	u.addButton(idThemeSystem, kindTheme, viewSettings, "Match Windows")
	u.addButton(idThemeLight, kindTheme, viewSettings, "Light")
	u.addButton(idThemeDark, kindTheme, viewSettings, "Dark")
	u.addButton(idThemeDim, kindTheme, viewSettings, "Dim")
	u.addButton(idDelete, kindDanger, viewSettings, "Delete history")
	u.addButton(idExit, kindQuiet, viewSettings, "Exit DropTrace")
	u.addButton(idProStore, kindSecondary, viewSettings, "See DropTrace Pro")
	u.addButton(idRate, kindQuiet, viewSettings, "Rate && review")
	u.addButton(idFeedback, kindQuiet, viewSettings, "Send feedback")
	u.addButton(idMoreApps, kindQuiet, viewSettings, "More from Second Shift")
	if strings.HasPrefix(DonateURL, "https://") {
		u.addButton(idDonateReport, kindQuiet, viewReport, "Support on Ko-fi")
		u.addButton(idDonateSettings, kindQuiet, viewSettings, "Support on Ko-fi")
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
	case ThemeDim:
		return idThemeDim
	default:
		return idThemeSystem
	}
}

func (u *winUI) syncSettings() {
	if c := u.controls[idAuto]; c != nil {
		c.on = autostartEnabled()
	}
	u.controls[idNotify].on = u.store.NotifyEnabled()
	u.selectOne([]int{idThemeSystem, idThemeLight, idThemeDark, idThemeDim}, themeControlID(u.store.Theme()))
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
	if v == viewLive {
		u.refreshToday()
	}
	u.layout()
	if v == viewReport {
		u.refreshPreview()
	}
	u.updateTimer()
	u.invalidateAll()
}

// move puts a control in its place. Windows would otherwise slide the old picture along
// and leave pieces of it behind.
func (u *winUI) move(id int, r winRect) {
	c := u.controls[id]
	if c == nil || c.at == r {
		return
	}
	c.at = r
	_, _, _ = procSetWindowPos.Call(c.hwnd, 0, uintptr(r.l), uintptr(r.t), uintptr(r.w()), uintptr(r.h()), 0x4|0x10|0x100) // no z-order, activation or copied bits
	_, _, _ = procInvalidateRect.Call(c.hwnd, 0, 0)
}

// ---- Data ----

// refreshToday reads the outages for the strip on the live screen.
func (u *winUI) refreshToday() {
	now := time.Now()
	u.todayOut, u.todayAt = u.store.Outages(midnight(now, 0)), now
}

func (u *winUI) refreshHistory() {
	now := time.Now()
	u.stats = u.store.StatsFor(u.histDays, now)
	u.outages = u.store.Outages(now.Add(-time.Duration(u.histDays) * 24 * time.Hour))
	u.weekOut = u.store.Outages(now.AddDate(0, 0, -7))
	u.coverage = u.store.DayCoverage(now.AddDate(0, 0, -7))
	send(u.list, lvmDeleteAllItems, 0, 0)
	u.rows, u.longest = u.rows[:0], 0
	for i, o := range u.outages {
		length := "Still down"
		u.longest = max(u.longest, o.Duration(now))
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
	u.fieldStale = true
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
	lines := u.measuring().hopLines(u.status.Hops, u.w)
	if u.status.Headline != u.heroHead || lines != u.heroLines {
		u.heroHead, u.heroLines = u.status.Headline, lines
		if u.view == viewLive {
			u.layout()
		}
	}
	state := u.status.State
	tip := "DropTrace: " + u.status.Headline
	if len(tip) > 120 {
		tip = tip[:120]
	}
	if state != u.trayState {
		u.refreshTheme() // the field, the title bar and the buttons on it change color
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
		u.refreshToday()
		if u.view == viewHistory {
			u.refreshHistory()
			u.invalidateAll()
		}
	}
	if u.WindowVisible() {
		if u.view == viewLive {
			if now := time.Now(); now.YearDay() != u.todayAt.YearDay() {
				u.refreshToday()
			}
			u.invalidateAll()
			if u.motion {
				u.animUntil.Store(time.Now().Add(time.Duration(animSeconds * float64(time.Second))).UnixNano())
				u.runAnimation()
			}
		}
		u.fieldStale = u.fieldStale || u.lastCheck.IsZero()
		u.invalidateBox(u.pulseBox())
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
	u.invalidateBox(u.graphBox()) // the graph scrolls about 10 times a second
	if u.tick%10 == 0 && u.status.Outage != nil {
		u.invalidateField()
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
	u.invalidateAll()
}

// showSettingsInfo says that something worked.
func (u *winUI) showSettingsInfo(s string) {
	u.setMsg, u.setInfo = s, true
	u.layout()
	u.invalidateAll()
}

func (u *winUI) showReportMsg(s string, isErr bool) {
	u.repMsg, u.repErr = s, isErr
	u.layout()
	u.invalidateAll()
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
		u.invalidateAll()
		return
	}
	days = map[int]int{idRep7: 7, idRep30: 30, idRep90: 90, idRep365: 365}
	if d, ok := days[id]; ok {
		u.repDays = d
		u.selectOne([]int{idRep7, idRep30, idRep90, idRep365}, id)
		u.refreshPreview()
		return
	}
	themes := map[int]string{idThemeSystem: ThemeSystem, idThemeLight: ThemeLight, idThemeDark: ThemeDark, idThemeDim: ThemeDim}
	if choice, ok := themes[id]; ok {
		if err := u.store.SetTheme(choice); err != nil {
			u.showSettingsMsg("DropTrace couldn't save that setting. " + err.Error())
			return
		}
		u.selectOne([]int{idThemeSystem, idThemeLight, idThemeDark, idThemeDim}, id)
		u.showSettingsMsg("")
		u.refreshTheme()
		return
	}
	switch id {
	case idRepAll:
		u.repAll = !u.repAll
		u.setCheck(id, u.repAll)
		u.refreshPreview()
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
			u.layout() // the longer words need a wider button
			_, _, _ = procInvalidateRect.Call(c.hwnd, 0, 0)
			_, _, _ = procSetTimer.Call(u.hwnd, timerDelete, 5000, 0)
			return
		}
		u.disarmDelete()
		if err := u.store.Clear(); err != nil {
			u.showSettingsMsg("DropTrace couldn't delete the history. " + err.Error())
			return
		}
		u.showSettingsInfo("History deleted.")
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
	u.layout()
	u.invalidateAll()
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
	u.invalidateAll()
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
			u.invalidateAll()
		}
		u.updateTimer()
		return 0
	case wmGetMinMaxInfo:
		info := (*[10]int32)(ptr(lParam))
		info[6], info[7] = u.S(720), u.S(640)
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
		id := int(wParam & 0xFFFF)
		switch (wParam >> 16) & 0xFFFF {
		case 0:
			u.onCommand(id)
		case 0x0300: // EN_CHANGE
			if u.edits[id] != 0 && u.view == viewReport {
				u.refreshPreview()
			}
		case 0x0100, 0x0200: // the outline shows which box you're typing in
			if b, ok := u.inputs[id]; ok {
				u.invalidateBox(b)
			}
		}
		return 0
	case wmCtlColorEdit:
		_, _, _ = procSetTextColor.Call(wParam, colorRef(u.theme.ink))
		_, _, _ = procSetBkColor.Call(wParam, colorRef(u.theme.surface))
		return u.inputBrush
	case wmMouseMove:
		u.mouse = pt{float64(int16(lParam)) / u.scale(), float64(int16(lParam>>16)) / u.scale()}
		u.mouseIn = true
		if !u.tracking {
			u.tracking = true
			tm := trackMouse{dwFlags: tmeLeave, hwnd: hwnd}
			tm.cbSize = uint32(unsafe.Sizeof(tm))
			_, _, _ = procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tm)))
		}
		if u.view == viewLive {
			u.invalidateBox(u.graphBox())
		} else if u.view == viewHistory {
			u.invalidateBox(layoutBox{0, 110, u.w, u.fieldH - 110})
		}
		return 0
	case wmMouseLeave:
		u.mouseIn, u.tracking = false, false
		if u.view == viewLive {
			u.invalidateBox(u.graphBox())
		} else if u.view == viewHistory {
			u.invalidateBox(layoutBox{0, 110, u.w, u.fieldH - 110})
		}
		return 0
	case wmDpiChanged:
		u.dpi = int32(wParam & 0xFFFF)
		r := (*winRect)(ptr(lParam))
		_, _, _ = procSetWindowPos.Call(hwnd, 0, uintptr(r.l), uintptr(r.t), uintptr(r.w()), uintptr(r.h()), 0x4|0x10)
		u.makeFonts()
		u.layout()
		u.invalidateAll()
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
			u.invalidateBox(u.beadBox())
			u.invalidateBox(u.pulseBox())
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
			u.showSettingsInfo("Copied " + SupportEmail + ". Paste it into your email.")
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
