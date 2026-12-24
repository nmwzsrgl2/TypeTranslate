package winui

import (
	"runtime"
	"syscall"
	"unsafe"
)

// ---------------------------------------------------------------------------
// DLLs and procedures
// ---------------------------------------------------------------------------

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	pRegisterClassExW           = user32.NewProc("RegisterClassExW")
	pCreateWindowExW            = user32.NewProc("CreateWindowExW")
	pDefWindowProcW             = user32.NewProc("DefWindowProcW")
	pShowWindow                 = user32.NewProc("ShowWindow")
	pUpdateWindow               = user32.NewProc("UpdateWindow")
	pDestroyWindow              = user32.NewProc("DestroyWindow")
	pPostQuitMessage            = user32.NewProc("PostQuitMessage")
	pGetMessageW                = user32.NewProc("GetMessageW")
	pPeekMessageW               = user32.NewProc("PeekMessageW")
	pTranslateMessage           = user32.NewProc("TranslateMessage")
	pDispatchMessageW           = user32.NewProc("DispatchMessageW")
	pIsDialogMessageW           = user32.NewProc("IsDialogMessageW")
	pPostMessageW               = user32.NewProc("PostMessageW")
	pSendMessageW               = user32.NewProc("SendMessageW")
	pSendMessageTimeoutW        = user32.NewProc("SendMessageTimeoutW")
	pRegisterHotKey             = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey           = user32.NewProc("UnregisterHotKey")
	pSetForegroundWindow        = user32.NewProc("SetForegroundWindow")
	pSwitchToThisWindow         = user32.NewProc("SwitchToThisWindow")
	pBringWindowToTop           = user32.NewProc("BringWindowToTop")
	pGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	pGetWindowThreadProcessId   = user32.NewProc("GetWindowThreadProcessId")
	pAttachThreadInput          = user32.NewProc("AttachThreadInput")
	pGetCursorPos               = user32.NewProc("GetCursorPos")
	pClientToScreen             = user32.NewProc("ClientToScreen")
	pGetGUIThreadInfo           = user32.NewProc("GetGUIThreadInfo")
	pSetFocus                   = user32.NewProc("SetFocus")
	pGetFocus                   = user32.NewProc("GetFocus")
	pCreatePopupMenu            = user32.NewProc("CreatePopupMenu")
	pAppendMenuW                = user32.NewProc("AppendMenuW")
	pSetMenuDefaultItem         = user32.NewProc("SetMenuDefaultItem")
	pTrackPopupMenuEx           = user32.NewProc("TrackPopupMenuEx")
	pDestroyMenu                = user32.NewProc("DestroyMenu")
	pSetWindowLongPtrW          = user32.NewProc("SetWindowLongPtrW")
	pGetWindowLongPtrW          = user32.NewProc("GetWindowLongPtrW")
	pCallWindowProcW            = user32.NewProc("CallWindowProcW")
	pLoadCursorW                = user32.NewProc("LoadCursorW")
	pGetSystemMetrics           = user32.NewProc("GetSystemMetrics")
	pSystemParametersInfoW      = user32.NewProc("SystemParametersInfoW")
	pMonitorFromPoint           = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW            = user32.NewProc("GetMonitorInfoW")
	pGetWindowRect              = user32.NewProc("GetWindowRect")
	pRegisterWindowMessageW     = user32.NewProc("RegisterWindowMessageW")
	pIsWindow                   = user32.NewProc("IsWindow")
	pIsWindowVisible            = user32.NewProc("IsWindowVisible")
	pSetWindowTextW             = user32.NewProc("SetWindowTextW")
	pGetWindowTextW             = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW       = user32.NewProc("GetWindowTextLengthW")
	pEnableWindow               = user32.NewProc("EnableWindow")
	pSetWindowPos               = user32.NewProc("SetWindowPos")
	pMoveWindow                 = user32.NewProc("MoveWindow")
	pBeginPaint                 = user32.NewProc("BeginPaint")
	pEndPaint                   = user32.NewProc("EndPaint")
	pGetClientRect              = user32.NewProc("GetClientRect")
	pCreateSolidBrush           = gdi32.NewProc("CreateSolidBrush")
	pDeleteObject               = gdi32.NewProc("DeleteObject")
	pGetSysColor                = user32.NewProc("GetSysColor")
	pSendInput                  = user32.NewProc("SendInput")
	pOpenClipboard              = user32.NewProc("OpenClipboard")
	pCloseClipboard             = user32.NewProc("CloseClipboard")
	pEmptyClipboard             = user32.NewProc("EmptyClipboard")
	pGetClipboardData           = user32.NewProc("GetClipboardData")
	pSetClipboardData           = user32.NewProc("SetClipboardData")
	pGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	pMessageBoxW                = user32.NewProc("MessageBoxW")
	pGetKeyState                = user32.NewProc("GetKeyState")
	pGetAsyncKeyState           = user32.NewProc("GetAsyncKeyState")
	pAdjustWindowRectEx         = user32.NewProc("AdjustWindowRectEx")
	pSetProcessDPIAware         = user32.NewProc("SetProcessDPIAware")
	pSetProcessDpiAwarenessCtx  = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForSystem            = user32.NewProc("GetDpiForSystem")
	pGetDpiForWindow            = user32.NewProc("GetDpiForWindow")
	pSetTimer                   = user32.NewProc("SetTimer")
	pKillTimer                  = user32.NewProc("KillTimer")
	pIsChild                    = user32.NewProc("IsChild")
	pFillRect                   = user32.NewProc("FillRect")
	pFrameRect                  = user32.NewProc("FrameRect")
	pFindWindowW                = user32.NewProc("FindWindowW")
	pInvalidateRect             = user32.NewProc("InvalidateRect")
	pSetBkMode                  = gdi32.NewProc("SetBkMode")
	pSetTextColor               = gdi32.NewProc("SetTextColor")

	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	pGetCurrentThread = kernel32.NewProc("GetCurrentThreadId")
	pGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	pGlobalLock       = kernel32.NewProc("GlobalLock")
	pGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	pGlobalFree       = kernel32.NewProc("GlobalFree")
	pGlobalSize       = kernel32.NewProc("GlobalSize")
	pCreateMutexW     = kernel32.NewProc("CreateMutexW")
	pCloseHandle      = kernel32.NewProc("CloseHandle")

	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	pRegCreateKeyExW = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	pRegOpenKeyExW   = advapi32.NewProc("RegOpenKeyExW")
	pRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
	pRegCloseKey     = advapi32.NewProc("RegCloseKey")

	pDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
)

