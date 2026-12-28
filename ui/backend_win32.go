//go:build windows

package ui

// The native Win32 driver: a window, input and clipboard through user32, with
// frames drawn by the software painter and shown with StretchDIBits. It needs
// no DLL beyond the system's.
//
// Coordinates: the window is per-monitor DPI aware (v2), so window units are
// device pixels: size reports the client
// size, and the DPI over 96 as the scale.

import (
	"errors"
	"image"
	"image/draw"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")

	pRegisterClassEx          = user32.NewProc("RegisterClassExW")
	pCreateWindowEx           = user32.NewProc("CreateWindowExW")
	pDestroyWindow            = user32.NewProc("DestroyWindow")
	pShowWindow               = user32.NewProc("ShowWindow")
	pDefWindowProc            = user32.NewProc("DefWindowProcW")
	pPeekMessage              = user32.NewProc("PeekMessageW")
	pTranslateMessage         = user32.NewProc("TranslateMessage")
	pDispatchMessage          = user32.NewProc("DispatchMessageW")
	pPostMessage              = user32.NewProc("PostMessageW")
	pSendMessage              = user32.NewProc("SendMessageW")
	pMsgWait                  = user32.NewProc("MsgWaitForMultipleObjects")
	pSetDpiAwareness          = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForWindow          = user32.NewProc("GetDpiForWindow")
	pGetDpiForSystem          = user32.NewProc("GetDpiForSystem")
	pAdjustRectForDpi         = user32.NewProc("AdjustWindowRectExForDpi")
	pGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	pGetSystemMetricsDpi      = user32.NewProc("GetSystemMetricsForDpi")
	pEnumDisplayMonitors      = user32.NewProc("EnumDisplayMonitors")
	pGetClientRect            = user32.NewProc("GetClientRect")
	pGetClipCursor            = user32.NewProc("GetClipCursor")
	pSetTimer                 = user32.NewProc("SetTimer")
	pKillTimer                = user32.NewProc("KillTimer")
	pSetWindowPos             = user32.NewProc("SetWindowPos")
	pGetWindowLongPtr         = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtr         = user32.NewProc("SetWindowLongPtrW")
	pMonitorFromWindow        = user32.NewProc("MonitorFromWindow")
	pSetCursorPos             = user32.NewProc("SetCursorPos")
	pClipCursor               = user32.NewProc("ClipCursor")
	pShowCursor               = user32.NewProc("ShowCursor")
	pGetMonitorInfo           = user32.NewProc("GetMonitorInfoW")
	pSetWindowText            = user32.NewProc("SetWindowTextW")
	pIsZoomed                 = user32.NewProc("IsZoomed")
	pIsIconic                 = user32.NewProc("IsIconic")
	pGetWindowRect            = user32.NewProc("GetWindowRect")
	pIsWindowVisible          = user32.NewProc("IsWindowVisible")
	pBringWindowToTop         = user32.NewProc("BringWindowToTop")
	pSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	pGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	pGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	pAttachThreadInput        = user32.NewProc("AttachThreadInput")
	pGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")
	pSetCapture               = user32.NewProc("SetCapture")
	pReleaseCapture           = user32.NewProc("ReleaseCapture")
	pScreenToClient           = user32.NewProc("ScreenToClient")
	pGetKeyState              = user32.NewProc("GetKeyState")
	pLoadCursor               = user32.NewProc("LoadCursorW")
	pSetCursor                = user32.NewProc("SetCursor")
	pGetDC                    = user32.NewProc("GetDC")
	pReleaseDC                = user32.NewProc("ReleaseDC")
	pBeginPaint               = user32.NewProc("BeginPaint")
	pEndPaint                 = user32.NewProc("EndPaint")
	pOpenClipboard            = user32.NewProc("OpenClipboard")
	pCloseClipboard           = user32.NewProc("CloseClipboard")
	pEmptyClipboard           = user32.NewProc("EmptyClipboard")
	pGetClipboardData         = user32.NewProc("GetClipboardData")
	pSetClipboardData         = user32.NewProc("SetClipboardData")
	pCreateIconIndirect       = user32.NewProc("CreateIconIndirect")
	pDestroyIcon              = user32.NewProc("DestroyIcon")
	pGetDoubleClickTime       = user32.NewProc("GetDoubleClickTime")

	pStretchDIBits   = gdi32.NewProc("StretchDIBits")
	pCreateDIBSect   = gdi32.NewProc("CreateDIBSection")
	pCreateBitmap    = gdi32.NewProc("CreateBitmap")
	pDeleteObject    = gdi32.NewProc("DeleteObject")
	pGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc     = kernel32.NewProc("GlobalAlloc")
	pGlobalLock      = kernel32.NewProc("GlobalLock")
	pGlobalUnlock    = kernel32.NewProc("GlobalUnlock")
	pGlobalFree      = kernel32.NewProc("GlobalFree")
	pDragQueryFile   = shell32.NewProc("DragQueryFileW")
	pDragFinish      = shell32.NewProc("DragFinish")
	pDragQueryPoint  = shell32.NewProc("DragQueryPoint")
	pDwmSetWinAttr   = dwmapi.NewProc("DwmSetWindowAttribute")
	pDwmExtendFrame  = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
)

// Window messages.
const (
	wmSize          = 0x0005
	wmClose         = 0x0010
	wmQuit          = 0x0012
	wmPaint         = 0x000F
	wmEraseBkgnd    = 0x0014
	wmGetMinMaxInfo = 0x0024
	wmSetIcon       = 0x0080
	wmEnterSizeMove = 0x0231
	wmExitSizeMove  = 0x0232
	wmNCCalcSize    = 0x0083
	wmNCHitTest     = 0x0084
	wmSetCursor     = 0x0020
	wmNCActivate    = 0x0086
	wmKillFocus     = 0x0008
	wmSetFocus      = 0x0007
	wmTimer         = 0x0113
	wmMove          = 0x0003
	wmKeyDown       = 0x0100
	wmKeyUp         = 0x0101
	wmChar          = 0x0102
	wmSysKeyDown    = 0x0104
	wmSysKeyUp      = 0x0105
	wmSysChar       = 0x0106
	wmSettingChange = 0x001A
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmRButtonDown   = 0x0204
	wmRButtonUp     = 0x0205
	wmMButtonDown   = 0x0207
	wmMButtonUp     = 0x0208
	wmMouseWheel    = 0x020A
	wmMouseHWheel   = 0x020E
	wmXButtonDown   = 0x020B
	wmXButtonUp     = 0x020C
	wmCaptureChange = 0x0215
	wmDropFiles     = 0x0233
	wmDpiChanged    = 0x02E0
	wmWake          = 0x8000 + 1 // WM_APP + 1: posted by wake
	wmTray          = 0x8000 + 2 // WM_APP + 2: the tray icon's callback
)

