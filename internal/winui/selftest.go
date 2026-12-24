//go:build selftest

package winui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"typetranslate/internal/core"
	"typetranslate/internal/dict"
)

// MaybeRunSelfTest runs the in-process integration test when built with
// `-tags selftest` and TYPETRANSLATE_SELFTEST=1. Normal builds never include
// this file.
func MaybeRunSelfTest() (int, bool) {
	if os.Getenv("TYPETRANSLATE_SELFTEST") != "1" {
		return 0, false
	}
	return runSelfTest(), true
}

// ---------------------------------------------------------------------------
// Self-test target window running on its own UI thread
// ---------------------------------------------------------------------------

const (
	WS_OVERLAPPEDWINDOW = 0x00CF0000
	WS_VSCROLL          = 0x00200000
	ES_MULTILINE        = 0x0004
	ES_AUTOVSCROLL      = 0x0040
	ES_WANTRETURN       = 0x1000

	stTargetClass     = "TTSelfTargetWnd"
	wmSelfTargetFocus = WM_APP + 100
	wmSelfTargetQuit  = WM_APP + 101
)

var (
	selfTargetProc  = syscall.NewCallback(selfTargetWndProc)
	selfTargetHwnd  HWND
	selfTargetEdit  HWND
	selfTargetReady chan struct{}
	selfTargetDone  chan struct{}
	stTargetFont    HFONT
)

func selfTargetWndProc(hwnd HWND, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case WM_SIZE:
		if selfTargetEdit != 0 {
			moveWindow(selfTargetEdit, 0, 0, int(loWord(lp)), int(hiWord(lp)), true)
		}
		return 0
	case WM_SETFOCUS:
		if selfTargetEdit != 0 {
			setFocus(selfTargetEdit)
		}
		return 0
	case WM_ACTIVATE:
		if loWord(wp) != 0 && selfTargetEdit != 0 {
			setFocus(selfTargetEdit)
		}
		return 0
	case wmSelfTargetFocus:
		stFocusTargetWindow()
		if getForegroundWindow() == selfTargetHwnd {
			return 1
		}
		return 0
	case wmSelfTargetQuit:
		destroyWindow(hwnd)
		return 0
	case WM_DESTROY:
		postQuitMessage(0)
		return 0
	}
	return defWindowProc(hwnd, msg, wp, lp)
}

func stFocusTargetWindow() {
	if selfTargetHwnd == 0 {
		return
	}
	showWindow(selfTargetHwnd, SW_SHOW)
	// Bring to the top of the topmost band, then claim foreground/focus.
	setWindowPos(selfTargetHwnd, HWND(HWND_TOPMOST), 0, 0, 0, 0, SWP_NOMOVE|SWP_NOSIZE|SWP_SHOWWINDOW)
	if getForegroundWindow() != selfTargetHwnd {
		cur := getCurrentThreadID()
		fg := getForegroundWindow()
		if fg != 0 {
			if tid, _ := getWindowThreadProcessID(fg); tid != 0 && tid != cur {
				attachThreadInput(cur, tid, true)
				defer attachThreadInput(cur, tid, false)
			}
		}
		setForegroundWindow(selfTargetHwnd)
	}
	setFocus(selfTargetEdit)
}

