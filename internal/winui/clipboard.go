package winui

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	pIsIconic    = user32.NewProc("IsIconic")
	pOpenProcess = kernel32.NewProc("OpenProcess")
)

// ---------------------------------------------------------------------------
// Simulated keyboard input
// ---------------------------------------------------------------------------

func keyInput(vk uint16, up bool) INPUT {
	var flags uint32
	if up {
		flags = KEYEVENTF_KEYUP
	}
	return INPUT{Type: INPUT_KEYBOARD, Ki: KEYBDINPUT{Vk: vk, Flags: flags}}
}

func sendInputs(inputs []INPUT) uint32 {
	if len(inputs) == 0 {
		return 0
	}
	r, _, _ := pSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(INPUT{}),
	)
	runtime.KeepAlive(inputs)
	return uint32(r)
}

// releaseHotkeyModifiers releases modifier keys and the hotkey key itself, so
// the following synthetic Ctrl+C is not turned into Ctrl+Alt+C by a still-held
// Alt key.
func asyncKeyDown(vk int) bool {
	r, _, _ := pGetAsyncKeyState.Call(uintptr(vk))
	return uint16(r)&0x8000 != 0
}

// waitModifiersReleased waits (briefly) for the user to let go of the hotkey
// modifiers. Releasing Alt matters: while Alt is held, the target window's GUI
// thread sits in system-menu mode and swallows the synthetic Ctrl+C.
func waitModifiersReleased(mods uint32, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		down := false
		if mods&MOD_ALT != 0 && asyncKeyDown(VK_MENU) {
			down = true
		}
		if mods&MOD_CONTROL != 0 && asyncKeyDown(VK_CONTROL) {
			down = true
		}
		if mods&MOD_SHIFT != 0 && asyncKeyDown(VK_SHIFT) {
			down = true
		}
		if mods&MOD_WIN != 0 && (asyncKeyDown(VK_LWIN) || asyncKeyDown(VK_RWIN)) {
			down = true
		}
		if !down {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(4 * time.Millisecond)
	}
}

