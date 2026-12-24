package winui

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

const wmClipRestore = WM_APP + 60

// clipRestoreWorker restores the previous clipboard text after a paste on a
// dedicated thread with its own message queue. Clipboard writes can block for
// seconds when another application (clipboard history, IME, sync tools) holds
// the clipboard; doing restores here keeps the app UI responsive and gives the
// clipboard a different owner thread so EmptyClipboard's owner notifications
// never deadlock the UI thread.
type clipRestoreWorker struct {
	hwnd  HWND
	ch    chan string
	ready chan struct{}
	once  sync.Once
	busy  atomic.Bool
}

func startClipRestoreWorker() *clipRestoreWorker {
	w := &clipRestoreWorker{
		ch:    make(chan string, 4),
		ready: make(chan struct{}),
	}
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		// Hidden top-level STATIC window owned by this thread; it only exists
		// to be a clipboard owner and message target.
		w.hwnd = createWindowEx(0, "STATIC", "TypeTranslateClipboard", WS_OVERLAPPED,
			-32000, -32000, 0, 0, 0, 0, hinstance(), nil)
		close(w.ready)

		var msg MSG
		for {
			r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 || msg.Message == WM_QUIT {
				break
			}
			if msg.Message != wmClipRestore {
				continue
			}
			// Drain all queued restores in order; only the latest value matters.
			for {
				select {
				case text := <-w.ch:
					w.busy.Store(true)
					if w.hwnd != 0 {
						clipboardSetText(w.hwnd, text)
					}
					w.busy.Store(false)
				default:
					goto drained
				}
			}
		drained:
		}
		if w.hwnd != 0 {
			destroyWindow(w.hwnd)
		}
	}()
	<-w.ready
	return w
}

// restore queues text to be put back on the clipboard. If the queue is full
// the oldest pending restore is dropped.
func (w *clipRestoreWorker) restore(text string) {
	if w == nil || w.hwnd == 0 {
		return
	}
	select {
	case w.ch <- text:
	default:
		select {
		case <-w.ch:
		default:
		}
		select {
		case w.ch <- text:
		default:
		}
	}
	postMessage(w.hwnd, wmClipRestore, 0, 0)
}

// idle reports whether no restore is running or queued.
func (w *clipRestoreWorker) idle() bool {
	if w == nil {
		return true
	}
	return !w.busy.Load() && len(w.ch) == 0
}

// waitIdle waits until no restore is running or queued. UI-thread callers
// should pump messages while waiting.
func (w *clipRestoreWorker) waitIdle(timeout time.Duration) bool {
	if w == nil {
		return true
	}
	deadline := time.Now().Add(timeout)
	for {
		if w.idle() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (w *clipRestoreWorker) close() {
	if w == nil {
		return
	}
	w.once.Do(func() {
		if w.hwnd != 0 {
			postMessage(w.hwnd, WM_QUIT, 0, 0)
		}
	})
}