// Styles and other constants.
const (
	wsPopup       = 0x80000000
	wsOverlapped  = 0x00CF0000 // WS_OVERLAPPEDWINDOW
	wsThickFrame  = 0x00040000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	wsMaximizeBox = 0x00010000
	wsExAcceptFl  = 0x00000010 // WS_EX_ACCEPTFILES

	swShowMaximized = 3
	swShow          = 5
	swMinimize      = 6
	swRestore       = 9
	swMaximize      = 3

	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	pmRemove    = 1
	qsAllInput  = 0x04FF
	waitTimeout = 0x102
	cfUnicode   = 13
	gmemMove    = 0x0002

	smXVirtualScreen, smYVirtualScreen, smCxVirtualScreen, smCyVirtualScreen = 76, 77, 78, 79
	smCxScreen                                                               = 0
	smCyScreen                                                               = 1
	smCxFrame                                                                = 32
	smCyFrame                                                                = 33
	smCxDblClk                                                               = 36
	smCyDblClk                                                               = 37
	smPadBorder                                                              = 92
	sizeMinimize                                                             = 1

	vkPause   = 0x13
	vkShift   = 0x10
	vkControl = 0x11
	vkMenu    = 0x12
	vkCapital = 0x14
	vkNumlock = 0x90
	vkScroll  = 0x91
	vkSpace   = 0x20
	vkF4      = 0x73
	idcArrow  = 32512
	idcSizeWE = 32644
	idcSizeNS = 32645
	idcHand   = 32649

	htClient  = 1
	htCaption = 2
)

// hit-test results for the ui Hit* values, in order.
var hitCodes = [...]uintptr{
	HitNormal: htClient, HitDrag: htCaption,
	HitResizeTopLeft: 13, HitResizeTop: 12, HitResizeTopRight: 14, HitResizeRight: 11,
	HitResizeBottomRight: 17, HitResizeBottom: 15, HitResizeBottomLeft: 16, HitResizeLeft: 10,
}

type point struct{ x, y int32 }

type minMaxInfo struct{ reserved, maxSize, maxPos, minTrack, maxTrack point }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type bitmapInfoHeader struct {
	size          uint32
	width, height int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPels, yPels  int32
	clrUsed       uint32
	clrImportant  uint32
}

type paintStruct struct {
	hdc       uintptr
	erase     int32
	paint     [4]int32
	restore   int32
	incUpdate int32
	reserved  [32]byte
}

type iconInfo struct {
	icon  int32
	xHot  uint32
	yHot  uint32
	mask  uintptr
	color uintptr
}

func call(p *windows.LazyProc, a ...uintptr) uintptr {
	r, _, _ := p.Call(a...)
	return r
}

