//go:build windows

package main

// Thin bindings to the parts of the Win32 API this program uses.
// Pointer arguments are converted inside the Call expression so the Go
// runtime keeps them alive and in place for the duration of the call.

import (
	"math"
	"syscall"
	"unsafe"
)

var (
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modGdi32    = syscall.NewLazyDLL("gdi32.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")
	modWinmm    = syscall.NewLazyDLL("winmm.dll")
	modGdiplus  = syscall.NewLazyDLL("gdiplus.dll")
	modDwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	modAdvapi32 = syscall.NewLazyDLL("advapi32.dll")

	pRegisterClassExW              = modUser32.NewProc("RegisterClassExW")
	pCreateWindowExW               = modUser32.NewProc("CreateWindowExW")
	pDefWindowProcW                = modUser32.NewProc("DefWindowProcW")
	pDestroyWindow                 = modUser32.NewProc("DestroyWindow")
	pShowWindow                    = modUser32.NewProc("ShowWindow")
	pGetMessageW                   = modUser32.NewProc("GetMessageW")
	pTranslateMessage              = modUser32.NewProc("TranslateMessage")
	pDispatchMessageW              = modUser32.NewProc("DispatchMessageW")
	pIsDialogMessageW              = modUser32.NewProc("IsDialogMessageW")
	pPostQuitMessage               = modUser32.NewProc("PostQuitMessage")
	pSendMessageW                  = modUser32.NewProc("SendMessageW")
	pPostMessageW                  = modUser32.NewProc("PostMessageW")
	pSetWindowTextW                = modUser32.NewProc("SetWindowTextW")
	pGetWindowTextW                = modUser32.NewProc("GetWindowTextW")
	pMoveWindow                    = modUser32.NewProc("MoveWindow")
	pSetWindowPos                  = modUser32.NewProc("SetWindowPos")
	pGetWindowRect                 = modUser32.NewProc("GetWindowRect")
	pGetClientRect                 = modUser32.NewProc("GetClientRect")
	pInvalidateRect                = modUser32.NewProc("InvalidateRect")
	pBeginPaint                    = modUser32.NewProc("BeginPaint")
	pEndPaint                      = modUser32.NewProc("EndPaint")
	pFillRect                      = modUser32.NewProc("FillRect")
	pDrawTextW                     = modUser32.NewProc("DrawTextW")
	pLoadCursorW                   = modUser32.NewProc("LoadCursorW")
	pLoadIconW                     = modUser32.NewProc("LoadIconW")
	pSetTimer                      = modUser32.NewProc("SetTimer")
	pRegisterHotKey                = modUser32.NewProc("RegisterHotKey")
	pUnregisterHotKey              = modUser32.NewProc("UnregisterHotKey")
	pGetCursorPos                  = modUser32.NewProc("GetCursorPos")
	pSetCursorPos                  = modUser32.NewProc("SetCursorPos")
	pSendMessageTimeoutW           = modUser32.NewProc("SendMessageTimeoutW")
	pSendInput                     = modUser32.NewProc("SendInput")
	pGetSystemMetrics              = modUser32.NewProc("GetSystemMetrics")
	pGetDC                         = modUser32.NewProc("GetDC")
	pReleaseDC                     = modUser32.NewProc("ReleaseDC")
	pSetLayeredWindowAttributes    = modUser32.NewProc("SetLayeredWindowAttributes")
	pSetWindowRgn                  = modUser32.NewProc("SetWindowRgn")
	pSetForegroundWindow           = modUser32.NewProc("SetForegroundWindow")
	pSetFocus                      = modUser32.NewProc("SetFocus")
	pSetCapture                    = modUser32.NewProc("SetCapture")
	pReleaseCapture                = modUser32.NewProc("ReleaseCapture")
	pGetDpiForWindow               = modUser32.NewProc("GetDpiForWindow")
	pSetProcessDpiAwarenessContext = modUser32.NewProc("SetProcessDpiAwarenessContext")
	pSetProcessDPIAware            = modUser32.NewProc("SetProcessDPIAware")
	pAdjustWindowRectEx            = modUser32.NewProc("AdjustWindowRectEx")
	pAdjustWindowRectExForDpi      = modUser32.NewProc("AdjustWindowRectExForDpi")
	pSetWindowDisplayAffinity      = modUser32.NewProc("SetWindowDisplayAffinity")
	pMonitorFromPoint              = modUser32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW               = modUser32.NewProc("GetMonitorInfoW")
	pMessageBoxW                   = modUser32.NewProc("MessageBoxW")
	pFrameRect                     = modUser32.NewProc("FrameRect")
	pIsWindow                      = modUser32.NewProc("IsWindow")
	pIsIconic                      = modUser32.NewProc("IsIconic")
	pWindowFromPoint               = modUser32.NewProc("WindowFromPoint")
	pScreenToClient                = modUser32.NewProc("ScreenToClient")
	pEnableWindow                  = modUser32.NewProc("EnableWindow")
	pGetAncestor                   = modUser32.NewProc("GetAncestor")
	pSetWindowsHookExW             = modUser32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHookEx           = modUser32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx                = modUser32.NewProc("CallNextHookEx")
	pKillTimer                     = modUser32.NewProc("KillTimer")
	pTrackMouseEvent               = modUser32.NewProc("TrackMouseEvent")
	pGetFocus                      = modUser32.NewProc("GetFocus")
	pIsWindowEnabled               = modUser32.NewProc("IsWindowEnabled")
	pLoadImageW                    = modUser32.NewProc("LoadImageW")
	pDrawIconEx                    = modUser32.NewProc("DrawIconEx")
	pDestroyIcon                   = modUser32.NewProc("DestroyIcon")
	pRedrawWindow                  = modUser32.NewProc("RedrawWindow")
	pGetAsyncKeyState              = modUser32.NewProc("GetAsyncKeyState")
	pMapVirtualKeyW                = modUser32.NewProc("MapVirtualKeyW")

	pCreateCompatibleDC     = modGdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = modGdi32.NewProc("CreateCompatibleBitmap")
	pCreateDIBSection       = modGdi32.NewProc("CreateDIBSection")
	pSelectObject           = modGdi32.NewProc("SelectObject")
	pDeleteObject           = modGdi32.NewProc("DeleteObject")
	pDeleteDC               = modGdi32.NewProc("DeleteDC")
	pBitBlt                 = modGdi32.NewProc("BitBlt")
	pGdiFlush               = modGdi32.NewProc("GdiFlush")
	pCreateSolidBrush       = modGdi32.NewProc("CreateSolidBrush")
	pCreatePen              = modGdi32.NewProc("CreatePen")
	pCreateFontW            = modGdi32.NewProc("CreateFontW")
	pSetTextColor           = modGdi32.NewProc("SetTextColor")
	pSetBkMode              = modGdi32.NewProc("SetBkMode")
	pSetBkColor             = modGdi32.NewProc("SetBkColor")
	pCreateEllipticRgn      = modGdi32.NewProc("CreateEllipticRgn")
	pCreateRectRgn          = modGdi32.NewProc("CreateRectRgn")
	pCombineRgn             = modGdi32.NewProc("CombineRgn")
	pRoundRect              = modGdi32.NewProc("RoundRect")
	pGetDeviceCaps          = modGdi32.NewProc("GetDeviceCaps")
	pStretchBlt             = modGdi32.NewProc("StretchBlt")
	pSetStretchBltMode      = modGdi32.NewProc("SetStretchBltMode")
	pGetTextExtentPoint32W  = modGdi32.NewProc("GetTextExtentPoint32W")
	pSetTextCharacterExtra  = modGdi32.NewProc("SetTextCharacterExtra")
	pGetTextFaceW           = modGdi32.NewProc("GetTextFaceW")

	pGdiplusStartup         = modGdiplus.NewProc("GdiplusStartup")
	pGdipCreateFromHDC      = modGdiplus.NewProc("GdipCreateFromHDC")
	pGdipDeleteGraphics     = modGdiplus.NewProc("GdipDeleteGraphics")
	pGdipSetSmoothingMode   = modGdiplus.NewProc("GdipSetSmoothingMode")
	pGdipSetPixelOffsetMode = modGdiplus.NewProc("GdipSetPixelOffsetMode")
	pGdipCreateSolidFill    = modGdiplus.NewProc("GdipCreateSolidFill")
	pGdipDeleteBrush        = modGdiplus.NewProc("GdipDeleteBrush")
	pGdipCreatePen1         = modGdiplus.NewProc("GdipCreatePen1")
	pGdipDeletePen          = modGdiplus.NewProc("GdipDeletePen")
	pGdipCreatePath         = modGdiplus.NewProc("GdipCreatePath")
	pGdipDeletePath         = modGdiplus.NewProc("GdipDeletePath")
	pGdipAddPathArc         = modGdiplus.NewProc("GdipAddPathArc")
	pGdipClosePathFigure    = modGdiplus.NewProc("GdipClosePathFigure")
	pGdipFillPath           = modGdiplus.NewProc("GdipFillPath")
	pGdipDrawPath           = modGdiplus.NewProc("GdipDrawPath")
	pGdipFillRectangle      = modGdiplus.NewProc("GdipFillRectangle")
	pGdipFillEllipse        = modGdiplus.NewProc("GdipFillEllipse")
	pGdipFillPie            = modGdiplus.NewProc("GdipFillPie")
	pGdipDrawEllipse        = modGdiplus.NewProc("GdipDrawEllipse")
	pGdipDrawLine           = modGdiplus.NewProc("GdipDrawLine")

	pDwmSetWindowAttribute = modDwmapi.NewProc("DwmSetWindowAttribute")
	pRegGetValueW          = modAdvapi32.NewProc("RegGetValueW")

	pGetModuleHandleW  = modKernel32.NewProc("GetModuleHandleW")
	pGetCurrentThread  = modKernel32.NewProc("GetCurrentThread")
	pSetThreadPriority = modKernel32.NewProc("SetThreadPriority")

	pTimeBeginPeriod = modWinmm.NewProc("timeBeginPeriod")
	pTimeEndPeriod   = modWinmm.NewProc("timeEndPeriod")
)