// ---------------------------------------------------------------------------
// Win32 types
// ---------------------------------------------------------------------------

type (
	HWND      uintptr
	HINSTANCE uintptr
	HICON     uintptr
	HBRUSH    uintptr
	HFONT     uintptr
	HMENU     uintptr
	HCURSOR   uintptr
	HGLOBAL   uintptr
	HANDLE    uintptr
	HKEY      uintptr
	HDC       uintptr
	ATOM      uint16
)

type POINT struct{ X, Y int32 }

type RECT struct{ Left, Top, Right, Bottom int32 }

// CREATESTRUCT is only used to read lpCreateParams (the first field), which
// WM_NCCREATE passes in lParam.
type CREATESTRUCT struct {
	LpCreateParams unsafe.Pointer
}

type MSG struct {
	Hwnd     HWND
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
	HInstance     HINSTANCE
	HIcon         HICON
	HCursor       HCURSOR
	HbrBackground HBRUSH
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       HICON
}

type GUITHREADINFO struct {
	CbSize        uint32
	Flags         uint32
	HwndActive    HWND
	HwndFocus     HWND
	HwndCapture   HWND
	HwndMenuOwner HWND
	HwndMoveSize  HWND
	HwndCaret     HWND
	RcCaret       RECT
}

type NOTIFYICONDATAW struct {
	CbSize           uint32
	HWnd             HWND
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            HICON
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     HICON
}