// ptr makes a pointer of an address the OS gave us.
func ptr(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

func utf16p(s string) uintptr {
	p, _ := windows.UTF16PtrFromString(s)
	return uintptr(unsafe.Pointer(p))
}

// The window class and the windows by handle. A window's messages begin
// before CreateWindowEx returns, so the one being created answers for them.
var (
	classOnce sync.Once
	classErr  error
	className = "DemiGlassWindow"
	createMu  sync.Mutex
	winMu     sync.Mutex // guards winReg and creating
	winReg    = map[uintptr]*win32Backend{}
	creating  *win32Backend
)

// win32Backend is one top-level window. The scratch fields are the structs
// passed to the OS: they live here, on the heap, so their addresses hold.
type win32Backend struct {
	dropEff    atomic.Uint32  // the DropEffect an external drag would get
	hwnd       atomic.Uintptr // 0 before open and after close; wake reads it from any goroutine
	opts       windowOpts
	wr         [4]int32 // scratch for GetWindowRect
	cw, ch     int32    // client size, kept through minimize
	startMax   bool     // maximize at the first show
	fs         bool     // fullscreen; fsStyle, fsRect and fsMax are what to go back to
	fsStyle    uintptr
	fsRect     [4]int32
	fsMax      bool
	hicon      uintptr
	drop       *dropObj        // the OLE drop target; nil if OLE did not start
	tray       *Tray           // the notification-area icon, or nil
	nidKeep    *notifyIconData // the shell reads it through a bare pointer: keeping it here puts it on the heap, where the stack cannot move it
	trayIcon   uintptr
	trayPost   func(func())
	toastTmp   bool // a temporary icon carries the toast (no tray icon)
	toastGen   int
	toastClick func()  // the click handler of the notification last shown
	cursor     uintptr // pointer handle over the client area; 0 is the class default
	events     []Event
	sizing     bool // inside the OS's move/size loop, where our own loop does not run
	inFrame    bool // a frame is being drawn from the window procedure

	pending   uint16 // a high surrogate waiting for its low one
	imeOn     bool   // the window has its input method context
	wheelAcc  int32
	hwheelAcc int32
	down      uint32 // mouse buttons held, one bit each (the capture)
	lastBtn   uint8
	lastAt    time.Time
	lastPt    point
	nClicks   uint8

	uia    *uiaProvider // nil without an App
	bgra   []byte       // the last frame in BGRA, for WM_PAINT
	fw, fh int

	m        msg
	rc       [4]int32
	pt       point
	hideCur  bool     // SetCursorVisible(false)
	capt     bool     // the mouse is captured: hidden, confined, reported as movement
	captRect [4]int32 // the clip captApply set, to notice another program changing it
	captOn   bool     // the clip and the hidden pointer are in force (off while the window lacks focus)
	ps       paintStruct
	bih      bitmapInfoHeader
}

// osBackend is the Win32 backend.
func osBackend() backend { return newSoftBackend(&win32Backend{}) }

var wndProcPtr = syscall.NewCallback(wndProc)

// monitorRects collects what EnumDisplayMonitors reports; it runs on the one
// thread that creates windows, so a plain variable is enough.
var monitorRects []Rect

var monitorEnumPtr = syscall.NewCallback(func(mon, dc, rc, lp uintptr) uintptr {
	r := (*[4]int32)(ptr(rc))
	monitorRects = append(monitorRects, Rect{r[0], r[1], r[2] - r[0], r[3] - r[1]})
	return 1
})

// screenRects is the rectangle of each monitor, in virtual-screen pixels. The
// virtual screen's bounding box would count the empty corners of an L-shaped
// layout as screen; if no monitor is reported it stands in.
func screenRects() []Rect {
	monitorRects = monitorRects[:0]
	call(pEnumDisplayMonitors, 0, 0, monitorEnumPtr, 0)
	if len(monitorRects) > 0 {
		return append([]Rect(nil), monitorRects...)
	}
	return []Rect{{
		int32(call(pGetSystemMetrics, smXVirtualScreen)), int32(call(pGetSystemMetrics, smYVirtualScreen)),
		int32(call(pGetSystemMetrics, smCxVirtualScreen)), int32(call(pGetSystemMetrics, smCyVirtualScreen))}}
}

func registerClass() error {
	classOnce.Do(func() {
		wc := &wndClassEx{
			wndProc:   wndProcPtr,
			className: windows.StringToUTF16Ptr(className),
		}
		wc.size = uint32(unsafe.Sizeof(*wc))
		wc.instance = call(pGetModuleHandle, 0)
		wc.cursor = call(pLoadCursor, 0, idcArrow)
		if call(pRegisterClassEx, uintptr(unsafe.Pointer(wc))) == 0 {
			classErr = errors.New("ui: RegisterClassExW failed")
		}
	})
	return classErr
}

func (b *win32Backend) open(o windowOpts) (err error) {
	defer func() {
		if err != nil {
			b.close()
		}
	}()
	b.opts = o
	b.startMax = o.maximized
	// Per-monitor v2 is -4. It fails if the process already has an awareness
	// (a manifest, or an earlier window), which is fine.
	call(pSetDpiAwareness, ^uintptr(3))
	if err := registerClass(); err != nil {
		return err
	}
	dpi := call(pGetDpiForSystem)
	if dpi == 0 {
		dpi = 96
	}
	scale := float64(dpi) / 96
	cw, ch := int32(float64(o.size.W)*scale), int32(float64(o.size.H)*scale)
	style, ex := uintptr(wsOverlapped), uintptr(wsExAcceptFl)
	if o.borderless {
		// WS_CAPTION, though WM_NCCALCSIZE hides it, gives the OS's caption
		// behaviour: double-click restore, snap, and the minimize animation.
		style = wsPopup | wsCaption | wsThickFrame | wsSysMenu | wsMinimizeBox | wsMaximizeBox
	}
	ww, wh := cw, ch
	if !o.borderless { // a borderless window's client area is all of it
		b.rc = [4]int32{0, 0, cw, ch}
		call(pAdjustRectForDpi, uintptr(unsafe.Pointer(&b.rc)), style, 0, ex, dpi)
		ww, wh = b.rc[2]-b.rc[0], b.rc[3]-b.rc[1]
	}
	x := max((int32(call(pGetSystemMetrics, smCxScreen))-ww)/2, 0)
	y := max((int32(call(pGetSystemMetrics, smCyScreen))-wh)/2, 0)
	if o.pos != nil && reachable(*o.pos, ww, screenRects()) {
		x, y = o.pos.X, o.pos.Y
	}

	createMu.Lock() // one window at a time is "creating"
	winMu.Lock()
	creating = b
	winMu.Unlock()
	h := call(pCreateWindowEx, ex, utf16p(className), utf16p(o.title), style,
		uintptr(x), uintptr(y), uintptr(ww), uintptr(wh), 0, 0, call(pGetModuleHandle, 0), 0)
	winMu.Lock()
	creating = nil
	if h != 0 {
		winReg[h] = b
	}
	winMu.Unlock()
	createMu.Unlock()
	if h == 0 {
		return errors.New("ui: CreateWindowExW failed")
	}
	b.hwnd.Store(h)
	b.registerDrop(h)
	if o.a11y != nil {
		b.uia = newUIA(b.hwnd.Load, o.title, o.a11y)
	}
	if o.dark { // the title bar follows the theme; older Windows ignores it
		dark := uint32(1)
		call(pDwmSetWinAttr, h, 20, uintptr(unsafe.Pointer(&dark)), 4) // DWMWA_USE_IMMERSIVE_DARK_MODE
	}
	if o.borderless {
		// A 1-pixel glass margin, painted over, gets the DWM shadow; Windows 11
		// rounds the corners. Older Windows ignores what it lacks.
		margins := [4]int32{1, 1, 1, 1}
		call(pDwmExtendFrame, h, uintptr(unsafe.Pointer(&margins)))
		round := uint32(2)                                              // DWMWCP_ROUND
		call(pDwmSetWinAttr, h, 33, uintptr(unsafe.Pointer(&round)), 4) // DWMWA_WINDOW_CORNER_PREFERENCE
	}
	call(pGetClientRect, h, uintptr(unsafe.Pointer(&b.rc)))
	b.cw, b.ch = b.rc[2], b.rc[3]
	if o.icon != nil {
		b.setIcon(o.icon)
	}
	return nil
}

// makeIcon makes an icon of src: a 32-bit colour DIB with alpha and an
// all-zero mask. The caller destroys it; 0 means it could not.
func (b *win32Backend) makeIcon(src image.Image) uintptr {
	r := src.Bounds()
	w, h := r.Dx(), r.Dy()
	if w <= 0 || h <= 0 {
		return 0
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), src, r.Min, draw.Src)
	b.bih = bitmapInfoHeader{size: 40, width: int32(w), height: -int32(h), planes: 1, bitCount: 32}
	var bits uintptr
	color := call(pCreateDIBSect, 0, uintptr(unsafe.Pointer(&b.bih)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if color == 0 || bits == 0 {
		return 0
	}
	dst := unsafe.Slice((*byte)(ptr(bits)), w*h*4)
	for i := 0; i < len(dst); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = img.Pix[i+2], img.Pix[i+1], img.Pix[i], img.Pix[i+3]
	}
	mask := call(pCreateBitmap, uintptr(w), uintptr(h), 1, 1, 0)
	ii := &iconInfo{icon: 1, mask: mask, color: color}
	ic := call(pCreateIconIndirect, uintptr(unsafe.Pointer(ii)))
	call(pDeleteObject, color)
	call(pDeleteObject, mask)
	return ic
}

// setIcon makes the window's icon of img.
func (b *win32Backend) setIcon(src image.Image) {
	if b.hicon = b.makeIcon(src); b.hicon != 0 {
		hw := b.hwnd.Load()
		call(pSendMessage, hw, wmSetIcon, 1, b.hicon) // ICON_BIG
		call(pSendMessage, hw, wmSetIcon, 0, b.hicon) // ICON_SMALL
	}
}

func (b *win32Backend) close() {
	if b.capt {
		b.captRelease()
		b.capt = false
	}
	if h := b.hwnd.Swap(0); h != 0 {
		b.revokeDrop(h)
		call(pDestroyWindow, h)
		winMu.Lock()
		delete(winReg, h)
		winMu.Unlock()
	}
	b.setTray(nil, nil)
	b.dropToastIcon(0)
	if b.hicon != 0 {
		call(pDestroyIcon, b.hicon)
		b.hicon = 0
	}
	b.bgra = nil
}

func (b *win32Backend) dpi() float64 {
	if d := call(pGetDpiForWindow, b.hwnd.Load()); d != 0 {
		return float64(d) / 96
	}
	return 1
}

func (b *win32Backend) size() (winW, winH, pixW, pixH int32, dpi float64) {
	return b.cw, b.ch, b.cw, b.ch, b.dpi()
}

func (b *win32Backend) wait(timeout time.Duration, handle func(Event)) {
	if !b.pump() {
		ms := max(timeout/time.Millisecond, 0)
		if ms > 0 {
			call(pMsgWait, 0, 0, 0, uintptr(ms), qsAllInput)
		}
		b.pump()
	}
	ev := b.events
	b.events = nil
	for _, e := range ev {
		handle(e)
	}
}

// pump dispatches every queued message; it reports whether there was any.
func (b *win32Backend) pump() bool {
	any := false
	for call(pPeekMessage, uintptr(unsafe.Pointer(&b.m)), 0, 0, 0, pmRemove) != 0 {
		any = true
		if b.m.message == wmQuit {
			b.events = append(b.events, Event{Kind: eventQuit})
			continue
		}
		call(pTranslateMessage, uintptr(unsafe.Pointer(&b.m)))
		call(pDispatchMessage, uintptr(unsafe.Pointer(&b.m)))
	}
	return any
}

func (b *win32Backend) wake() {
	if h := b.hwnd.Load(); h != 0 {
		call(pPostMessage, h, wmWake, 0, 0)
	}
}

func (b *win32Backend) startTextInput() {} // WM_CHAR always arrives

func (b *win32Backend) setTitle(s string) {
	call(pSetWindowText, b.hwnd.Load(), utf16p(s))
}

func (b *win32Backend) setCursor(c Cursor) {
	id := uintptr(idcArrow)
	switch c {
	case CursorResizeH:
		id = idcSizeWE
	case CursorResizeV:
		id = idcSizeNS
	case CursorHand:
		id = idcHand
	}
	b.cursor = call(pLoadCursor, 0, id)
	call(pSetCursor, b.cursor) // the next WM_SETCURSOR keeps it
}

// setCursorVisible hides or shows the pointer over the client area; a captured
// mouse stays hidden through ShowCursor.
func (b *win32Backend) setCursorVisible(v bool) {
	b.hideCur = !v
	if v {
		call(pSetCursor, b.cursor)
	} else {
		call(pSetCursor, 0)
	}
}

func (b *win32Backend) visible() bool { return call(pIsWindowVisible, b.hwnd.Load()) != 0 }

func (b *win32Backend) show() {
	cmd := uintptr(swShow)
	if b.startMax {
		cmd, b.startMax = swShowMaximized, false
	}
	call(pShowWindow, b.hwnd.Load(), cmd)
}

func (b *win32Backend) raise() {
	h := b.hwnd.Load()
	if call(pIsIconic, h) != 0 {
		call(pShowWindow, h, swRestore)
	}
	// Windows lets only the foreground thread's process take the foreground, so a
	// window opened by a process that is not in front would stay behind. Sharing
	// the foreground thread's input queue for the call lifts that.
	if fg := call(pGetForegroundWindow); fg != 0 && fg != h {
		them, me := call(pGetWindowThreadProcessId, fg, 0), call(pGetCurrentThreadId)
		if them != me && call(pAttachThreadInput, me, them, 1) != 0 {
			defer call(pAttachThreadInput, me, them, 0)
		}
	}
	call(pBringWindowToTop, h)
	call(pSetForegroundWindow, h)
}

func (b *win32Backend) maximize() {
	if !b.visible() { // ShowWindow would show it: wait for show
		b.startMax = true
		return
	}
	call(pShowWindow, b.hwnd.Load(), swMaximize)
}

func (b *win32Backend) restore() {
	b.startMax = false
	if b.visible() {
		call(pShowWindow, b.hwnd.Load(), swRestore)
	}
}

// monitorInfo is MONITORINFO.
type monitorInfo struct {
	size          uint32
	monitor, work [4]int32
	flags         uint32
}

// monitor is the info of the monitor the window is mostly on.
func (b *win32Backend) monitor() (mi monitorInfo, ok bool) {
	h := b.hwnd.Load()
	mon := call(pMonitorFromWindow, h, 2) // MONITOR_DEFAULTTONEAREST
	mi.size = uint32(unsafe.Sizeof(mi))
	return mi, mon != 0 && call(pGetMonitorInfo, mon, uintptr(unsafe.Pointer(&mi))) != 0
}

const (
	gwlStyle        = ^uintptr(15) // -16
	swpFrameChanged = 0x0020
	swpNoSize       = 0x0001
)

// setFullscreen covers the whole monitor with the window and, if it has a
// frame, takes the frame off; false puts the style, place and maximized state
// back.
func (b *win32Backend) setFullscreen(on bool) {
	h := b.hwnd.Load()
	if h == 0 || on == b.fs || !b.visible() {
		return
	}
	if on {
		mi, ok := b.monitor()
		if !ok {
			return
		}
		b.fsMax = call(pIsZoomed, h) != 0
		if b.fsMax {
			call(pShowWindow, h, swRestore)
		}
		call(pGetWindowRect, h, uintptr(unsafe.Pointer(&b.fsRect)))
		b.fsStyle = call(pGetWindowLongPtr, h, gwlStyle)
		if !b.opts.borderless {
			call(pSetWindowLongPtr, h, gwlStyle, b.fsStyle&^wsOverlapped)
		}
		r := mi.monitor
		call(pSetWindowPos, h, 0, uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), swpNoZOrder|swpFrameChanged)
		b.fs = true
		return
	}
	b.fs = false
	call(pSetWindowLongPtr, h, gwlStyle, b.fsStyle)
	r := b.fsRect
	call(pSetWindowPos, h, 0, uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), swpNoZOrder|swpFrameChanged)
	if b.fsMax {
		call(pShowWindow, h, swMaximize)
	}
}