const (
	wsOverlapped   = 0x00000000
	wsCaption      = 0x00C00000
	wsSysMenu      = 0x00080000
	wsMinimizeBox  = 0x00020000
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsTabStop      = 0x00010000
	wsPopup        = 0x80000000
	wsClipChildren = 0x02000000

	wsExTopmost     = 0x00000008
	wsExTransparent = 0x00000020
	wsExToolWindow  = 0x00000080
	wsExClientEdge  = 0x00000200
	wsExLayered     = 0x00080000
	wsExNoActivate  = 0x08000000

	bsPushButton   = 0x0
	bsAutoCheckbox = 0x3
	bsRadioButton  = 0x4
	bsOwnerDraw    = 0xB

	esCenter      = 0x1
	esAutoHScroll = 0x80
	esNumber      = 0x2000
	ssNoPrefix    = 0x80

	bnClicked   = 0
	enSetFocus  = 0x100
	enKillFocus = 0x200
	enChange    = 0x300

	emSetSel       = 0xB1
	emSetLimitText = 0xC5
	emSetMargins   = 0xD3

	wmCreate         = 0x0001
	wmDestroy        = 0x0002
	wmSetFocus       = 0x0007
	wmKillFocus      = 0x0008
	wmEnable         = 0x000A
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmEraseBkgnd     = 0x0014
	wmSettingChange  = 0x001A
	wmMouseActivate  = 0x0021
	wmSetFont        = 0x0030
	wmGetDlgCode     = 0x0087
	wmKeyDown        = 0x0100
	wmKeyUp          = 0x0101
	wmChar           = 0x0102
	wmSysKeyDown     = 0x0104
	wmSysKeyUp       = 0x0105
	wmSysChar        = 0x0106
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmCtlColorEdit   = 0x0133
	wmCtlColorStatic = 0x0138
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmLButtonUp      = 0x0202
	wmLButtonDblClk  = 0x0203
	wmRButtonDown    = 0x0204
	wmRButtonUp      = 0x0205
	wmMouseWheel     = 0x020A
	wmCaptureChanged = 0x0215
	wmMouseLeave     = 0x02A3
	wmHotKey         = 0x0312
	wmThemeChanged   = 0x031A
	wmDpiChanged     = 0x02E0
	wmApp            = 0x8000

	csDblClks = 0x8 // class style: send double-click messages

	dlgcWantArrows  = 0x1
	dlgcWantAllKeys = 0x4
	dlgcWantChars   = 0x80

	idOK     = 1
	idCancel = 2

	swHide    = 0
	swShowNA  = 8
	swShow    = 5
	swRestore = 9

	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	lwaAlpha = 0x2

	idcArrow = 32512
	idcCross = 32515
	idcHand  = 32649

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCxVirtualScreen = 78
	smCyVirtualScreen = 79

	modAlt      = 0x1
	modControl  = 0x2
	modShift    = 0x4
	modWin      = 0x8
	modNoRepeat = 0x4000
	vkBack      = 0x08
	vkTab       = 0x09
	vkEscape    = 0x1B
	vkSpace     = 0x20
	vkUp        = 0x26
	vkDown      = 0x28
	vkDelete    = 0x2E
	vkF2        = 0x71
	vkF6        = 0x75
	vkF7        = 0x76
	vkF8        = 0x77

	inputMouse            = 0
	mouseeventfMove       = 0x0001
	mouseeventfLeftDown   = 0x0002
	mouseeventfLeftUp     = 0x0004
	mouseeventfVirtualDsk = 0x4000
	mouseeventfAbsolute   = 0x8000

	srcCopy      = 0x00CC0020
	dibRGBColors = 0

	rgnOr   = 2
	rgnDiff = 4

	dtLeft        = 0x0
	dtCenter      = 0x1
	dtRight       = 0x2
	dtVCenter     = 0x4
	dtBottom      = 0x8
	dtWordBreak   = 0x10
	dtSingleLine  = 0x20
	dtNoClip      = 0x100
	dtNoPrefix    = 0x800
	dtEndEllipsis = 0x8000

	bkTransparent = 1

	fwNormal   = 400
	fwSemiBold = 600

	wdaExcludeFromCapture = 0x11
	threadPriorityHighest = 2
	monitorDefaultToNear  = 2
	maNoActivate          = 3
	mbOK                  = 0x0
	mbYesNo               = 0x4
	idYes                 = 6
	mbIconWarning         = 0x30
	logPixelsX            = 88
	psSolid               = 0
	mkLButton             = 0x0001
	gaRoot                = 2
	smtoAbortIfHung       = 0x0002
	whMouseLL             = 14
	llmhfInjected         = 0x1
	colorOnColor          = 3
	tmeLeave              = 0x2
	mapvkVkToChar         = 2
	imageIcon             = 1
	diNormal              = 3
	rdwInvalidate         = 0x1
	rdwErase              = 0x4
	rdwAllChildren        = 0x80
	rdwFrame              = 0x400

	dwmwaDarkModeOld  = 19
	dwmwaDarkMode     = 20
	dwmwaBorderColor  = 34
	dwmwaCaptionColor = 35
	dwmwaTextColor    = 36

	hkeyCurrentUser = 0x80000001
	rrfRtRegDword   = 0x10

	gpSmoothAntiAlias = 4
	gpPixelOffsetHalf = 4
)