// waitMenuModeClear waits until the target thread has left menu / move-size
// modal states so synthetic copy/paste reaches the focused control.
func waitMenuModeClear(hwnd HWND, timeout time.Duration) {
	tid, _ := getWindowThreadProcessID(hwnd)
	if tid == 0 {
		return
	}
	deadline := time.Now().Add(timeout)
	const modalMask = 0x0002 | 0x0004 | 0x0008 | 0x0010
	for {
		g, ok := getGUIThreadInfo(tid)
		if !ok || g.Flags&modalMask == 0 {
			return
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(4 * time.Millisecond)
	}
}

func releaseHotkeyModifiers(hotkeyVK uint32) {
	keys := []uint16{
		VK_LMENU, VK_RMENU, VK_LSHIFT, VK_RSHIFT, VK_LCONTROL, VK_RCONTROL, VK_LWIN, VK_RWIN,
	}
	if hotkeyVK != 0 {
		keys = append(keys, uint16(hotkeyVK))
	}
	inputs := make([]INPUT, 0, len(keys))
	for _, k := range keys {
		inputs = append(inputs, keyInput(k, true))
	}
	sendInputs(inputs)
	time.Sleep(25 * time.Millisecond)
}

// sendCtrlKey sends Ctrl+<vk> (e.g. 'C' or 'V'). It returns false when the
// system blocks input injection (for example, the target is elevated).
//
// The key-down and key-up phases are separated by short sleeps on purpose: if
// the whole chord is injected as one batch, the target window can process the
// key-down after the modifier's key-up is already reflected in the async key
// state, so EDIT controls type "c"/"v" instead of copying/pasting.
func sendCtrlKey(vk uint16) bool {
	if sendInputs([]INPUT{keyInput(VK_LCONTROL, false), keyInput(vk, false)}) != 2 {
		sendInputs([]INPUT{keyInput(vk, true), keyInput(VK_LCONTROL, true)})
		return false
	}
	time.Sleep(40 * time.Millisecond)
	sendInputs([]INPUT{keyInput(vk, true), keyInput(VK_LCONTROL, true)})
	time.Sleep(10 * time.Millisecond)
	return true
}

func sendCtrlC() bool { return sendCtrlKey('C') }
func sendCtrlV() bool { return sendCtrlKey('V') }

// ---------------------------------------------------------------------------
// Clipboard
// ---------------------------------------------------------------------------
// pumpPendingMessages dispatches queued messages for the calling thread
// without blocking. Clipboard polling on the UI thread must keep pumping:
// when another window copies text, EmptyClipboard notifies the previous owner
// (which may be our host window) with WM_DESTROYCLIPBOARD, and waiting for
// that notification while not pumping would stall both processes for ~5s.
func pumpPendingMessages() {
	var msg MSG
	for i := 0; i < 100; i++ {
		r, _, _ := pPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1 /* PM_REMOVE */)
		if r == 0 {
			return
		}
		if msg.Message == WM_QUIT {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// pumpFor sleeps for d while keeping the thread's message queue moving.
func pumpFor(d time.Duration) {
	deadline := time.Now().Add(d)
	for {
		pumpPendingMessages()
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return
		}
		if remaining > 2*time.Millisecond {
			remaining = 2 * time.Millisecond
		}
		time.Sleep(remaining)
	}
}

func openClipboard(owner HWND) bool {
	for i := 0; i < 20; i++ {
		if r, _, _ := pOpenClipboard.Call(uintptr(owner)); r != 0 {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

func clipboardSequence() uint32 {
	r, _, _ := pGetClipboardSequenceNumber.Call()
	return uint32(r)
}

// clipboardGetText reads CF_UNICODETEXT. The bool result reports whether text
// was present (an empty string with true means empty text on the clipboard).
func clipboardGetText(owner HWND) (string, bool) {
	if !openClipboard(owner) {
		return "", false
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardData.Call(CF_UNICODETEXT)
	if h == 0 {
		return "", false
	}
	ptr, _, _ := pGlobalLock.Call(h)
	if ptr == 0 {
		return "", false
	}
	defer pGlobalUnlock.Call(h)
	size, _, _ := pGlobalSize.Call(h)
	if size < 2 {
		return "", true
	}
	n := int(size / 2)
	u16 := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), n)
	// Stop at the first NUL terminator.
	end := n
	for i, v := range u16 {
		if v == 0 {
			end = i
			break
		}
	}
	return syscall.UTF16ToString(u16[:end]), true
}

// clipboardSetText replaces the clipboard with Unicode text. The host window
// must be passed as owner so the clipboard is not left without an owner.
func clipboardSetText(owner HWND, text string) bool {
	u16, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	if !openClipboard(owner) {
		return false
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	size := uintptr(len(u16) * 2)
	h, _, _ := pGlobalAlloc.Call(GMEM_MOVEABLE, size)
	if h == 0 {
		return false
	}
	ptr, _, _ := pGlobalLock.Call(h)
	if ptr == 0 {
		pGlobalFree.Call(h)
		return false
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(ptr)), size), unsafe.Slice((*byte)(unsafe.Pointer(&u16[0])), size))
	runtime.KeepAlive(u16)
	pGlobalUnlock.Call(h)
	r, _, _ := pSetClipboardData.Call(CF_UNICODETEXT, h)
	if r == 0 {
		pGlobalFree.Call(h)
		return false
	}
	// On success the system owns the global memory block.
	return true
}

// copySelection copies the current selection of the foreground window by
// sending Ctrl+C. It returns:
//   - text: the copied text (may be empty)
//   - copied: true when the clipboard changed, i.e. something was selected
//   - sendOK: false when Windows blocked SendInput (elevated target)
func copySelection(owner HWND, wait time.Duration) (text string, copied bool, sendOK bool) {
	before := clipboardSequence()
	start := time.Now()
	sendOK = sendCtrlC()
	deadline := start.Add(wait)

	// Phase 1: give the first simulated Ctrl+C 48% of the budget.
	phase1 := start.Add(wait * 48 / 100)
	if txt, ok := pollClipboardChange(owner, before, phase1); ok {
		return txt, true, sendOK
	}
	// Some viewers / Electron apps drop or delay a single synthetic copy;
	// retry once before falling back.
	if sendOK && time.Now().Before(deadline) {
		sendOK = sendCtrlC() || sendOK
		phase2 := start.Add(wait * 80 / 100)
		if txt, ok := pollClipboardChange(owner, before, phase2); ok {
			return txt, true, sendOK
		}
	}

	// Phase 3: WM_COPY fallback for standard EDIT/RichEdit controls where the
	// synthetic Ctrl+C did not update the clipboard.
	readDeadline := deadline
	if fg := getForegroundWindow(); fg != 0 {
		if tid, _ := getWindowThreadProcessID(fg); tid != 0 {
			if g, ok := getGUIThreadInfo(tid); ok && g.HwndFocus != 0 {
				r, _, _ := pSendMessageTimeoutW.Call(uintptr(g.HwndFocus), WM_COPY, 0, 0, 0x0002 /* SMTO_ABORTIFHUNG */, 120, 0)
				if r != 0 {
					// WM_COPY is handled and returns nonzero even when the
					// control has no selection, so only allow a short grace
					// period for clipboard text to appear.
					sendOK = true
					readDeadline = time.Now().Add(80 * time.Millisecond)
					if readDeadline.After(deadline) {
						readDeadline = deadline
					}
				}
			}
		}
	}
	if txt, ok := pollClipboardChange(owner, before, readDeadline); ok {
		return txt, true, true
	}
	return "", false, sendOK
}

// pollClipboardChange waits until the clipboard sequence differs from before
// and then reads Unicode text. It returns ("", false) on timeout.
func pollClipboardChange(owner HWND, before uint32, deadline time.Time) (string, bool) {
	for {
		pumpPendingMessages()
		if clipboardSequence() != before {
			// The clipboard changed: keep trying to read Unicode text until the
			// deadline, because the source application may still be flushing
			// formats (or another process may briefly hold the clipboard open).
			for {
				if txt, had := clipboardGetText(owner); had {
					return txt, true
				}
				if time.Now().After(deadline) {
					return "", true
				}
				pumpPendingMessages()
				time.Sleep(4 * time.Millisecond)
			}
		}
		if time.Now().After(deadline) {
			return "", false
		}
		time.Sleep(4 * time.Millisecond)
	}
}

// ---------------------------------------------------------------------------
// Foreground window / caret
// ---------------------------------------------------------------------------

// forceForeground brings hwnd to the foreground, attaching input queues and
// using the Alt-key unlock trick when Windows refuses plain SetForegroundWindow.
func forceForeground(hwnd HWND) bool {
	if hwnd == 0 || !isWindow(hwnd) {
		return false
	}
	if ic, _, _ := pIsIconic.Call(uintptr(hwnd)); ic != 0 {
		showWindow(hwnd, SW_RESTORE)
	}
	if getForegroundWindow() == hwnd {
		return true
	}
	// SwitchToThisWindow is an older shell API that still succeeds from a
	// background process in cases where SetForegroundWindow is refused.
	pSwitchToThisWindow.Call(uintptr(hwnd), 1)
	if getForegroundWindow() == hwnd {
		return true
	}
	cur := getCurrentThreadID()
	fg := getForegroundWindow()
	var fgTid uint32
	if fg != 0 {
		fgTid, _ = getWindowThreadProcessID(fg)
	}
	targetTid, _ := getWindowThreadProcessID(hwnd)
	attachedFg := false
	if fgTid != 0 && fgTid != cur {
		attachedFg = attachThreadInput(cur, fgTid, true)
	}
	attachedTarget := false
	if targetTid != 0 && targetTid != cur && targetTid != fgTid {
		attachedTarget = attachThreadInput(cur, targetTid, true)
	}
	// Always detach, even when activation succeeded: leaving the UI thread
	// attached to another thread's input queue couples the two threads and
	// makes input/focus behaviour depend on the other thread's state.
	defer func() {
		if attachedTarget {
			attachThreadInput(cur, targetTid, false)
		}
		if attachedFg {
			attachThreadInput(cur, fgTid, false)
		}
	}()
	pBringWindowToTop.Call(uintptr(hwnd))
	setForegroundWindow(hwnd)
	if getForegroundWindow() == hwnd {
		return true
	}
	// A synthetic Alt tap unlocks the foreground lock for this process.
	alt := []INPUT{keyInput(VK_LMENU, false), keyInput(VK_LMENU, true)}
	sendInputs(alt)
	setForegroundWindow(hwnd)
	return getForegroundWindow() == hwnd
}

// caretScreenPoint finds the caret of target's GUI thread in screen
// coordinates. It returns false when no caret is available and callers should
// fall back to the mouse cursor.
func caretScreenPoint(target HWND) (POINT, bool) {
	tid, _ := getWindowThreadProcessID(target)
	if tid == 0 {
		return POINT{}, false
	}
	g, ok := getGUIThreadInfo(tid)
	if !ok || g.HwndCaret == 0 {
		return POINT{}, false
	}
	w := g.RcCaret.Right - g.RcCaret.Left
	h := g.RcCaret.Bottom - g.RcCaret.Top
	if w < 0 || h < 0 || (w == 0 && h == 0) || w > 4000 || h > 4000 {
		return POINT{}, false
	}
	pt := POINT{X: g.RcCaret.Left, Y: g.RcCaret.Bottom}
	if !clientToScreen(g.HwndCaret, &pt) {
		return POINT{}, false
	}
	return pt, true
}