func stStartTarget() error {
	selfTargetReady = make(chan struct{})
	selfTargetDone = make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		inst := hinstance()
		cls, _ := syscall.UTF16PtrFromString(stTargetClass)
		wc := WNDCLASSEXW{
			LpfnWndProc:   selfTargetProc,
			HInstance:     inst,
			HbrBackground: HBRUSH(COLOR_BTNFACE + 1),
			LpszClassName: cls,
		}
		registerClassEx(&wc)
		runtime.KeepAlive(cls)
		hwnd := createWindowEx(0, stTargetClass, "TypeTranslate SelfTest Target",
			WS_OVERLAPPEDWINDOW|WS_VISIBLE,
			scale(120), scale(100), scale(840), scale(260),
			0, 0, inst, nil)
		if hwnd == 0 {
			close(selfTargetReady)
			close(selfTargetDone)
			return
		}
		edit := createWindowEx(
			WS_EX_CLIENTEDGE, "EDIT", "",
			WS_CHILD|WS_VISIBLE|WS_VSCROLL|WS_TABSTOP|ES_MULTILINE|ES_AUTOVSCROLL|ES_WANTRETURN,
			0, 0, 10, 10, hwnd, 0, inst, nil,
		)
		selfTargetHwnd = hwnd
		selfTargetEdit = edit
		stTargetFont = createAppFont(12, false)
		sendMessage(edit, WM_SETFONT, uintptr(stTargetFont), 1)
		stFocusTargetWindow()
		close(selfTargetReady)

		var msg MSG
		for {
			r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 || msg.Message == WM_QUIT {
				break
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
		close(selfTargetDone)
	}()
	<-selfTargetReady
	if selfTargetHwnd == 0 {
		return fmt.Errorf("failed to create self-test target window")
	}
	return nil
}

func stStopTarget() {
	if selfTargetHwnd != 0 {
		sendMessage(selfTargetHwnd, wmSelfTargetQuit, 0, 0)
		select {
		case <-selfTargetDone:
		case <-time.After(2 * time.Second):
		}
		selfTargetHwnd = 0
		selfTargetEdit = 0
	}
	if stTargetFont != 0 {
		deleteObject(HANDLE(stTargetFont))
		stTargetFont = 0
	}
}

func stSetText(s string) { setWindowText(selfTargetEdit, s) }

func stSendTimeout(hwnd HWND, msg uint32, wp, lp uintptr, timeoutMS uintptr) (uintptr, bool) {
	var res uintptr
	r, _, _ := pSendMessageTimeoutW.Call(uintptr(hwnd), uintptr(msg), wp, lp, 0x0002 /* SMTO_ABORTIFHUNG */, timeoutMS, uintptr(unsafe.Pointer(&res)))
	runtime.KeepAlive(&res)
	return res, r != 0
}

// stGetText reads the target edit with a short timeout so the test's UI
// message pump is never blocked while the target thread is busy.
func stGetText() string {
	nres, ok := stSendTimeout(selfTargetEdit, WM_GETTEXTLENGTH, 0, 0, 25)
	if !ok {
		return ""
	}
	n := int(nres)
	if n <= 0 {
		return ""
	}
	buf := make([]uint16, n+2)
	if _, ok := stSendTimeout(selfTargetEdit, WM_GETTEXT, uintptr(n+1), uintptr(unsafe.Pointer(&buf[0])), 25); !ok {
		return ""
	}
	runtime.KeepAlive(buf)
	return syscall.UTF16ToString(buf)
}

func stSelectAll() { sendMessage(selfTargetEdit, EM_SETSEL, 0, ^uintptr(0)) }
func stCaretEnd() {
	n := sendMessage(selfTargetEdit, WM_GETTEXTLENGTH, 0, 0)
	sendMessage(selfTargetEdit, EM_SETSEL, n, n)
}
func stFocus() bool {
	r := sendMessage(selfTargetHwnd, wmSelfTargetFocus, 0, 0)
	return r != 0 && getForegroundWindow() == selfTargetHwnd
}

// ---------------------------------------------------------------------------
// Report + message pump
// ---------------------------------------------------------------------------

type stReport struct {
	lines  []string
	failed int
	pass   int
}

func (r *stReport) logf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	r.lines = append(r.lines, line)
	fmt.Println(line)
}

func (r *stReport) check(name string, ok bool, detail string) bool {
	if ok {
		r.pass++
		r.logf("PASS | %s | %s", name, detail)
	} else {
		r.failed++
		r.logf("FAIL | %s | %s", name, detail)
	}
	return ok
}