var (
	hwndTopmost    = ^uintptr(0) // (HWND)-1
	hwndNoTopmost  = ^uintptr(1) // (HWND)-2
	dpiContextPMv2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
)

type POINT struct{ X, Y int32 }

type RECT struct{ Left, Top, Right, Bottom int32 }

type MSG struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       POINT
	LPrivate uint32
}

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type PAINTSTRUCT struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     RECT
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type MOUSEINPUT struct {
	Dx          int32
	Dy          int32
	MouseData   uint32
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

// INPUT with the mouse member of the union; 40 bytes on 64-bit Windows.
type INPUT struct {
	Type uint32
	Mi   MOUSEINPUT
}

type BITMAPINFOHEADER struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type TRACKMOUSEEVENT struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}

type gdiplusStartupInput struct {
	Version                  uint32
	DebugEventCallback       uintptr
	SuppressBackgroundThread int32
	SuppressExternalCodecs   int32
}

type MSLLHOOKSTRUCT struct {
	Pt          POINT
	MouseData   uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type MONITORINFO struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
}

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func loword(v uintptr) uint32 { return uint32(v) & 0xFFFF }
func hiword(v uintptr) uint32 { return (uint32(v) >> 16) & 0xFFFF }

func rgb(r, g, b uint8) uint32 { return uint32(r) | uint32(g)<<8 | uint32(b)<<16 }