type KEYBDINPUT struct {
	Vk        uint16
	Scan      uint16
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

// INPUT is the 64-bit form of the Win32 INPUT structure for keyboard events.
type INPUT struct {
	Type uint32
	_    uint32
	Ki   KEYBDINPUT
	_    [8]byte
}

type MONITORINFO struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
}

type PAINTSTRUCT struct {
	Hdc         HDC
	FErase      int32
	RcPaint     RECT
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

// ---------------------------------------------------------------------------
// Constants
// ---------------------------------------------------------------------------

const (
	GWLP_WNDPROC  = ^uintptr(3)  // -4
	GWLP_USERDATA = ^uintptr(20) // -21

	WM_NULL           = 0x0000
	WM_CREATE         = 0x0001
	WM_DESTROY        = 0x0002
	WM_SIZE           = 0x0005
	WM_ACTIVATE       = 0x0006
	WM_SETFOCUS       = 0x0007
	WM_PAINT          = 0x000F
	WM_CLOSE          = 0x0010
	WM_QUIT           = 0x0012
	WM_ERASEBKGND     = 0x0014
	WM_SHOWWINDOW     = 0x0018
	WM_SETFONT        = 0x0030
	WM_GETDLGCODE     = 0x0087
	WM_CONTEXTMENU    = 0x007B
	WM_SETCURSOR      = 0x0020
	WM_MOUSEMOVE      = 0x0200
	WM_LBUTTONDOWN    = 0x0201
	WM_LBUTTONUP      = 0x0202
	WM_LBUTTONDBLCLK  = 0x0203
	WM_MOUSEWHEEL     = 0x020A
	WM_MOUSELEAVE     = 0x02A3
	WM_NCLBUTTONDOWN  = 0x00A1
	WM_RBUTTONUP      = 0x0205
	WM_NCCREATE       = 0x0081
	WM_NCDESTROY      = 0x0082
	WM_SETICON        = 0x0080
	WM_KEYDOWN        = 0x0100
	WM_KEYUP          = 0x0101
	WM_CHAR           = 0x0102
	WM_SYSKEYDOWN     = 0x0104
	WM_SYSKEYUP       = 0x0105
	WM_COMMAND        = 0x0111
	WM_SYSCOMMAND     = 0x0112
	WM_TIMER          = 0x0113
	WM_CTLCOLOREDIT   = 0x0133
	WM_CTLCOLORSTATIC = 0x0138
	WM_HOTKEY         = 0x0312
	WM_USER           = 0x0400
	WM_APP            = 0x8000
	WM_SETTEXT        = 0x000C
	WM_GETTEXT        = 0x000D
	WM_GETTEXTLENGTH  = 0x000E

	WM_CUT   = 0x0300
	WM_COPY  = 0x0301
	WM_PASTE = 0x0302
	WM_CLEAR = 0x0303
	WM_UNDO  = 0x0304

	EM_SETSEL          = 0x00B1
	EM_REPLACESEL      = 0x00C2
	EM_SETLIMITTEXT    = 0x00C5
	EM_SETPASSWORDCHAR = 0x00CC

	BM_SETCHECK = 0x00F1
	BM_GETCHECK = 0x00F0
	BM_CLICK    = 0x00F5

	WS_OVERLAPPED    = 0x00000000
	WS_POPUP         = 0x80000000
	WS_CHILD         = 0x40000000
	WS_VISIBLE       = 0x10000000
	WS_CAPTION       = 0x00C00000
	WS_SYSMENU       = 0x00080000
	WS_MINIMIZEBOX   = 0x00020000
	WS_TABSTOP       = 0x00010000
	WS_BORDER        = 0x00800000
	WS_EX_TOPMOST    = 0x00000008
	WS_EX_LAYERED    = 0x00080000
	WS_EX_TOOLWINDOW = 0x00000080
	WS_EX_APPWINDOW  = 0x00040000
	WS_EX_CLIENTEDGE = 0x00000200
	CS_DROPSHADOW    = 0x00020000
	CS_HREDRAW       = 0x0002
	CS_VREDRAW       = 0x0001

	ES_LEFT        = 0x0000
	ES_CENTER      = 0x0001
	ES_AUTOHSCROLL = 0x0080
	ES_PASSWORD    = 0x0020

	SS_LEFT       = 0x0000
	SS_CENTER     = 0x0001
	SS_ETCHEDHORZ = 0x0010

	BS_PUSHBUTTON    = 0x00000000
	BS_DEFPUSHBUTTON = 0x00000001
	BS_AUTOCHECKBOX  = 0x00000003
	BS_LEFT          = 0x00000100

	COLOR_WINDOW     = 5
	COLOR_WINDOWTEXT = 8
	COLOR_BTNFACE    = 15
	COLOR_GRAYTEXT   = 17

	SW_HIDE       = 0
	SW_SHOWNORMAL = 1
	SW_SHOW       = 5
	SW_SHOWNA     = 8
	SW_RESTORE    = 9

	SWP_NOSIZE     = 0x0001
	SWP_NOMOVE     = 0x0002
	SWP_NOZORDER   = 0x0004
	SWP_NOACTIVATE = 0x0010
	SWP_SHOWWINDOW = 0x0040

	HWND_TOPMOST = HWND(^uintptr(0))

	WA_INACTIVE    = 0
	WA_ACTIVE      = 1
	WA_CLICKACTIVE = 2

	VK_RETURN   = 0x0D
	VK_ESCAPE   = 0x1B
	VK_TAB      = 0x09
	VK_SHIFT    = 0x10
	VK_CONTROL  = 0x11
	VK_MENU     = 0x12
	VK_LWIN     = 0x5B
	VK_RWIN     = 0x5C
	VK_LSHIFT   = 0xA0
	VK_RSHIFT   = 0xA1
	VK_LCONTROL = 0xA2
	VK_RCONTROL = 0xA3
	VK_LMENU    = 0xA4
	VK_RMENU    = 0xA5

	MOD_ALT      = 0x0001
	MOD_CONTROL  = 0x0002
	MOD_SHIFT    = 0x0004
	MOD_WIN      = 0x0008
	MOD_NOREPEAT = 0x4000

	INPUT_KEYBOARD    = 1
	KEYEVENTF_KEYUP   = 0x0002
	KEYEVENTF_UNICODE = 0x0004

	CF_UNICODETEXT = 13
	GMEM_MOVEABLE  = 0x0002

	MF_STRING       = 0x0000
	MF_CHECKED      = 0x0008
	MF_SEPARATOR    = 0x0800
	TPM_RIGHTBUTTON = 0x0002
	TPM_LEFTALIGN   = 0x0000
	TPM_RETURNCMD   = 0x0100
	TPM_NONOTIFY    = 0x0080

	NIM_ADD      = 0
	NIM_MODIFY   = 1
	NIM_DELETE   = 2
	NIF_MESSAGE  = 0x01
	NIF_ICON     = 0x02
	NIF_TIP      = 0x04
	NIF_INFO     = 0x10
	NIIF_INFO    = 0x01
	NIIF_WARNING = 0x02
	NIIF_ERROR   = 0x03

	MB_OK              = 0x00000000
	MB_ICONINFORMATION = 0x00000040
	MB_ICONWARNING     = 0x00000030
	MB_ICONERROR       = 0x00000010
	MB_SETFOREGROUND   = 0x00010000

	MONITOR_DEFAULTTONEAREST = 2
	SPI_GETWORKAREA          = 0x0030

	DWMWA_WINDOW_CORNER_PREFERENCE = 33
	DWMWCP_ROUND                   = 2

	IDOK     = 1
	IDCANCEL = 2

	HC_ACTION = 0
)

// ---------------------------------------------------------------------------
// Small helpers
// ---------------------------------------------------------------------------

func hinstance() HINSTANCE {
	r, _, _ := pGetModuleHandleW.Call(0)
	return HINSTANCE(r)
}

func loWord(v uintptr) uint16 { return uint16(v & 0xFFFF) }
func hiWord(v uintptr) uint16 { return uint16((v >> 16) & 0xFFFF) }

func makeLParam(x, y int) uintptr {
	return uintptr(uint32(uint16(x)) | uint32(uint16(y))<<16)
}

func int16FromLParam(v uintptr) int16 { return int16(uint16(v & 0xFFFF)) }

func rgb(r, g, b byte) uint32 {
	return uint32(r) | uint32(g)<<8 | uint32(b)<<16
}

func lowContrastColor(c uint32) bool { return c == 0 }

// ---------------------------------------------------------------------------
// Thin wrappers (with KeepAlive where pointers are passed)
// ---------------------------------------------------------------------------

func registerClassEx(wc *WNDCLASSEXW) ATOM {
	wc.CbSize = uint32(unsafe.Sizeof(*wc))
	r, _, _ := pRegisterClassExW.Call(uintptr(unsafe.Pointer(wc)))
	runtime.KeepAlive(wc)
	return ATOM(r)
}

func createWindowEx(exStyle uint32, class, title string, style uint32, x, y, w, h int, parent HWND, menu uintptr, inst HINSTANCE, param unsafe.Pointer) HWND {
	cp, _ := syscall.UTF16PtrFromString(class)
	tp, _ := syscall.UTF16PtrFromString(title)
	r, _, _ := pCreateWindowExW.Call(
		uintptr(exStyle), uintptr(unsafe.Pointer(cp)), uintptr(unsafe.Pointer(tp)),
		uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(parent), menu, uintptr(inst), uintptr(param),
	)
	runtime.KeepAlive(cp)
	runtime.KeepAlive(tp)
	return HWND(r)
}

func defWindowProc(hwnd HWND, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := pDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wp, lp)
	return r
}