func (b *win32Backend) fullscreen() bool { return b.fs }

// center puts the window in the middle of its monitor's work area.
func (b *win32Backend) center() {
	h := b.hwnd.Load()
	mi, ok := b.monitor()
	if h == 0 || !ok || b.fs || call(pIsZoomed, h) != 0 || call(pIsIconic, h) != 0 {
		return
	}
	call(pGetWindowRect, h, uintptr(unsafe.Pointer(&b.wr)))
	w, ht := b.wr[2]-b.wr[0], b.wr[3]-b.wr[1]
	x, y := mi.work[0]+(mi.work[2]-mi.work[0]-w)/2, mi.work[1]+(mi.work[3]-mi.work[1]-ht)/2
	call(pSetWindowPos, h, 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
}

// workArea is the monitor's area without the taskbar.
func (b *win32Backend) workArea() (Rect, bool) {
	mi, ok := b.monitor()
	if !ok {
		return Rect{}, false
	}
	return Rect{X: mi.work[0], Y: mi.work[1], W: mi.work[2] - mi.work[0], H: mi.work[3] - mi.work[1]}, true
}

// recenter puts the pointer at the middle of the client area.
func (b *win32Backend) recenter() {
	p := point{b.cw / 2, b.ch / 2}
	call(pClientToScreen, b.hwnd.Load(), uintptr(unsafe.Pointer(&p)))
	call(pSetCursorPos, uintptr(p.x), uintptr(p.y))
}

// captureMouse hides the pointer and keeps it in the window; movement is
// reported as DX, DY from the centre.
func (b *win32Backend) captureMouse(on bool) {
	h := b.hwnd.Load()
	if h == 0 || on == b.capt {
		return
	}
	b.capt = on
	if !on {
		b.captRelease()
		return
	}
	b.captApply()
}

// captApply confines the pointer to the client area as it is now and hides
// it, and puts it at the centre. It is called again whenever the window moves,
// resizes or regains the focus, since Windows drops or outdates the clip then.
func (b *win32Backend) captApply() {
	h := b.hwnd.Load()
	if h == 0 || !b.capt || call(pIsIconic, h) != 0 {
		return
	}
	var r [4]int32
	call(pGetClientRect, h, uintptr(unsafe.Pointer(&r)))
	tl, br := point{r[0], r[1]}, point{r[2], r[3]}
	call(pClientToScreen, h, uintptr(unsafe.Pointer(&tl)))
	call(pClientToScreen, h, uintptr(unsafe.Pointer(&br)))
	clip := [4]int32{tl.x, tl.y, br.x, br.y}
	b.captRect = clip
	call(pClipCursor, uintptr(unsafe.Pointer(&clip)))
	if !b.captOn {
		call(pShowCursor, 0)
		call(pSetTimer, h, captTimer, 200, 0)
		b.captOn = true
	}
	b.recenter()
}

// captRelease frees the pointer and shows it again, keeping b.capt so that
// captApply can resume when the focus returns; the hide count stays balanced.
func (b *win32Backend) captRelease() {
	call(pClipCursor, 0)
	if b.captOn {
		call(pShowCursor, 1)
		call(pKillTimer, b.hwnd.Load(), captTimer)
		b.captOn = false
	}
}

// captTimer is the timer that checks the clip is still ours: another program
// or a system popup can replace it without the window losing the focus.
const captTimer = 0xD6C1

// captCheck re-applies the clip if it is no longer the one captApply set.
func (b *win32Backend) captCheck() {
	if !b.capt || !b.captOn {
		return
	}
	var cur [4]int32
	call(pGetClipCursor, uintptr(unsafe.Pointer(&cur)))
	if cur != b.captRect {
		b.captApply()
	}
}

func (b *win32Backend) minimize() { call(pShowWindow, b.hwnd.Load(), swMinimize) }

func (b *win32Backend) maximized() bool {
	if !b.visible() {
		return b.startMax
	}
	return call(pIsZoomed, b.hwnd.Load()) != 0
}

// position is the window's outer top-left; a minimized window has none.
func (b *win32Backend) position() (Point, bool) {
	h := b.hwnd.Load()
	if h == 0 || call(pIsIconic, h) != 0 {
		return Point{}, false
	}
	call(pGetWindowRect, h, uintptr(unsafe.Pointer(&b.wr)))
	return Point{b.wr[0], b.wr[1]}, true
}

func (b *win32Backend) windowHandle() uintptr { return b.hwnd.Load() }

// presentRGBA swizzles the RGBA frame into BGRA (a DIB's order) in a buffer
// kept between frames, then blits it.
func (b *win32Backend) presentRGBA(buf []byte, w, h, stride int) {
	b.presentBand(buf, w, h, stride, 0, h)
}

// presentBand is presentRGBA for a frame that differs from the last one only
// in rows y0 to y1; the rest of the kept buffer is still right.
func (b *win32Backend) presentBand(buf []byte, w, h, stride, y0, y1 int) {
	hw := b.hwnd.Load()
	if w <= 0 || h <= 0 || hw == 0 {
		return
	}
	n := w * h * 4
	if cap(b.bgra) < n {
		b.bgra = make([]byte, n)
	}
	if b.fw != w || b.fh != h || len(b.bgra) != n {
		y0, y1 = 0, h
	}
	y0, y1 = max(y0, 0), min(y1, h)
	b.bgra, b.fw, b.fh = b.bgra[:n], w, h
	if stride%4 == 0 && uintptr(unsafe.Pointer(&buf[0]))%4 == 0 && uintptr(unsafe.Pointer(&b.bgra[0]))%4 == 0 {
		for y := y0; y < y1; y++ {
			s := unsafe.Slice((*uint32)(unsafe.Pointer(&buf[y*stride])), w)
			d := unsafe.Slice((*uint32)(unsafe.Pointer(&b.bgra[y*w*4])), w)
			for x, v := range s { // little-endian: R,G,B,A bytes are A<<24|B<<16|G<<8|R
				d[x] = v&0xFF00FF00 | v>>16&0xFF | v&0xFF<<16
			}
		}
	} else {
		for y := y0; y < y1; y++ {
			s, d := buf[y*stride:y*stride+w*4], b.bgra[y*w*4:(y+1)*w*4]
			for i := 0; i < len(d); i += 4 {
				d[i], d[i+1], d[i+2], d[i+3] = s[i+2], s[i+1], s[i], s[i+3]
			}
		}
	}
	hdc := call(pGetDC, hw)
	if hdc == 0 {
		return
	}
	b.blit(hdc)
	call(pReleaseDC, hw, hdc)
}

// blit draws the last frame at the window's origin.
func (b *win32Backend) blit(hdc uintptr) {
	if b.fw <= 0 || b.fh <= 0 || len(b.bgra) == 0 {
		return
	}
	b.bih = bitmapInfoHeader{size: 40, width: int32(b.fw), height: -int32(b.fh), planes: 1, bitCount: 32}
	call(pStretchDIBits, hdc, 0, 0, uintptr(b.fw), uintptr(b.fh), 0, 0, uintptr(b.fw), uintptr(b.fh),
		uintptr(unsafe.Pointer(&b.bgra[0])), uintptr(unsafe.Pointer(&b.bih)), 0, 0x00CC0020) // DIB_RGB_COLORS, SRCCOPY
}

func (b *win32Backend) clipboard() (s string) {
	if !b.openClipboard() {
		return ""
	}
	defer call(pCloseClipboard)
	h := call(pGetClipboardData, cfUnicode)
	if h == 0 {
		return ""
	}
	p := call(pGlobalLock, h)
	if p == 0 {
		return ""
	}
	defer call(pGlobalUnlock, h)
	var u []uint16
	for q := (*uint16)(ptr(p)); *q != 0; q = (*uint16)(unsafe.Add(unsafe.Pointer(q), 2)) {
		u = append(u, *q)
	}
	return strings.ReplaceAll(string(utf16.Decode(u)), "\r\n", "\n")
}

func (b *win32Backend) setClipboard(s string) { b.putClipboard(s, false) }

// setClipboardSecret also marks the text to stay out of clipboard history,
// cloud sync and clipboard monitors.
func (b *win32Backend) setClipboardSecret(s string) { b.putClipboard(s, true) }

var (
	cfNoMonitor = registerFormat("ExcludeClipboardContentFromMonitorProcessing")
	cfNoHistory = registerFormat("CanIncludeInClipboardHistory")
	cfNoCloud   = registerFormat("CanUploadToCloudClipboard")
)

// putClipboard replaces the clipboard with s; empty s empties it.
func (b *win32Backend) putClipboard(s string, secret bool) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
	u, err := windows.UTF16FromString(s)
	if err != nil || !b.openClipboard() {
		return
	}
	defer call(pCloseClipboard)
	call(pEmptyClipboard)
	if s == "" {
		return
	}
	setData := func(format uint16, data []uint16) {
		h := call(pGlobalAlloc, gmemMove, uintptr(len(data)*2))
		if h == 0 {
			return
		}
		p := call(pGlobalLock, h)
		if p == 0 {
			call(pGlobalFree, h)
			return
		}
		copy(unsafe.Slice((*uint16)(ptr(p)), len(data)), data)
		call(pGlobalUnlock, h)
		if call(pSetClipboardData, uintptr(format), h) == 0 {
			call(pGlobalFree, h)
		}
	}
	setData(uint16(cfUnicode), u)
	if secret {
		zero := []uint16{0, 0} // a DWORD 0
		setData(cfNoMonitor, zero)
		setData(cfNoHistory, zero)
		setData(cfNoCloud, zero)
	}
}