func available(p *syscall.LazyProc) bool { return p.Find() == nil }

// ---- user32 ----

func registerClass(wc *WNDCLASSEXW) uintptr {
	r, _, _ := pRegisterClassExW.Call(uintptr(unsafe.Pointer(wc)))
	return r
}

func createWindow(exStyle uint32, class, title string, style uint32, x, y, w, h int32, parent, id, inst uintptr) uintptr {
	r, _, _ := pCreateWindowExW.Call(uintptr(exStyle),
		uintptr(unsafe.Pointer(utf16(class))), uintptr(unsafe.Pointer(utf16(title))),
		uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, id, inst, 0)
	return r
}

func defWindowProc(hwnd, msg, wp, lp uintptr) uintptr {
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func destroyWindow(hwnd uintptr)       { pDestroyWindow.Call(hwnd) }
func showWindow(hwnd uintptr, cmd int) { pShowWindow.Call(hwnd, uintptr(cmd)) }
func isWindow(hwnd uintptr) bool {
	r, _, _ := pIsWindow.Call(hwnd)
	return r != 0
}

func windowFromPoint(p POINT) uintptr {
	packed := uintptr(uint32(p.X)) | uintptr(uint32(p.Y))<<32
	r, _, _ := pWindowFromPoint.Call(packed)
	return r
}

func rootWindow(hwnd uintptr) uintptr {
	r, _, _ := pGetAncestor.Call(hwnd, gaRoot)
	if r == 0 {
		return hwnd
	}
	return r
}

func screenToClient(hwnd uintptr, p *POINT) {
	pScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(p)))
}