func callWindowProc(old uintptr, hwnd HWND, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := pCallWindowProcW.Call(old, uintptr(hwnd), uintptr(msg), wp, lp)
	return r
}

func sendMessage(hwnd HWND, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := pSendMessageW.Call(uintptr(hwnd), uintptr(msg), wp, lp)
	return r
}

func postMessage(hwnd HWND, msg uint32, wp, lp uintptr) bool {
	r, _, _ := pPostMessageW.Call(uintptr(hwnd), uintptr(msg), wp, lp)
	return r != 0
}

func showWindow(hwnd HWND, cmd int) bool {
	r, _, _ := pShowWindow.Call(uintptr(hwnd), uintptr(cmd))
	return r != 0
}

func updateWindow(hwnd HWND) {
	pUpdateWindow.Call(uintptr(hwnd))
}

func destroyWindow(hwnd HWND) {
	if hwnd != 0 {
		pDestroyWindow.Call(uintptr(hwnd))
	}
}

func postQuitMessage(code int) { pPostQuitMessage.Call(uintptr(code)) }

func isWindow(hwnd HWND) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := pIsWindow.Call(uintptr(hwnd))
	return r != 0
}

func isWindowVisible(hwnd HWND) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := pIsWindowVisible.Call(uintptr(hwnd))
	return r != 0
}