// openClipboard retries: another program may hold the clipboard briefly.
func (b *win32Backend) openClipboard() bool {
	for i := 0; i < 10; i++ {
		if call(pOpenClipboard, b.hwnd.Load()) != 0 {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

// lookup finds the window of a message's hwnd.
func lookup(hwnd uintptr) *win32Backend {
	winMu.Lock()
	defer winMu.Unlock()
	if b := winReg[hwnd]; b != nil {
		return b
	}
	if creating != nil {
		winReg[hwnd] = creating
		return creating
	}
	return nil
}

func wndProc(hwnd, m, wp, lp uintptr) uintptr {
	b := lookup(hwnd)
	if b == nil {
		return call(pDefWindowProc, hwnd, m, wp, lp)
	}
	return b.proc(hwnd, m, wp, lp)
}

func def(hwnd, m, wp, lp uintptr) uintptr { return call(pDefWindowProc, hwnd, m, wp, lp) }

func (b *win32Backend) push(e Event) { b.events = append(b.events, e) }

// liveFrame draws a frame from inside the window procedure while the OS's
// move/size loop runs, so the contents follow the border. It holds no lock,
// and does not nest.
func (b *win32Backend) liveFrame() {
	if !b.sizing || b.inFrame || b.opts.frame == nil {
		return
	}
	b.inFrame = true
	b.opts.frame()
	b.inFrame = false
}

func (b *win32Backend) keyDown(vk uintptr) bool {
	return call(pGetKeyState, vk)&0x8000 != 0
}

// keyOn reports whether a toggle key (a lock) is on.
func (b *win32Backend) keyOn(vk uintptr) bool {
	return call(pGetKeyState, vk)&1 != 0
}

func (b *win32Backend) proc(hwnd, m, wp, lp uintptr) uintptr {
	switch m {
	case wmGetObject:
		if b.uia != nil {
			if r, ok := b.uia.getObject(hwnd, wp, lp); ok {
				return r
			}
		}
	case wmTray:
		b.trayEvent(wp, lp)
		return 0
	case wmClose:
		b.push(Event{Kind: eventCloseRequest})
		return 0
	case wmSettingChange:
		b.push(Event{Kind: eventSettings})
	case wmWake:
		b.push(Event{Kind: eventOther})
		return 0
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		hdc := call(pBeginPaint, hwnd, uintptr(unsafe.Pointer(&b.ps)))
		b.blit(hdc)
		call(pEndPaint, hwnd, uintptr(unsafe.Pointer(&b.ps)))
		return 0
	case wmSize:
		if wp != sizeMinimize {
			b.cw, b.ch = int32(lp&0xFFFF), int32(lp>>16&0xFFFF)
			b.push(Event{Kind: eventResize})
			b.captApply()
			b.liveFrame()
		}
		return 0
	case wmEnterSizeMove:
		b.sizing = true
		return 0
	case wmExitSizeMove:
		b.sizing = false
		b.captApply()
		return 0
	case wmTimer:
		if wp == captTimer {
			b.captCheck()
			return 0
		}
	case wmMove:
		b.captApply()
	case wmSetFocus:
		b.captApply()
	case wmDpiChanged:
		r := (*[4]int32)(ptr(lp)) // the suggested window rectangle
		call(pSetWindowPos, hwnd, 0, uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]),
			swpNoZOrder|swpNoActivate)
		b.push(Event{Kind: eventResize})
		b.captApply()
		return 0
	case wmGetMinMaxInfo:
		mi := (*minMaxInfo)(ptr(lp))
		dpi := call(pGetDpiForWindow, hwnd)
		if dpi == 0 {
			dpi = call(pGetDpiForSystem)
		}
		if dpi == 0 {
			dpi = 96
		}
		s := float64(dpi) / 96
		b.rc = [4]int32{0, 0, int32(float64(b.opts.minSize.W) * s), int32(float64(b.opts.minSize.H) * s)}
		if !b.opts.borderless {
			call(pAdjustRectForDpi, uintptr(unsafe.Pointer(&b.rc)), wsOverlapped, 0, wsExAcceptFl, dpi)
		}
		mi.minTrack = point{b.rc[2] - b.rc[0], b.rc[3] - b.rc[1]}
		return 0
	case wmNCCalcSize:
		if !b.opts.borderless {
			break
		}
		// No frame: the client area is the whole window, except that a maximized
		// window overhangs the screen by the frame's width.
		if wp != 0 && call(pIsZoomed, hwnd) != 0 {
			dpi := call(pGetDpiForWindow, hwnd)
			fx := int32(call(pGetSystemMetricsDpi, smCxFrame, dpi) + call(pGetSystemMetricsDpi, smPadBorder, dpi))
			fy := int32(call(pGetSystemMetricsDpi, smCyFrame, dpi) + call(pGetSystemMetricsDpi, smPadBorder, dpi))
			r := (*[4]int32)(ptr(lp))
			r[0], r[1], r[2], r[3] = r[0]+fx, r[1]+fy, r[2]-fx, r[3]-fy
		}
		return 0
	case wmKillFocus:
		if b.capt {
			b.captRelease()
		}
		b.push(Event{Kind: EventFocusLost})
	case wmNCActivate:
		if b.opts.borderless { // -1: do not paint the hidden frame (the white border)
			return def(hwnd, m, wp, ^uintptr(0))
		}
	case wmSetCursor:
		if uint16(lp) == 1 && b.hideCur { // HTCLIENT
			call(pSetCursor, 0)
			return 1
		}
		if uint16(lp) == 1 && b.cursor != 0 {
			call(pSetCursor, b.cursor)
			return 1
		}
	case wmNCHitTest:
		return b.hitTest(hwnd, m, wp, lp)
	case wmMouseMove:
		x, y := int32(int16(lp)), int32(int16(lp>>16))
		if b.capt {
			b.captCheck()
			cx, cy := b.cw/2, b.ch/2
			if x != cx || y != cy {
				b.recenter()
				b.push(Event{Kind: EventMouseMove, X: cx, Y: cy, DX: x - cx, DY: y - cy})
			}
			return 0
		}
		b.push(Event{Kind: EventMouseMove, X: x, Y: y})
		return 0
	case wmLButtonDown, wmMButtonDown, wmRButtonDown, wmXButtonDown:
		btn := b.button(m, wp)
		x, y := int32(int16(lp)), int32(int16(lp>>16))
		if b.down == 0 {
			call(pSetCapture, hwnd)
		}
		b.down |= 1 << btn
		b.push(Event{Kind: EventMouseDown, X: x, Y: y, Button: btn, Clicks: b.clickCount(btn, x, y)})
		return b.xResult(m)
	case wmLButtonUp, wmMButtonUp, wmRButtonUp, wmXButtonUp:
		btn := b.button(m, wp)
		b.down &^= 1 << btn
		if b.down == 0 {
			call(pReleaseCapture)
		}
		b.push(Event{Kind: EventMouseUp, X: int32(int16(lp)), Y: int32(int16(lp >> 16)), Button: btn})
		return b.xResult(m)
	case wmCaptureChange:
		b.down = 0
		return 0
	case wmMouseWheel:
		b.wheelAcc += int32(int16(wp >> 16))
		if n := b.wheelAcc / 120; n != 0 { // WHEEL_DELTA; finer wheels add up
			b.wheelAcc -= n * 120
			b.push(Event{Kind: EventWheel, Wheel: n})
		}
		return 0
	case wmMouseHWheel:
		b.hwheelAcc += int32(int16(wp >> 16))
		if n := b.hwheelAcc / 120; n != 0 {
			b.hwheelAcc -= n * 120
			b.push(Event{Kind: EventWheelX, Wheel: n})
		}
		return 0
	case wmKeyDown, wmSysKeyDown:
		if e, ok := b.key(wp, lp, true); ok {
			b.push(e)
		}
		if m == wmSysKeyDown && wp == vkF4 { // Alt+F4 closes
			return def(hwnd, m, wp, lp)
		}
		if m == wmSysKeyDown && wp == vkSpace { // Alt+Space opens the system menu
			return def(hwnd, m, wp, lp)
		}
		return 0
	case wmKeyUp, wmSysKeyUp:
		if e, ok := b.key(wp, lp, false); ok {
			b.push(e)
		}
		return 0 // not DefWindowProc: a lone Alt would start the menu bar
	case wmSysChar:
		if wp == vkSpace {
			return def(hwnd, m, wp, lp)
		}
		return 0
	case wmChar:
		b.char(uint16(wp))
		return 0
	case wmImeSetContext:
		// Our own composition is drawn inline, so hide the IME's.
		return def(hwnd, m, wp, lp&^iscShowUIComposition)
	case wmImeStartComposition:
		return 0
	case wmImeComposition:
		b.imeComposition(hwnd, lp)
		return 0
	case wmImeEndComposition:
		b.push(Event{Kind: EventPreedit})
		return 0
	case wmDropFiles:
		var pt struct{ x, y int32 }
		call(pDragQueryPoint, wp, uintptr(unsafe.Pointer(&pt)))
		n := call(pDragQueryFile, wp, 0xFFFFFFFF, 0, 0)
		var files []string
		for i := uintptr(0); i < n; i++ {
			l := call(pDragQueryFile, wp, i, 0, 0)
			u := make([]uint16, l+1)
			call(pDragQueryFile, wp, i, uintptr(unsafe.Pointer(&u[0])), l+1)
			files = append(files, windows.UTF16ToString(u))
		}
		call(pDragFinish, wp)
		if len(files) > 0 {
			b.push(Event{Kind: EventDropFile, X: pt.x, Y: pt.y, Files: files})
		}
		return 0
	}
	return def(hwnd, m, wp, lp)
}

// button is the ui button number (1 left, 2 middle, 3 right, 4 and 5 the X buttons).
func (b *win32Backend) button(m, wp uintptr) uint8 {
	switch m {
	case wmLButtonDown, wmLButtonUp:
		return 1
	case wmMButtonDown, wmMButtonUp:
		return 2
	case wmRButtonDown, wmRButtonUp:
		return 3
	}
	if wp>>16&0xFFFF == 2 { // XBUTTON2
		return 5
	}
	return 4
}

// xResult is what an X button message must return: TRUE.
func (b *win32Backend) xResult(m uintptr) uintptr {
	if m == wmXButtonDown || m == wmXButtonUp {
		return 1
	}
	return 0
}

// clickCount counts presses of one button close in time and place.
func (b *win32Backend) clickCount(btn uint8, x, y int32) uint8 {
	now := time.Now()
	dx := int32(call(pGetSystemMetrics, smCxDblClk)) / 2
	dy := int32(call(pGetSystemMetrics, smCyDblClk)) / 2
	near := b.lastPt.x-x <= dx && x-b.lastPt.x <= dx && b.lastPt.y-y <= dy && y-b.lastPt.y <= dy
	if btn == b.lastBtn && near && now.Sub(b.lastAt) <= time.Duration(call(pGetDoubleClickTime))*time.Millisecond {
		b.nClicks = min(b.nClicks+1, 255)
	} else {
		b.nClicks = 1
	}
	b.lastBtn, b.lastAt, b.lastPt = btn, now, point{x, y}
	return b.nClicks
}

func (b *win32Backend) char(c uint16) {
	r := rune(c)
	switch {
	case c >= 0xD800 && c < 0xDC00:
		b.pending = c
		return
	case c >= 0xDC00 && c < 0xE000:
		hi := b.pending
		b.pending = 0
		if hi == 0 {
			return
		}
		r = utf16.DecodeRune(rune(hi), rune(c))
	default:
		b.pending = 0
	}
	if r < 0x20 || r == 0x7f { // Enter, Tab, Esc and Ctrl+letter arrive as keys
		return
	}
	b.push(Event{Kind: EventText, Text: string(r)})
}

func (b *win32Backend) key(vk, lp uintptr, down bool) (Event, bool) {
	scan := uint16(lp >> 16 & 0xFF)
	if lp&(1<<24) != 0 {
		scan |= 0x100
	}
	if scan == 0x12A || scan == 0x136 { // the fake Shift that brackets some extended keys
		return Event{}, false
	}
	sc := int32(scanToHID[scan])
	if vk == vkPause {
		sc = 72
	}
	if sc == 0 {
		return Event{}, false
	}
	alt := b.keyDown(vkMenu)
	caps, num, scroll := b.keyOn(vkCapital), b.keyOn(vkNumlock), b.keyOn(vkScroll)
	if !down {
		return Event{Kind: EventKeyUp, Key: sc, Alt: alt, Caps: caps, Num: num, Scroll: scroll}, true
	}
	return Event{Kind: EventKey, Key: sc, Ctrl: b.keyDown(vkControl), Shift: b.keyDown(vkShift),
		Alt: alt, Caps: caps, Num: num, Scroll: scroll, Repeat: lp&(1<<30) != 0}, true
}

// hitTest answers WM_NCHITTEST from the ui's HitTest.
func (b *win32Backend) hitTest(hwnd, m, wp, lp uintptr) uintptr {
	r := uintptr(htClient)
	if !b.opts.borderless {
		if r = def(hwnd, m, wp, lp); r != htClient {
			return r
		}
	}
	if b.opts.hitTest == nil {
		return r
	}
	b.pt = point{int32(int16(lp)), int32(int16(lp >> 16))}
	call(pScreenToClient, hwnd, uintptr(unsafe.Pointer(&b.pt)))
	v := b.opts.hitTest(b.pt.x, b.pt.y)
	if v < 0 || int(v) >= len(hitCodes) {
		return r
	}
	if v >= HitResizeTopLeft && call(pIsZoomed, hwnd) != 0 {
		return htClient
	}
	return hitCodes[v]
}

// scanToHID maps a keyboard scan code (set 1, bit 8 for an extended key) to
// the USB HID usage the toolkit uses as a key code.
var scanToHID = func() (t [0x200]uint8) {
	for i, c := range []uint8{ // 0x01 to 0x0B: Esc, 1 to 0
		41, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39} {
		t[0x01+i] = c
	}
	for i, c := range []uint8{ // 0x0C to 0x1B: - = Bksp Tab q w e r t y u i o p [ ]
		45, 46, 42, 43, 20, 26, 8, 21, 23, 28, 24, 12, 18, 19, 47, 48} {
		t[0x0C+i] = c
	}
	t[0x1C], t[0x1D] = 40, 224 // Return, left Ctrl
	for i, c := range []uint8{ // 0x1E to 0x29: a s d f g h j k l ; ' `
		4, 22, 7, 9, 10, 11, 13, 14, 15, 51, 52, 53} {
		t[0x1E+i] = c
	}
	t[0x2A], t[0x2B] = 225, 49 // left Shift, backslash
	for i, c := range []uint8{ // 0x2C to 0x35: z x c v b n m , . /
		29, 27, 6, 25, 5, 17, 16, 54, 55, 56} {
		t[0x2C+i] = c
	}
	t[0x36], t[0x37], t[0x38], t[0x39], t[0x3A] = 229, 85, 226, 44, 57 // right Shift, KP *, left Alt, Space, Caps
	for i := 0; i < 10; i++ {                                          // F1 to F10
		t[0x3B+i] = uint8(58 + i)
	}
	t[0x45], t[0x46] = 83, 71  // NumLock, ScrollLock
	for i, c := range []uint8{ // 0x47 to 0x53: KP 7 8 9 - 4 5 6 + 1 2 3 0 .
		95, 96, 97, 86, 92, 93, 94, 87, 89, 90, 91, 98, 99} {
		t[0x47+i] = c
	}
	t[0x56], t[0x57], t[0x58] = 100, 68, 69 // the extra key by left Shift, F11, F12
	t[0x54], t[0x59] = 70, 103              // Alt+PrintScreen, keypad =
	for i, sc := range []int{0x64, 0x65, 0x66, 0x67, 0x68, 0x69, 0x6A, 0x6B, 0x6C, 0x6D, 0x6E, 0x76} {
		t[sc] = uint8(104 + i) // F13 to F24
	}
	// Extended keys.
	for sc, c := range map[int]uint8{
		0x11C: 88, 0x11D: 228, 0x135: 84, 0x137: 70, 0x138: 230, 0x145: 83,
		0x147: 74, 0x148: 82, 0x149: 75, 0x14B: 80, 0x14D: 79, 0x14F: 77,
		0x150: 81, 0x151: 78, 0x152: 73, 0x153: 76,
		0x15B: 227, 0x15C: 231, 0x15D: 101,
	} {
		t[sc] = c
	}
	return
}()