func enableWindow(hwnd uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	pEnableWindow.Call(hwnd, v)
}
func isIconic(hwnd uintptr) bool {
	r, _, _ := pIsIconic.Call(hwnd)
	return r != 0
}

func getMessage(m *MSG) int32 {
	r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(m)), 0, 0, 0)
	return int32(r)
}
func translateMessage(m *MSG) { pTranslateMessage.Call(uintptr(unsafe.Pointer(m))) }
func dispatchMessage(m *MSG)  { pDispatchMessageW.Call(uintptr(unsafe.Pointer(m))) }
func isDialogMessage(hwnd uintptr, m *MSG) bool {
	r, _, _ := pIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(m)))
	return r != 0
}
func postQuitMessage(code int) { pPostQuitMessage.Call(uintptr(code)) }

func sendMessage(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := pSendMessageW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}
func postMessage(hwnd uintptr, msg uint32, wp, lp uintptr) {
	pPostMessageW.Call(hwnd, uintptr(msg), wp, lp)
}

func setWindowText(hwnd uintptr, s string) {
	pSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(utf16(s))))
}

func getWindowText(hwnd uintptr) string {
	buf := make([]uint16, 256)
	pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}

func moveWindow(hwnd uintptr, x, y, w, h int32) {
	pMoveWindow.Call(hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
}

func setWindowPos(hwnd, after uintptr, x, y, w, h int32, flags uint32) {
	pSetWindowPos.Call(hwnd, after, uintptr(x), uintptr(y), uintptr(w), uintptr(h), uintptr(flags))
}

func getWindowRect(hwnd uintptr) RECT {
	var r RECT
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

func getClientRect(hwnd uintptr) RECT {
	var r RECT
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

func invalidate(hwnd uintptr) { pInvalidateRect.Call(hwnd, 0, 0) }

func beginPaint(hwnd uintptr, ps *PAINTSTRUCT) uintptr {
	r, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(ps)))
	return r
}
func endPaint(hwnd uintptr, ps *PAINTSTRUCT) { pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(ps))) }

func loadCursor(id uintptr) uintptr {
	r, _, _ := pLoadCursorW.Call(0, id)
	return r
}

func loadIconNamed(inst uintptr, name string) uintptr {
	r, _, _ := pLoadIconW.Call(inst, uintptr(unsafe.Pointer(utf16(name))))
	return r
}

func setTimer(hwnd, id uintptr, ms uint32) { pSetTimer.Call(hwnd, id, uintptr(ms), 0) }
func killTimer(hwnd, id uintptr)           { pKillTimer.Call(hwnd, id) }

func setMouseHook(proc uintptr, inst uintptr) uintptr {
	r, _, _ := pSetWindowsHookExW.Call(whMouseLL, proc, inst, 0)
	return r
}
func unhook(h uintptr) { pUnhookWindowsHookEx.Call(h) }
func callNextHook(code, wp, lp uintptr) uintptr {
	r, _, _ := pCallNextHookEx.Call(0, code, wp, lp)
	return r
}

func registerHotKey(hwnd uintptr, id int, mods, vk uint32) bool {
	r, _, _ := pRegisterHotKey.Call(hwnd, uintptr(id), uintptr(mods), uintptr(vk))
	return r != 0
}
func unregisterHotKey(hwnd uintptr, id int) { pUnregisterHotKey.Call(hwnd, uintptr(id)) }

func getCursorPos() POINT {
	var p POINT
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

func setCursorPos(p POINT) { pSetCursorPos.Call(uintptr(p.X), uintptr(p.Y)) }

// sendClickMessage delivers a message synchronously but gives up if the target
// is hung, so a frozen game can't block the engine.
func sendClickMessage(hwnd uintptr, msg uint32, wp, lp uintptr) {
	var res uintptr
	pSendMessageTimeoutW.Call(hwnd, uintptr(msg), wp, lp, smtoAbortIfHung, 200, uintptr(unsafe.Pointer(&res)))
}

func sendInput(in []INPUT) {
	if len(in) == 0 {
		return
	}
	pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
}

func getSystemMetrics(i int) int32 {
	r, _, _ := pGetSystemMetrics.Call(uintptr(i))
	return int32(r)
}

func getDC(hwnd uintptr) uintptr {
	r, _, _ := pGetDC.Call(hwnd)
	return r
}
func releaseDC(hwnd, hdc uintptr) { pReleaseDC.Call(hwnd, hdc) }

func setLayeredAlpha(hwnd uintptr, alpha uint8) {
	pSetLayeredWindowAttributes.Call(hwnd, 0, uintptr(alpha), lwaAlpha)
}

func setWindowRgn(hwnd, rgn uintptr) { pSetWindowRgn.Call(hwnd, rgn, 1) }

func setForegroundWindow(hwnd uintptr) { pSetForegroundWindow.Call(hwnd) }
func setFocus(hwnd uintptr)            { pSetFocus.Call(hwnd) }
func setCapture(hwnd uintptr)          { pSetCapture.Call(hwnd) }
func releaseCapture()                  { pReleaseCapture.Call() }

func messageBox(hwnd uintptr, text, title string, flags uint32) int {
	r, _, _ := pMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(utf16(text))), uintptr(unsafe.Pointer(utf16(title))), uintptr(flags))
	return int(r)
}