func setWindowText(hwnd HWND, s string) {
	p, _ := syscall.UTF16PtrFromString(s)
	pSetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}

func getWindowText(hwnd HWND) string {
	n, _, _ := pGetWindowTextLengthW.Call(uintptr(hwnd))
	n++
	if n <= 1 {
		return ""
	}
	buf := make([]uint16, n+1)
	r, _, _ := pGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	runtime.KeepAlive(buf)
	return syscall.UTF16ToString(buf[:r])
}

func enableWindow(hwnd HWND, enable bool) {
	var v uintptr
	if enable {
		v = 1
	}
	pEnableWindow.Call(uintptr(hwnd), v)
}

func setWindowPos(hwnd, after HWND, x, y, cx, cy int, flags uint32) {
	pSetWindowPos.Call(uintptr(hwnd), uintptr(after), uintptr(x), uintptr(y), uintptr(cx), uintptr(cy), uintptr(flags))
}

func moveWindow(hwnd HWND, x, y, w, h int, repaint bool) {
	v := uintptr(0)
	if repaint {
		v = 1
	}
	pMoveWindow.Call(uintptr(hwnd), uintptr(x), uintptr(y), uintptr(w), uintptr(h), v)
}

func setWindowLongPtr(hwnd HWND, index uintptr, value uintptr) uintptr {
	r, _, _ := pSetWindowLongPtrW.Call(uintptr(hwnd), index, value)
	return r
}