func stPumpUntil(cond func() bool, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	var msg MSG
	for {
		for {
			r, _, _ := pPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1 /* PM_REMOVE */)
			if r == 0 {
				break
			}
			if msg.Message == WM_QUIT {
				continue
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
		if cond == nil || cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// stWaitClipIdle waits for the background clipboard-restore worker while
// keeping the UI message pump alive (EmptyClipboard waits for the previous
// owner window to process WM_DESTROYCLIPBOARD).
func stWaitClipIdle(a *App, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		stPumpUntil(nil, 0)
		if a.clipRestore == nil || a.clipRestore.idle() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// ---------------------------------------------------------------------------
// In-process mock OpenAI-compatible server
// ---------------------------------------------------------------------------

type stMockRequest struct {
	Path   string
	Auth   string
	Model  string
	Stream bool
	User   string
	System string
}

type stMock struct {
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []stMockRequest
}

var stMockMap = map[string]string{
	"今天天气很好。":             "The weather is very nice today.",
	"今天天气很好":              "The weather is very nice today.",
	"This is a sentence.": "这是一个句子。",
	"量子纠缠":                "quantum entanglement",
	"苹果。":                 "Apple.",
}

func newStMock() *stMock {
	m := &stMock{}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string `json:"model"`
			Stream   bool   `json:"stream"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		rec := stMockRequest{Path: r.URL.Path, Auth: r.Header.Get("Authorization"), Model: body.Model, Stream: body.Stream}
		for _, msg := range body.Messages {
			switch msg.Role {
			case "user":
				rec.User = msg.Content
			case "system":
				rec.System = msg.Content
			}
		}
		m.mu.Lock()
		m.reqs = append(m.reqs, rec)
		m.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(rec.User, "触发错误") {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"Incorrect API key provided: test","type":"invalid_request_error"}}`))
			return
		}
		content := stMockMap[rec.User]
		if content == "" {
			content = "Mock translation: " + rec.User
		}
		resp := map[string]any{
			"id": "chatcmpl-selftest",
			"choices": []map[string]any{{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": content},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 6, "total_tokens": 18},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	return m
}

func (m *stMock) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.reqs)
}

func (m *stMock) last() stMockRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.reqs) == 0 {
		return stMockRequest{}
	}
	return m.reqs[len(m.reqs)-1]
}

// ---------------------------------------------------------------------------
// Self-test scenarios
// ---------------------------------------------------------------------------

func clipText(a *App) string {
	txt, _ := clipboardGetText(a.hwnd)
	return txt
}