func windowDPI(hwnd uintptr) int {
	if available(pGetDpiForWindow) {
		if r, _, _ := pGetDpiForWindow.Call(hwnd); r != 0 {
			return int(r)
		}
	}
	hdc := getDC(0)
	defer releaseDC(0, hdc)
	r, _, _ := pGetDeviceCaps.Call(hdc, logPixelsX)
	if r == 0 {
		return 96
	}
	return int(r)
}

func enableDPIAwareness() {
	if available(pSetProcessDpiAwarenessContext) {
		if r, _, _ := pSetProcessDpiAwarenessContext.Call(dpiContextPMv2); r != 0 {
			return
		}
	}
	if available(pSetProcessDPIAware) {
		pSetProcessDPIAware.Call()
	}
}

// adjustWindowRect grows a client rectangle to the full window size.
func adjustWindowRect(rc *RECT, style, exStyle uint32, dpi int) {
	if available(pAdjustWindowRectExForDpi) {
		pAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(rc)), uintptr(style), 0, uintptr(exStyle), uintptr(dpi))
		return
	}
	pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(rc)), uintptr(style), 0, uintptr(exStyle))
}

func excludeFromCapture(hwnd uintptr) {
	if available(pSetWindowDisplayAffinity) {
		pSetWindowDisplayAffinity.Call(hwnd, wdaExcludeFromCapture)
	}
}

func monitorWorkArea(pt POINT) RECT {
	packed := uintptr(uint32(pt.X)) | uintptr(uint32(pt.Y))<<32
	hmon, _, _ := pMonitorFromPoint.Call(packed, monitorDefaultToNear)
	mi := MONITORINFO{CbSize: uint32(unsafe.Sizeof(MONITORINFO{}))}
	pGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi)))
	return mi.RcWork
}

func virtualScreen() RECT {
	x := getSystemMetrics(smXVirtualScreen)
	y := getSystemMetrics(smYVirtualScreen)
	return RECT{x, y, x + getSystemMetrics(smCxVirtualScreen), y + getSystemMetrics(smCyVirtualScreen)}
}

func invalidateRect(hwnd uintptr, rc RECT) {
	pInvalidateRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)), 0)
}

// redrawAll repaints a window, its frame and all of its children.
func redrawAll(hwnd uintptr) {
	pRedrawWindow.Call(hwnd, 0, 0, rdwInvalidate|rdwErase|rdwAllChildren|rdwFrame)
}

// trackMouseLeave asks for a WM_MOUSELEAVE when the mouse leaves hwnd.
func trackMouseLeave(hwnd uintptr) {
	t := TRACKMOUSEEVENT{DwFlags: tmeLeave, HwndTrack: hwnd}
	t.CbSize = uint32(unsafe.Sizeof(t))
	pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&t)))
}

func getFocus() uintptr {
	r, _, _ := pGetFocus.Call()
	return r
}

// getAsyncKeyState returns the state of a key right now; the 0x8000 bit
// means it's held down.
func getAsyncKeyState(vk uint32) uint16 {
	r, _, _ := pGetAsyncKeyState.Call(uintptr(vk))
	return uint16(r)
}

func mapVirtualKey(code, mapType uint32) uint32 {
	r, _, _ := pMapVirtualKeyW.Call(uintptr(code), uintptr(mapType))
	return uint32(r)
}

func isWindowEnabled(hwnd uintptr) bool {
	r, _, _ := pIsWindowEnabled.Call(hwnd)
	return r != 0
}

// loadIconSized loads an icon resource at a given pixel size, picking the
// closest image in the icon group.
func loadIconSized(inst uintptr, name string, size int32) uintptr {
	r, _, _ := pLoadImageW.Call(inst, uintptr(unsafe.Pointer(utf16(name))), imageIcon, uintptr(size), uintptr(size), 0)
	return r
}