func getWindowLongPtr(hwnd HWND, index uintptr) uintptr {
	r, _, _ := pGetWindowLongPtrW.Call(uintptr(hwnd), index)
	return r
}

func setFocus(hwnd HWND) HWND {
	r, _, _ := pSetFocus.Call(uintptr(hwnd))
	return HWND(r)
}

func getFocus() HWND {
	r, _, _ := pGetFocus.Call()
	return HWND(r)
}

func getForegroundWindow() HWND {
	r, _, _ := pGetForegroundWindow.Call()
	return HWND(r)
}

func setForegroundWindow(hwnd HWND) bool {
	r, _, _ := pSetForegroundWindow.Call(uintptr(hwnd))
	return r != 0
}

func getWindowThreadProcessID(hwnd HWND) (uint32, uint32) {
	var pid uint32
	r, _, _ := pGetWindowThreadProcessId.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&pid)))
	runtime.KeepAlive(&pid)
	return uint32(r), pid
}

func attachThreadInput(attach, attachTo uint32, on bool) bool {
	v := uintptr(0)
	if on {
		v = 1
	}
	r, _, _ := pAttachThreadInput.Call(uintptr(attach), uintptr(attachTo), v)
	return r != 0
}

func getCurrentThreadID() uint32 {
	r, _, _ := pGetCurrentThread.Call()
	return uint32(r)
}

func getCursorPos() POINT {
	var pt POINT
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	runtime.KeepAlive(&pt)
	return pt
}

func clientToScreen(hwnd HWND, pt *POINT) bool {
	r, _, _ := pClientToScreen.Call(uintptr(hwnd), uintptr(unsafe.Pointer(pt)))
	runtime.KeepAlive(pt)
	return r != 0
}

func getWindowRect(hwnd HWND) RECT {
	var rc RECT
	pGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	runtime.KeepAlive(&rc)
	return rc
}

func getClientRect(hwnd HWND) RECT {
	var rc RECT
	pGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	runtime.KeepAlive(&rc)
	return rc
}

func getGUIThreadInfo(tid uint32) (GUITHREADINFO, bool) {
	var g GUITHREADINFO
	g.CbSize = uint32(unsafe.Sizeof(g))
	r, _, _ := pGetGUIThreadInfo.Call(uintptr(tid), uintptr(unsafe.Pointer(&g)))
	runtime.KeepAlive(&g)
	return g, r != 0
}

func getMonitorWorkArea(pt POINT) RECT {
	hmon, _, _ := pMonitorFromPoint.Call(uintptr(uint32(pt.X))|uintptr(uint32(pt.Y))<<32, MONITOR_DEFAULTTONEAREST)
	var mi MONITORINFO
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	if hmon != 0 {
		r, _, _ := pGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi)))
		runtime.KeepAlive(&mi)
		if r != 0 {
			return mi.RcWork
		}
	}
	var rc RECT
	pSystemParametersInfoW.Call(SPI_GETWORKAREA, 0, uintptr(unsafe.Pointer(&rc)), 0)
	runtime.KeepAlive(&rc)
	return rc
}

func registerWindowMessage(name string) uint32 {
	p, _ := syscall.UTF16PtrFromString(name)
	r, _, _ := pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	return uint32(r)
}