func runSelfTest() int {
	// Same thread-affinity requirement as Run(): windows created here and the
	// message pump must stay on one OS thread.
	runtime.LockOSThread()
	initDPI()
	rep := &stReport{}
	start := time.Now()
	rep.logf("TypeTranslate self-test build (in-process integration test)")
	rep.logf("time: %s", start.Format(time.RFC3339))

	outDir := os.Getenv("TYPETRANSLATE_SELFTEST_OUT")
	if outDir == "" {
		outDir = "output"
	}
	_ = os.MkdirAll(outDir, 0o755)
	reportPath := filepath.Join(outDir, "selftest-report.txt")
	cfgPath := filepath.Join(outDir, "selftest-config.json")

	mock := newStMock()
	defer mock.srv.Close()

	if err := stStartTarget(); err != nil {
		rep.check("create self-test target window", false, err.Error())
		writeStReport(reportPath, rep)
		return 1
	}
	defer stStopTarget()

	baseCfg := core.Config{
		APIURL:          mock.srv.URL + "/v1",
		APIKey:          "test-key",
		Model:           "mock-model",
		Hotkey:          "Alt+Q",
		AutoStart:       false,
		PricePerMillion: 2.0,
	}
	if err := core.SaveConfig(cfgPath, baseCfg); err != nil {
		rep.check("write self-test config", false, err.Error())
		writeStReport(reportPath, rep)
		return 1
	}
	dict.Warmup()
	a, err := newApp(Options{ConfigPath: cfgPath})
	if err != nil {
		rep.check("newApp", false, err.Error())
		writeStReport(reportPath, rep)
		return 1
	}
	a.initSettingsOnStart = false
	rep.logf("dictionary: %d zh entries, %d en reverse keys", dict.Size(), dict.ReverseSize())

	if err := registerHostClass(); err != nil {
		rep.check("register host class", false, err.Error())
		writeStReport(reportPath, rep)
		return 1
	}
	a.createResources()
	host := createWindowEx(0, appClassName, "TypeTranslate SelfTest Host", WS_OVERLAPPED, 0, 0, 0, 0, 0, 0, a.hInst, unsafe.Pointer(a))
	if host == 0 {
		rep.check("create host window", false, "CreateWindowExW returned 0")
		writeStReport(reportPath, rep)
		return 1
	}
	a.hwnd = host
	defer a.cleanup()

	regOK := a.registerCurrentHotkey()
	rep.check("RegisterHotKey Alt+Q", regOK, fmt.Sprintf("registerCurrentHotkey=%v", regOK))
	if !regOK {
		a.hotkeyPaused = true
	}

	// Wait until the target is foreground.
	if !stPumpUntil(func() bool { return stFocus() }, 2*time.Second) {
		rep.check("focus self-test target", false, fmt.Sprintf("foreground=%d target=%d", getForegroundWindow(), selfTargetHwnd))
	} else {
		rep.logf("INFO | target window focused (hwnd=%d edit=%d)", selfTargetHwnd, selfTargetEdit)
	}

	const mockTokensPerCall = 18

	// ---- 1. Local zh -> en selection replacement ----
	stSetText("苹果")
	stSelectAll()
	stFocus()
	_ = clipboardSetText(a.hwnd, "CLIP-OLD-1")
	before := mock.count()
	t0 := time.Now()
	a.onHotkey()
	ok := stPumpUntil(func() bool { return stGetText() == "apple" }, 3*time.Second)
	ms := float64(time.Since(t0).Microseconds()) / 1000.0
	clipOK := stWaitClipIdle(a, 4*time.Second) && clipText(a) == "CLIP-OLD-1"
	recOK := a.stats.totalCount == 1 && a.stats.localCount == 1 && a.stats.totalTokens == 0 && len(a.stats.records) == 1 &&
		a.stats.records[0].original == "苹果" && a.stats.records[0].translated == "apple" && a.stats.records[0].local && a.stats.records[0].tokens == 0
	rep.check("local zh->en selection replacement + stats record", ok && clipOK && mock.count() == before && recOK,
		fmt.Sprintf("text=%q clipboard_restored=%v total_ms=%.1f mock_delta=%d stats{count=%d tokens=%d}", stGetText(), clipOK, ms, mock.count()-before, a.stats.totalCount, a.stats.totalTokens))

	// ---- 2. Local en -> zh reverse lookup ----
	stSetText("good morning")
	stSelectAll()
	stFocus()
	_ = clipboardSetText(a.hwnd, "CLIP-OLD-2")
	before = mock.count()
	t0 = time.Now()
	a.onHotkey()
	ok = stPumpUntil(func() bool { return stGetText() == "早上好" }, 3*time.Second)
	ms = float64(time.Since(t0).Microseconds()) / 1000.0
	clipOK = stWaitClipIdle(a, 4*time.Second) && clipText(a) == "CLIP-OLD-2"
	rep.check("local en->zh reverse lookup (good morning -> 早上好)", ok && clipOK && mock.count() == before && a.stats.totalCount == 2 && a.stats.localCount == 2,
		fmt.Sprintf("text=%q clipboard_restored=%v total_ms=%.1f mock_delta=%d", stGetText(), clipOK, ms, mock.count()-before))

	// ---- 3. LLM zh -> en sentence replacement ----
	stSetText("今天天气很好。")
	stSelectAll()
	stFocus()
	_ = clipboardSetText(a.hwnd, "CLIP-OLD-3")
	before = mock.count()
	t0 = time.Now()
	a.onHotkey()
	ok = stPumpUntil(func() bool { return stGetText() == "The weather is very nice today." }, 5*time.Second)
	ms = float64(time.Since(t0).Microseconds()) / 1000.0
	clipOK = stWaitClipIdle(a, 4*time.Second) && clipText(a) == "CLIP-OLD-3"
	req := mock.last()
	stats3 := a.stats.totalCount == 3 && a.stats.llmCount == 1 && a.stats.totalTokens == mockTokensPerCall && len(a.stats.records) == 3 &&
		a.stats.records[0].original == "今天天气很好。" && a.stats.records[0].tokens == mockTokensPerCall && !a.stats.records[0].local
	rep.check("LLM zh->en sentence replacement + token accounting",
		ok && clipOK && mock.count() == before+1 && stats3 && req.User == "今天天气很好。" && req.Auth == "Bearer test-key" &&
			req.Model == "mock-model" && req.Path == "/v1/chat/completions" && !req.Stream &&
			strings.Contains(req.System, "from Chinese into natural, fluent English"),
		fmt.Sprintf("text=%q clipboard_restored=%v total_ms=%.1f tokens=%d req{path=%s model=%s auth=%s user=%q}", stGetText(), clipOK, ms, a.stats.totalTokens, req.Path, req.Model, req.Auth, req.User))

	// ---- 4. LLM en -> zh sentence replacement ----
	stSetText("This is a sentence.")
	stSelectAll()
	stFocus()
	_ = clipboardSetText(a.hwnd, "CLIP-OLD-4")
	before = mock.count()
	t0 = time.Now()
	a.onHotkey()
	ok = stPumpUntil(func() bool { return stGetText() == "这是一个句子。" }, 5*time.Second)
	ms = float64(time.Since(t0).Microseconds()) / 1000.0
	clipOK = stWaitClipIdle(a, 4*time.Second) && clipText(a) == "CLIP-OLD-4"
	req = mock.last()
	rep.check("LLM en->zh sentence replacement",
		ok && clipOK && mock.count() == before+1 && req.User == "This is a sentence." &&
			a.stats.totalCount == 4 && a.stats.llmCount == 2 && a.stats.totalTokens == 2*mockTokensPerCall &&
			strings.Contains(req.System, "from English into natural, fluent Simplified Chinese"),
		fmt.Sprintf("text=%q clipboard_restored=%v total_ms=%.1f mock_delta=%d tokens=%d", stGetText(), clipOK, ms, mock.count()-before, a.stats.totalTokens))

	// ---- 5. Dictionary miss -> LLM ----
	stSetText("量子纠缠")
	stSelectAll()
	stFocus()
	_ = clipboardSetText(a.hwnd, "CLIP-OLD-5")
	before = mock.count()
	t0 = time.Now()
	a.onHotkey()
	ok = stPumpUntil(func() bool { return stGetText() == "quantum entanglement" }, 5*time.Second)
	ms = float64(time.Since(t0).Microseconds()) / 1000.0
	clipOK = stWaitClipIdle(a, 4*time.Second) && clipText(a) == "CLIP-OLD-5"
	req = mock.last()
	rep.check("dictionary miss falls back to LLM", ok && clipOK && mock.count() == before+1 && req.User == "量子纠缠" && a.stats.totalTokens == 3*mockTokensPerCall,
		fmt.Sprintf("text=%q clipboard_restored=%v total_ms=%.1f mock_delta=%d tokens=%d", stGetText(), clipOK, ms, mock.count()-before, a.stats.totalTokens))

	// ---- 6. Punctuated single word -> sentence rule -> LLM ----
	stSetText("苹果。")
	stSelectAll()
	stFocus()
	_ = clipboardSetText(a.hwnd, "CLIP-OLD-6")
	before = mock.count()
	a.onHotkey()
	ok = stPumpUntil(func() bool { return stGetText() == "Apple." }, 5*time.Second)
	clipOK = stWaitClipIdle(a, 4*time.Second) && clipText(a) == "CLIP-OLD-6"
	req = mock.last()
	rep.check("punctuated word goes to LLM (sentence rule)", ok && clipOK && mock.count() == before+1 && req.User == "苹果。" &&
		a.stats.totalCount == 6 && a.stats.localCount == 2 && a.stats.llmCount == 4 && a.stats.totalTokens == 4*mockTokensPerCall,
		fmt.Sprintf("text=%q clipboard_restored=%v mock_delta=%d tokens=%d", stGetText(), clipOK, mock.count()-before, a.stats.totalTokens))

	// ---- 7. No selection: silent no-op (input popup feature removed) ----
	stSetText("KEEP")
	stCaretEnd()
	stFocus()
	_ = clipboardSetText(a.hwnd, "CLIP-OLD-7")
	before = mock.count()
	t0 = time.Now()
	a.onHotkey()
	stPumpUntil(nil, 50*time.Millisecond)
	noSelMS := float64(time.Since(t0).Microseconds()) / 1000.0
	rep.check("no selection is a silent no-op",
		stGetText() == "KEEP" && clipText(a) == "CLIP-OLD-7" && mock.count() == before && a.stats.totalCount == 6 && a.stats.totalTokens == 4*mockTokensPerCall,
		fmt.Sprintf("text=%q clipboard=%q mock_delta=%d stats_count=%d elapsed_ms=%.1f", stGetText(), clipText(a), mock.count()-before, a.stats.totalCount, noSelMS))

	// ---- 8. Selection without Chinese/English characters: ignored, clipboard restored ----
	stSetText("12345")
	stSelectAll()
	stFocus()
	_ = clipboardSetText(a.hwnd, "CLIP-OLD-8")
	before = mock.count()
	a.onHotkey()
	stPumpUntil(nil, 40*time.Millisecond)
	clipRestored := stWaitClipIdle(a, 2*time.Second) && clipText(a) == "CLIP-OLD-8"
	rep.check("digits-only selection is ignored and clipboard restored",
		stGetText() == "12345" && clipRestored && mock.count() == before && a.stats.totalCount == 6,
		fmt.Sprintf("text=%q clipboard=%q mock_delta=%d", stGetText(), clipText(a), mock.count()-before))

	// ---- 9. LLM error: selection kept, clipboard restored, not recorded ----
	stSetText("触发错误")
	stSelectAll()
	stFocus()
	_ = clipboardSetText(a.hwnd, "CLIP-OLD-9")
	before = mock.count()
	a.onHotkey()
	errDone := stPumpUntil(func() bool { return a.active == nil && mock.count() == before+1 }, 4*time.Second)
	stPumpUntil(nil, 40*time.Millisecond)
	clipOK = stWaitClipIdle(a, 4*time.Second) && clipText(a) == "CLIP-OLD-9"
	rep.check("LLM error keeps text, restores clipboard and is not recorded",
		errDone && clipOK && stGetText() == "触发错误" && a.stats.totalCount == 6 && a.stats.totalTokens == 4*mockTokensPerCall,
		fmt.Sprintf("text=%q clipboard=%q stats_count=%d tokens=%d", stGetText(), clipText(a), a.stats.totalCount, a.stats.totalTokens))

	// ---- 10. Settings window: glass UI state, test connection, hotkey capture, save ----
	a.openSettings()
	ok = stPumpUntil(func() bool { return a.settings != nil && isWindowVisible(a.settings.hwnd) }, 2*time.Second)
	if ok {
		s := a.settings
		rep.check("settings window opens with saved configuration",
			s.fURL.text() == baseCfg.APIURL && s.fKey.text() == "test-key" && s.fModel.text() == "mock-model" &&
				s.pendingHotkey.String() == "Alt+Q" && s.focus == ctrlURL && s.autoStart == baseCfg.AutoStart && !s.recording,
			fmt.Sprintf("url=%q key_len=%d model=%q hotkey=%q focus=%d", s.fURL.text(), len(s.fKey.value), s.fModel.text(), s.pendingHotkey.String(), s.focus))

		before = mock.count()
		s.onTest()
		ok2 := stPumpUntil(func() bool { return !s.testPending }, 3*time.Second)
		rep.check("settings Test Connection succeeds", ok2 && strings.Contains(s.status, "连接成功") && mock.count() == before+1,
			fmt.Sprintf("status=%q mock_delta=%d", s.status, mock.count()-before))

		// Typing text into the focused URL field must work through WM_CHAR.
		s.focus = ctrlURL
		s.fURL.selectAll()
		sendMessage(s.hwnd, WM_CHAR, 'x', 0)
		editOK := s.fURL.text() == "x"
		s.fURL.setText(baseCfg.APIURL)

		// Recording with a bare key is rejected with guidance.
		s.focus = ctrlHotkey
		s.recording = true
		sendMessage(s.hwnd, WM_KEYDOWN, 'K', 0)
		stPumpUntil(nil, 20*time.Millisecond)
		bareStatus := s.status
		rejectOK := s.recording && strings.Contains(bareStatus, "请按住")
		testHK, _ := core.ParseHotkey("Ctrl+Alt+F9")
		s.pendingHotkey = testHK
		s.recording = false
		rep.check("custom field input and hotkey capture validation", editOK && rejectOK && s.pendingHotkey.String() == "Ctrl+Alt+F9",
			fmt.Sprintf("field_ok=%v bare_status=%q pending=%q", editOK, bareStatus, s.pendingHotkey.String()))

		s.onSave()
		ok2 = stPumpUntil(func() bool { return a.settings == nil }, 2*time.Second)
		saved, _, _ := core.LoadConfig(cfgPath)
		rep.check("settings Save persists config and registers new hotkey",
			ok2 && saved.Hotkey == "Ctrl+Alt+F9" && saved.APIURL == baseCfg.APIURL && saved.APIKey == "test-key" &&
				saved.Model == "mock-model" && saved.PricePerMillion == baseCfg.PricePerMillion && a.hotkey.String() == "Ctrl+Alt+F9",
			fmt.Sprintf("saved_hotkey=%q runtime_hotkey=%q price=%v settings_closed=%v", saved.Hotkey, a.hotkey.String(), saved.PricePerMillion, a.settings == nil))
	} else {
		rep.check("settings window opens with saved configuration", false, "settings window did not become visible")
	}

	// Revert to Alt+Q through the same applySettings path.
	altQ, _ := core.ParseHotkey("Alt+Q")
	revertErr := a.applySettings(baseCfg, altQ)
	reverted, _, _ := core.LoadConfig(cfgPath)
	rep.check("revert hotkey to Alt+Q", revertErr == nil && reverted.Hotkey == "Alt+Q" && a.hotkey.String() == "Alt+Q",
		fmt.Sprintf("err=%v saved_hotkey=%q", revertErr, reverted.Hotkey))

	// ---- 11. Cost / token formatting ----
	fmtOK := formatCost(0) == "¥0.0000" && formatCost(0.00005) == "¥<0.0001" && formatCost(0.0123) == "¥0.0123" &&
		formatCost(1234.567) == "¥1,234.57" && formatTokens(12345) == "12,345" && formatPrice(2) == "2" && formatPrice(0) == ""
	rep.check("cost/token formatting", fmtOK,
		fmt.Sprintf("zero=%q tiny=%q small=%q large=%q tokens=%q", formatCost(0), formatCost(0.00005), formatCost(0.0123), formatCost(1234.567), formatTokens(12345)))

	// ---- 12. Statistics panel: totals, price editing, scrolling, live refresh ----
	a.openPanel()
	ok = stPumpUntil(func() bool { return a.panel != nil && a.panel.visible && isWindowVisible(a.panel.hwnd) }, 2*time.Second)
	if ok {
		p := a.panel
		costWant := 72 * 2.0 / 1_000_000
		costOK := absFloat(a.stats.cost(a.cfg.PricePerMillion)-costWant) < 1e-12
		rep.check("panel opens with accurate totals and list geometry",
			a.stats.totalCount == 6 && a.stats.localCount == 2 && a.stats.llmCount == 4 && a.stats.totalTokens == 72 &&
				len(a.stats.records) == 6 && costOK && p.priceField.text() == "2" && p.maxScroll > 0,
			fmt.Sprintf("count=%d local=%d llm=%d tokens=%d cost=%.8f price_field=%q max_scroll=%d", a.stats.totalCount, a.stats.localCount, a.stats.llmCount, a.stats.totalTokens, a.stats.cost(a.cfg.PricePerMillion), p.priceField.text(), p.maxScroll))

		// Replace the price with 1.5 and commit with Enter.
		p.focus = pctrlPrice
		p.priceField.selectAll()
		p.priceField.insertRunes([]rune("1.5"))
		sendMessage(p.hwnd, WM_KEYDOWN, VK_RETURN, 0)
		stPumpUntil(nil, 30*time.Millisecond)
		cfgAfterPrice, _, _ := core.LoadConfig(cfgPath)
		costAfter := a.stats.cost(a.cfg.PricePerMillion)
		rep.check("panel price edit persists and recalculates cost",
			absFloat(a.cfg.PricePerMillion-1.5) < 1e-9 && absFloat(cfgAfterPrice.PricePerMillion-1.5) < 1e-9 &&
				absFloat(costAfter-72*1.5/1_000_000) < 1e-12 && p.priceField.text() == "1.5" && p.focus == pctrlNone,
			fmt.Sprintf("memory_price=%v saved_price=%v cost=%.8f field=%q", a.cfg.PricePerMillion, cfgAfterPrice.PricePerMillion, costAfter, p.priceField.text()))

		beforeScroll := p.scroll
		var wheelDelta int16 = -120
		sendMessage(p.hwnd, WM_MOUSEWHEEL, uintptr(uint16(wheelDelta))<<16, 0)
		stPumpUntil(nil, 20*time.Millisecond)
		rep.check("panel mouse wheel scrolls the record list", p.scroll > beforeScroll && p.scroll <= p.maxScroll,
			fmt.Sprintf("scroll %d -> %d (max %d)", beforeScroll, p.scroll, p.maxScroll))

		// A new translation while the panel is open updates totals and the top record.
		stSetText("苹果")
		stSelectAll()
		stFocus()
		_ = clipboardSetText(a.hwnd, "CLIP-OLD-12")
		a.onHotkey()
		ok2 := stPumpUntil(func() bool { return a.stats.totalCount == 7 }, 3*time.Second)
		rep.check("panel refreshes when a new translation is recorded",
			ok2 && len(a.stats.records) == 7 && a.stats.records[0].original == "苹果" && a.stats.records[0].translated == "apple" && p.visible,
			fmt.Sprintf("count=%d records=%d top=%q visible=%v", a.stats.totalCount, len(a.stats.records), a.stats.records[0].original, p.visible))

		sendMessage(p.hwnd, WM_CLOSE, 0, 0)
		stPumpUntil(nil, 30*time.Millisecond)
		rep.check("panel hides without exiting the app", !p.visible && !isWindowVisible(p.hwnd) && !p.closed,
			fmt.Sprintf("visible=%v closed=%v", p.visible, p.closed))
	} else {
		rep.check("panel opens with accurate totals and list geometry", false, "panel did not become visible")
	}

	// ---- 13. Auto-start registry write/remove (only if no existing entry) ----
	if isAutoStartRegistered() {
		rep.logf("SKIP | auto-start registry test | existing TypeTranslate entry left untouched")
	} else {
		errOn := applyAutoStart(true)
		regOn := isAutoStartRegistered()
		errOff := applyAutoStart(false)
		regOff := isAutoStartRegistered()
		rep.check("auto-start registry entry can be added and removed", errOn == nil && regOn && errOff == nil && !regOff,
			fmt.Sprintf("enable_err=%v registered=%v disable_err=%v still_registered=%v", errOn, regOn, errOff, regOff))
		_ = applyAutoStart(false)
	}

	// ---- 14. Config contains only expected keys ----
	data, _ := os.ReadFile(cfgPath)
	var rawCfg map[string]any
	_ = json.Unmarshal(data, &rawCfg)
	keys := make([]string, 0, len(rawCfg))
	for k := range rawCfg {
		keys = append(keys, k)
	}
	hasAll := len(keys) == 6
	if hasAll {
		for _, k := range []string{"api_url", "api_key", "model", "hotkey", "auto_start", "price_per_million"} {
			if _, ok := rawCfg[k]; !ok {
				hasAll = false
			}
		}
	}
	rep.check("config stores only the six settings fields", hasAll, fmt.Sprintf("keys=%v", keys))

	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)
	rep.logf("INFO | Go heap_alloc=%.2fMB heap_sys=%.2fMB mock_requests=%d elapsed=%.2fs",
		float64(memStats.HeapAlloc)/1048576, float64(memStats.HeapSys)/1048576, mock.count(), time.Since(start).Seconds())
	rep.logf("SUMMARY | passed=%d failed=%d", rep.pass, rep.failed)
	writeStReport(reportPath, rep)
	if rep.failed > 0 {
		return 1
	}
	return 0
}

func writeStReport(path string, rep *stReport) {
	_ = os.WriteFile(path, []byte(strings.Join(rep.lines, "\n")+"\n"), 0o644)
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