func drawIcon(hdc uintptr, x, y int32, icon uintptr, size int32) {
	pDrawIconEx.Call(hdc, uintptr(x), uintptr(y), icon, uintptr(size), uintptr(size), 0, 0, diNormal)
}

func destroyIcon(icon uintptr) { pDestroyIcon.Call(icon) }

// systemUsesDarkMode reports whether Windows is set to dark mode for apps.
func systemUsesDarkMode() bool {
	var v, n uint32 = 1, 4
	r, _, _ := pRegGetValueW.Call(hkeyCurrentUser,
		uintptr(unsafe.Pointer(utf16(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`))),
		uintptr(unsafe.Pointer(utf16("AppsUseLightTheme"))), rrfRtRegDword, 0,
		uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&n)))
	return r == 0 && v == 0
}

// styleTitleBar colors the window's title bar to match the app. The color
// attributes only exist on Windows 11; older versions ignore them.
func styleTitleBar(hwnd uintptr, dark bool, caption, text, border uint32) {
	if !available(pDwmSetWindowAttribute) {
		return
	}
	set := func(attr uintptr, v uint32) uintptr {
		r, _, _ := pDwmSetWindowAttribute.Call(hwnd, attr, uintptr(unsafe.Pointer(&v)), 4)
		return r
	}
	on := uint32(0)
	if dark {
		on = 1
	}
	if set(dwmwaDarkMode, on) != 0 {
		set(dwmwaDarkModeOld, on)
	}
	set(dwmwaCaptionColor, caption)
	set(dwmwaTextColor, text)
	set(dwmwaBorderColor, border)
}

// ---- gdi32 ----

func createCompatibleDC(hdc uintptr) uintptr {
	r, _, _ := pCreateCompatibleDC.Call(hdc)
	return r
}
func createCompatibleBitmap(hdc uintptr, w, h int32) uintptr {
	r, _, _ := pCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
	return r
}
func selectObject(hdc, obj uintptr) uintptr {
	r, _, _ := pSelectObject.Call(hdc, obj)
	return r
}
func deleteObject(obj uintptr) { pDeleteObject.Call(obj) }
func deleteDC(hdc uintptr)     { pDeleteDC.Call(hdc) }

func bitBlt(dst uintptr, x, y, w, h int32, src uintptr, sx, sy int32) {
	pBitBlt.Call(dst, uintptr(x), uintptr(y), uintptr(w), uintptr(h), src, uintptr(sx), uintptr(sy), srcCopy)
}

func stretchBlt(dst uintptr, x, y, w, h int32, src uintptr, sx, sy, sw, sh int32) {
	pSetStretchBltMode.Call(dst, colorOnColor)
	pStretchBlt.Call(dst, uintptr(x), uintptr(y), uintptr(w), uintptr(h), src, uintptr(sx), uintptr(sy), uintptr(sw), uintptr(sh), srcCopy)
}

func createSolidBrush(color uint32) uintptr {
	r, _, _ := pCreateSolidBrush.Call(uintptr(color))
	return r
}

func createPen(width int32, color uint32) uintptr {
	r, _, _ := pCreatePen.Call(psSolid, uintptr(width), uintptr(color))
	return r
}

func createFont(height int32, weight int32, face string) uintptr {
	r, _, _ := pCreateFontW.Call(uintptr(height), 0, 0, 0, uintptr(weight), 0, 0, 0,
		1 /*DEFAULT_CHARSET*/, 0, 0, 5 /*CLEARTYPE_QUALITY*/, 0, uintptr(unsafe.Pointer(utf16(face))))
	return r
}

func setTextColor(hdc uintptr, c uint32) { pSetTextColor.Call(hdc, uintptr(c)) }
func setBkMode(hdc uintptr, mode int)    { pSetBkMode.Call(hdc, uintptr(mode)) }
func setBkColor(hdc uintptr, c uint32)   { pSetBkColor.Call(hdc, uintptr(c)) }

func createEllipticRgn(l, t, r, b int32) uintptr {
	h, _, _ := pCreateEllipticRgn.Call(uintptr(l), uintptr(t), uintptr(r), uintptr(b))
	return h
}
func createRectRgn(l, t, r, b int32) uintptr {
	h, _, _ := pCreateRectRgn.Call(uintptr(l), uintptr(t), uintptr(r), uintptr(b))
	return h
}
func combineRgn(dst, a, b uintptr, mode int) { pCombineRgn.Call(dst, a, b, uintptr(mode)) }

func fillRect(hdc uintptr, rc RECT, color uint32) {
	br := createSolidBrush(color)
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), br)
	deleteObject(br)
}

func frameRect(hdc uintptr, rc RECT, color uint32) {
	br := createSolidBrush(color)
	pFrameRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), br)
	deleteObject(br)
}

func roundRect(hdc uintptr, rc RECT, radius int32, fill, border uint32) {
	br := createSolidBrush(fill)
	pen := createPen(1, border)
	ob := selectObject(hdc, br)
	op := selectObject(hdc, pen)
	pRoundRect.Call(hdc, uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right), uintptr(rc.Bottom), uintptr(radius), uintptr(radius))
	selectObject(hdc, ob)
	selectObject(hdc, op)
	deleteObject(br)
	deleteObject(pen)
}

func drawText(hdc uintptr, s string, rc RECT, flags uint32) {
	p, _ := syscall.UTF16FromString(s)
	pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)-1), uintptr(unsafe.Pointer(&rc)), uintptr(flags))
}

// textExtent measures s in the font selected into hdc.
func textExtent(hdc uintptr, s string) (w, h int32) {
	p, _ := syscall.UTF16FromString(s)
	var sz struct{ Cx, Cy int32 }
	pGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)-1), uintptr(unsafe.Pointer(&sz)))
	return sz.Cx, sz.Cy
}

func setTextCharacterExtra(hdc uintptr, extra int32) {
	pSetTextCharacterExtra.Call(hdc, uintptr(extra))
}

// fontExists reports whether Windows has the named font, rather than
// quietly substituting another one.
func fontExists(face string) bool {
	hdc := getDC(0)
	defer releaseDC(0, hdc)
	f := createFont(-12, fwNormal, face)
	defer deleteObject(f)
	old := selectObject(hdc, f)
	defer selectObject(hdc, old)
	buf := make([]uint16, 64)
	pGetTextFaceW.Call(hdc, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	return syscall.UTF16ToString(buf) == face
}

// ---- gdiplus ----
// GDI+ draws the anti-aliased shapes (rounded corners, circles). Its flat API
// takes float32 arguments, which on amd64 are passed as their raw bits: Go's
// syscall layer copies the first four arguments into the float registers
// too, and the rest go on the stack where the bits are all that matter.

var gdiplusOK bool

func startGdiplus() {
	if !available(pGdiplusStartup) {
		return
	}
	var token uintptr
	in := gdiplusStartupInput{Version: 1}
	r, _, _ := pGdiplusStartup.Call(uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&in)), 0)
	gdiplusOK = r == 0
}

func f32(v float32) uintptr { return uintptr(math.Float32bits(v)) }

// argb turns a COLORREF into an opaque GDI+ color.
func argb(c uint32) uintptr {
	return uintptr(0xFF000000 | (c&0xFF)<<16 | c&0xFF00 | (c>>16)&0xFF)
}

func gdipGraphics(hdc uintptr) uintptr {
	var g uintptr
	pGdipCreateFromHDC.Call(hdc, uintptr(unsafe.Pointer(&g)))
	if g != 0 {
		pGdipSetSmoothingMode.Call(g, gpSmoothAntiAlias)
		pGdipSetPixelOffsetMode.Call(g, gpPixelOffsetHalf)
	}
	return g
}

func gdipBrush(c uint32) uintptr {
	var b uintptr
	pGdipCreateSolidFill.Call(argb(c), uintptr(unsafe.Pointer(&b)))
	return b
}

func gdipPen(c uint32, width float32) uintptr {
	var p uintptr
	pGdipCreatePen1.Call(argb(c), f32(width), 0, uintptr(unsafe.Pointer(&p)))
	return p
}

// gdipRoundPath builds a rounded rectangle path; the caller deletes it.
func gdipRoundPath(x, y, w, h, r float32) uintptr {
	var path uintptr
	pGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&path)))
	d := 2 * r
	arc := func(ax, ay, start float32) {
		pGdipAddPathArc.Call(path, f32(ax), f32(ay), f32(d), f32(d), f32(start), f32(90))
	}
	arc(x, y, 180)
	arc(x+w-d, y, 270)
	arc(x+w-d, y+h-d, 0)
	arc(x, y+h-d, 90)
	pGdipClosePathFigure.Call(path)
	return path
}

// ---- kernel32 / winmm ----

func moduleHandle() uintptr {
	r, _, _ := pGetModuleHandleW.Call(0)
	return r
}

func raiseThreadPriority() {
	h, _, _ := pGetCurrentThread.Call()
	pSetThreadPriority.Call(h, threadPriorityHighest)
}

func timeBeginPeriod(ms uint32) { pTimeBeginPeriod.Call(uintptr(ms)) }
func timeEndPeriod(ms uint32)   { pTimeEndPeriod.Call(uintptr(ms)) }