func registerHotKey(hwnd HWND, id int, mods uint32, vk uint32) bool {
	r, _, _ := pRegisterHotKey.Call(uintptr(hwnd), uintptr(id), uintptr(mods), uintptr(vk))
	return r != 0
}

func unregisterHotKey(hwnd HWND, id int) bool {
	r, _, _ := pUnregisterHotKey.Call(uintptr(hwnd), uintptr(id))
	return r != 0
}

func createPopupMenu() HMENU {
	r, _, _ := pCreatePopupMenu.Call()
	return HMENU(r)
}

func appendMenu(menu HMENU, flags uint32, id uintptr, text string) {
	var p *uint16
	if text != "" {
		p, _ = syscall.UTF16PtrFromString(text)
	}
	pAppendMenuW.Call(uintptr(menu), uintptr(flags), id, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}

func trackPopupMenu(menu HMENU, flags uint32, x, y int, hwnd HWND) int {
	r, _, _ := pTrackPopupMenuEx.Call(uintptr(menu), uintptr(flags), uintptr(x), uintptr(y), uintptr(hwnd), 0)
	return int(r)
}

func destroyMenu(menu HMENU) {
	if menu != 0 {
		pDestroyMenu.Call(uintptr(menu))
	}
}

func messageBox(owner HWND, text, caption string, flags uint32) int {
	tp, _ := syscall.UTF16PtrFromString(text)
	cp, _ := syscall.UTF16PtrFromString(caption)
	r, _, _ := pMessageBoxW.Call(uintptr(owner), uintptr(unsafe.Pointer(tp)), uintptr(unsafe.Pointer(cp)), uintptr(flags))
	runtime.KeepAlive(tp)
	runtime.KeepAlive(cp)
	return int(r)
}

func createSolidBrush(color uint32) HBRUSH {
	r, _, _ := pCreateSolidBrush.Call(uintptr(color))
	return HBRUSH(r)
}

func deleteObject(h HANDLE) {
	if h != 0 {
		pDeleteObject.Call(uintptr(h))
	}
}

func sysColor(index int) uint32 {
	r, _, _ := pGetSysColor.Call(uintptr(index))
	return uint32(r)
}

func getKeyState(vk int) int16 {
	r, _, _ := pGetKeyState.Call(uintptr(vk))
	return int16(r)
}

// dpiScale is the system DPI scale factor (1.0 at 96 DPI).
var dpiScale = 1.0

func initDPI() {
	// Per-monitor v2 (-4) is available on Windows 10 1703+; fall back gracefully.
	if pSetProcessDpiAwarenessCtx.Find() == nil {
		pSetProcessDpiAwarenessCtx.Call(^uintptr(3)) // (DPI_AWARENESS_CONTEXT)-4
	} else if pSetProcessDPIAware.Find() == nil {
		pSetProcessDPIAware.Call()
	}
	dpi := uintptr(96)
	if pGetDpiForSystem.Find() == nil {
		if r, _, _ := pGetDpiForSystem.Call(); r >= 72 && r <= 480 {
			dpi = r
		}
	}
	dpiScale = float64(dpi) / 96.0
}

// scale converts a 96-DPI logical pixel value to physical pixels.
func scale(v int) int {
	return int(float64(v)*dpiScale + 0.5)
}

func createAppFont(pt float64, bold bool) HFONT {
	// Font height is in logical units; with DPI awareness scaled by dpiScale.
	height := -int(pt*96.0/72.0*dpiScale + 0.5)
	weight := uintptr(400)
	if bold {
		weight = 700
	}
	face, _ := syscall.UTF16PtrFromString("Microsoft YaHei UI")
	r, _, _ := pCreateFontW.Call(
		uintptr(height), 0, 0, 0, weight, 0, 0, 0,
		1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)),
	)
	runtime.KeepAlive(face)
	return HFONT(r)
}

var pCreateFontW = gdi32.NewProc("CreateFontW")

var gdi32 = syscall.NewLazyDLL("gdi32.dll")
