package winui

import (
	"context"
	"errors"
	"fmt"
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

const appClassName = "TypeTranslateHostWnd"

const (
	hotkeyID  = 1
	trayID    = 1
	runWaitMs = 700
)

const (
	wmAppTray          = WM_APP + 1
	wmAppTranslateDone = WM_APP + 2
	wmAppTestDone      = WM_APP + 3
	wmAppShowSettings  = WM_APP + 4
)

const (
	menuSettings        = 101
	menuToggleHotkey    = 102
	menuToggleAutoStart = 103
	menuExit            = 104
	menuPanel           = 105
)

// Options controls startup.
type Options struct {
	ConfigPath   string
	OpenSettings bool
	OpenPanel    bool
}

type llmResult struct {
	text   string
	tokens int
	err    error
}

type testOutcome struct {
	dur time.Duration
	err error
}

type pendingReq struct {
	seq         uint64
	target      HWND
	input       string
	dir         core.Direction
	restoreText string
	restoreHad  bool
	copiedRaw   string
}

// App owns all UI state. UI methods run on the message-loop goroutine only;
// mu protects the result handoff from worker goroutines.
type App struct {
	hwnd  HWND
	hInst HINSTANCE

	cfgPath      string
	cfg          core.Config
	hotkey       core.Hotkey
	hotkeyPaused bool
	llm          *core.LLMClient

	settings *settingsWindow
	panel    *panelWindow
	stats    statsStore

	hIcon     HICON // tray / small window icon
	hIconBig  HICON
	trayIcon  HICON
	trayAdded bool

	clipRestore *clipRestoreWorker

	taskbarCreated uint32

	initSettingsOnStart bool
	openPanelOnStart    bool
	loadErr             error
	startupNote         string

	seq    uint64
	active *pendingReq
	cancel context.CancelFunc
	busy   bool

	mu            sync.Mutex
	results       map[uint64]llmResult
	testResult    testOutcome
	testResultSeq uint64

	shuttingDown bool
}

// Run starts the tray application. It returns the process exit code.
//
// The calling goroutine is locked to its OS thread for the lifetime of the
// process: windows, the input queue and the message loop are thread-affine.
// Without this lock the Go scheduler may resume this goroutine on another OS
// thread after a blocking syscall returns (for example GetMessageW), leaving
// the window's own thread without a message pump and freezing the UI.
func Run(opts Options) int {
	runtime.LockOSThread()
	initDPI()

	// Single instance: focus the settings window of an existing instance.
	mutexName, _ := syscall.UTF16PtrFromString(`Local\TypeTranslate_SingleInstance`)
	mh, _, callErr := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(mutexName)))
	runtime.KeepAlive(mutexName)
	if mh == 0 {
		messageBox(0, "无法初始化程序实例。", "TypeTranslate", MB_OK|MB_ICONERROR)
		return 1
	}
	defer pCloseHandle.Call(mh)
	if e, ok := callErr.(syscall.Errno); ok && e == 183 { // ERROR_ALREADY_EXISTS
		if cls, err := syscall.UTF16PtrFromString(appClassName); err == nil {
			r, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
			runtime.KeepAlive(cls)
			if r != 0 {
				postMessage(HWND(r), wmAppShowSettings, 0, 0)
			}
		}
		return 0
	}

	a, err := newApp(opts)
	if err != nil {
		messageBox(0, err.Error(), "TypeTranslate", MB_OK|MB_ICONERROR)
		return 1
	}
	return a.run()
}

func newApp(opts Options) (*App, error) {
	path := opts.ConfigPath
	if path == "" {
		p, err := core.ConfigPath()
		if err != nil {
			p = "config.json"
		}
		path = p
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	cfg, exists, loadErr := core.LoadConfig(path)
	hk, err := core.ParseHotkey(cfg.Hotkey)
	if err != nil {
		cfg.Hotkey = core.DefaultConfig().Hotkey
		hk, _ = core.ParseHotkey(cfg.Hotkey)
	}
	dict.Warmup()
	a := &App{
		cfgPath:             path,
		cfg:                 cfg,
		hotkey:              hk,
		llm:                 core.NewLLMClient(),
		results:             make(map[uint64]llmResult),
		initSettingsOnStart: opts.OpenSettings || !exists || loadErr != nil,
		openPanelOnStart:    opts.OpenPanel,
		loadErr:             loadErr,
		hInst:               hinstance(),
	}
	a.taskbarCreated = registerWindowMessage("TaskbarCreated")
	return a, nil
}

var (
	hostClassOnce sync.Once
	hostClassErr  error
	hostWndProc   = syscall.NewCallback(hostWndProcFn)
)

func registerHostClass() error {
	hostClassOnce.Do(func() {
		cls, _ := syscall.UTF16PtrFromString(appClassName)
		wc := WNDCLASSEXW{
			LpfnWndProc:   hostWndProc,
			HInstance:     hinstance(),
			HbrBackground: HBRUSH(COLOR_BTNFACE + 1),
			LpszClassName: cls,
		}
		if registerClassEx(&wc) == 0 {
			hostClassErr = fmt.Errorf("注册主窗口类失败")
		}
		runtime.KeepAlive(cls)
	})
	return hostClassErr
}

func (a *App) run() int {
	if err := registerHostClass(); err != nil {
		messageBox(0, err.Error(), "TypeTranslate", MB_OK|MB_ICONERROR)
		return 1
	}
	a.createResources()

	hwnd := createWindowEx(0, appClassName, "TypeTranslate", WS_OVERLAPPED, 0, 0, 0, 0, 0, 0, a.hInst, unsafe.Pointer(a))
	if hwnd == 0 {
		a.cleanup()
		messageBox(0, "创建主窗口失败。", "TypeTranslate", MB_OK|MB_ICONERROR)
		return 1
	}
	a.hwnd = hwnd

	// Icons: 16px for a 100% DPI tray, 32px for higher DPI scaling.
	want := 16
	if dpiScale > 1.05 {
		want = 32
	}
	a.trayIcon = loadAppIcon(want)
	if a.trayIcon == 0 {
		a.trayIcon = loadAppIcon(32)
	}
	a.hIcon = loadAppIcon(32)
	if a.hIcon == 0 {
		a.hIcon = a.trayIcon
	}
	a.hIconBig = loadAppIcon(48)
	if a.hIconBig == 0 {
		a.hIconBig = a.hIcon
	}
	if !a.addTrayIconWithRetry() {
		a.startupNote = "创建系统托盘图标失败，请检查任务栏是否可用后重启程序。"
	}

	// Keep the registry entry in sync with the executable's current path.
	if a.cfg.AutoStart {
		if err := applyAutoStart(true); err != nil {
			a.startupNote = err.Error()
		}
	}

	if !a.registerCurrentHotkey() {
		a.hotkeyPaused = true
		a.updateTrayTip()
		a.showBalloon("快捷键注册失败",
			fmt.Sprintf("%s 可能已被其他程序占用，请在设置中更换快捷键。", a.hotkey.String()), NIIF_WARNING)
	} else {
		a.updateTrayTip()
	}

	if a.openPanelOnStart {
		a.openPanel()
	}
	if a.initSettingsOnStart {
		a.openSettings()
		if a.startupNote != "" && a.settings != nil {
			a.settings.setStatus(a.startupNote, statusError)
			a.startupNote = ""
		}
	} else if a.startupNote != "" {
		a.showBalloon("TypeTranslate", a.startupNote, NIIF_WARNING)
	}
	a.startupNote = ""

	// Message loop.
	var msg MSG
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) == -1 || r == 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	a.cleanup()
	return 0
}

func isChild(parent, child HWND) bool {
	if parent == 0 || child == 0 {
		return false
	}
	r, _, _ := pIsChild.Call(uintptr(parent), uintptr(child))
	return r != 0
}

func (a *App) createResources() {
	a.clipRestore = startClipRestoreWorker()
}

func (a *App) cleanup() {
	a.shuttingDown = true
	a.cancelActive()
	a.closeSettings()
	if a.panel != nil {
		a.panel.destroy()
		a.panel = nil
	}
	if a.clipRestore != nil {
		a.clipRestore.close()
	}
	if a.trayAdded {
		a.removeTrayIcon()
	}
	if a.hwnd != 0 {
		unregisterHotKey(a.hwnd, hotkeyID)
		destroyWindow(a.hwnd)
		a.hwnd = 0
	}
	for _, ic := range []HICON{a.trayIcon, a.hIconBig, a.hIcon} {
		if ic != 0 {
			destroyIcon(ic)
		}
	}
}

// destroyIcon is wrapped to avoid importing a separate declaration file.
func destroyIcon(ic HICON) {
	if ic != 0 {
		pDestroyIcon.Call(uintptr(ic))
	}
}

var pDestroyIcon = user32.NewProc("DestroyIcon")

// ---------------------------------------------------------------------------
// Host window procedure
// ---------------------------------------------------------------------------

func hostWndProcFn(hwnd HWND, msg uint32, wp, lp uintptr) uintptr {
	var a *App
	if msg == WM_NCCREATE {
		cs := (*CREATESTRUCT)(unsafe.Pointer(lp))
		a = (*App)(cs.LpCreateParams)
		if a != nil {
			a.hwnd = hwnd
		}
		setWindowLongPtr(hwnd, GWLP_USERDATA, uintptr(unsafe.Pointer(a)))
	} else {
		a = (*App)(unsafe.Pointer(getWindowLongPtr(hwnd, GWLP_USERDATA)))
	}
	if a == nil {
		return defWindowProc(hwnd, msg, wp, lp)
	}
	if a.taskbarCreated != 0 && msg == a.taskbarCreated {
		a.trayAdded = false
		if !a.addTrayIconWithRetry() {
			// Explorer is still starting; the next TaskbarCreated broadcast will retry.
		}
		return 0
	}
	switch msg {
	case WM_HOTKEY:
		if int(wp) == hotkeyID {
			a.onHotkey()
		}
		return 0
	case wmAppTray:
		switch uint32(lp & 0xFFFF) {
		case WM_RBUTTONUP, WM_CONTEXTMENU:
			a.showTrayMenu()
		case WM_LBUTTONDBLCLK:
			a.openSettings()
		}
		return 0
	case wmAppTranslateDone:
		a.onTranslateDone(uint64(wp))
		return 0
	case wmAppShowSettings:
		a.openSettings()
		return 0
	case WM_CLOSE:
		destroyWindow(hwnd)
		return 0
	case WM_DESTROY:
		a.cancelActive()
		if a.trayAdded {
			a.removeTrayIcon()
		}
		a.shuttingDown = true
		postQuitMessage(0)
		return 0
	}
	return defWindowProc(hwnd, msg, wp, lp)
}

// ---------------------------------------------------------------------------
// Tray icon and menu
// ---------------------------------------------------------------------------

func (a *App) addTrayIconWithRetry() bool {
	for i := 0; i < 5; i++ {
		if a.addTrayIcon() {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

func (a *App) trayTooltip() string {
	suffix := ""
	if a.hotkeyPaused {
		suffix = "（已暂停）"
	}
	return fmt.Sprintf("TypeTranslate - %s 翻译%s", a.hotkey.String(), suffix)
}

func copyUTF16(dst []uint16, s string) {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	if len(u) > len(dst) {
		u = u[:len(dst)]
	}
	copy(dst, u)
}

func (a *App) baseNID() NOTIFYICONDATAW {
	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = a.hwnd
	nid.UID = trayID
	return nid
}

func shellNotify(action uint32, nid *NOTIFYICONDATAW) bool {
	r, _, _ := pShellNotifyIconW.Call(uintptr(action), uintptr(unsafe.Pointer(nid)))
	runtime.KeepAlive(nid)
	return r != 0
}

func (a *App) addTrayIcon() bool {
	if a.hwnd == 0 || a.trayIcon == 0 {
		return false
	}
	nid := a.baseNID()
	nid.UFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP
	nid.UCallbackMessage = wmAppTray
	nid.HIcon = a.trayIcon
	copyUTF16(nid.SzTip[:], a.trayTooltip())
	ok := shellNotify(NIM_ADD, &nid)
	a.trayAdded = ok
	return ok
}

func (a *App) updateTrayTip() {
	if !a.trayAdded || a.hwnd == 0 {
		return
	}
	nid := a.baseNID()
	nid.UFlags = NIF_TIP
	copyUTF16(nid.SzTip[:], a.trayTooltip())
	shellNotify(NIM_MODIFY, &nid)
}

func (a *App) removeTrayIcon() {
	if a.hwnd == 0 {
		a.trayAdded = false
		return
	}
	nid := a.baseNID()
	shellNotify(NIM_DELETE, &nid)
	a.trayAdded = false
}

func (a *App) showBalloon(title, text string, flags uint32) {
	if !a.trayAdded || a.hwnd == 0 {
		return
	}
	nid := a.baseNID()
	nid.UFlags = NIF_INFO
	nid.DwInfoFlags = flags
	copyUTF16(nid.SzInfoTitle[:], title)
	copyUTF16(nid.SzInfo[:], text)
	shellNotify(NIM_MODIFY, &nid)
}

func (a *App) showTrayMenu() {
	menu := createPopupMenu()
	if menu == 0 {
		return
	}
	defer destroyMenu(menu)
	appendMenu(menu, MF_STRING, menuPanel, "统计面板…")
	appendMenu(menu, MF_STRING, menuSettings, "设置…")
	toggleLabel := fmt.Sprintf("暂停快捷键 (%s)", a.hotkey.String())
	if a.hotkeyPaused {
		toggleLabel = fmt.Sprintf("启用快捷键 (%s)", a.hotkey.String())
	}
	appendMenu(menu, MF_STRING, menuToggleHotkey, toggleLabel)
	flags := uint32(MF_STRING)
	if a.cfg.AutoStart {
		flags |= MF_CHECKED
	}
	appendMenu(menu, flags, menuToggleAutoStart, "开机自动启动")
	appendMenu(menu, MF_SEPARATOR, 0, "")
	appendMenu(menu, MF_STRING, menuExit, "退出")
	pSetMenuDefaultItem.Call(uintptr(menu), menuPanel, 0)

	setForegroundWindow(a.hwnd)
	pt := getCursorPos()
	cmd := trackPopupMenu(menu, TPM_RIGHTBUTTON|TPM_RETURNCMD|TPM_LEFTALIGN, int(pt.X), int(pt.Y), a.hwnd)
	postMessage(a.hwnd, WM_NULL, 0, 0)
	switch cmd {
	case menuPanel:
		a.openPanel()
	case menuSettings:
		a.openSettings()
	case menuToggleHotkey:
		a.toggleHotkey()
	case menuToggleAutoStart:
		a.toggleAutoStart()
	case menuExit:
		destroyWindow(a.hwnd)
	}
}

func (a *App) registerCurrentHotkey() bool {
	return registerHotKey(a.hwnd, hotkeyID, a.hotkey.Mods|MOD_NOREPEAT, a.hotkey.VK)
}

func (a *App) toggleHotkey() {
	if a.hotkeyPaused {
		if !a.registerCurrentHotkey() {
			a.showBalloon("快捷键注册失败",
				fmt.Sprintf("%s 仍被其他程序占用，请在设置中更换。", a.hotkey.String()), NIIF_WARNING)
			return
		}
		a.hotkeyPaused = false
		a.updateTrayTip()
		return
	}
	unregisterHotKey(a.hwnd, hotkeyID)
	a.hotkeyPaused = true
	a.updateTrayTip()
}

func (a *App) toggleAutoStart() {
	newVal := !a.cfg.AutoStart
	if err := applyAutoStart(newVal); err != nil {
		a.showBalloon("开机自启动设置失败", err.Error(), NIIF_WARNING)
		return
	}
	newCfg := a.cfg
	newCfg.AutoStart = newVal
	if err := core.SaveConfig(a.cfgPath, newCfg); err != nil {
		_ = applyAutoStart(!newVal)
		a.showBalloon("保存设置失败", err.Error(), NIIF_WARNING)
		return
	}
	a.cfg = newCfg
}

// applySettings validates and applies the settings dialog's values. On any
// failure the previous hotkey/auto-start/config state is restored.
func (a *App) applySettings(newCfg core.Config, newHK core.Hotkey) error {
	oldCfg := a.cfg
	oldHK := a.hotkey
	wasPaused := a.hotkeyPaused

	// 1. Hotkey registration.
	if !wasPaused {
		unregisterHotKey(a.hwnd, hotkeyID)
	}
	if !registerHotKey(a.hwnd, hotkeyID, newHK.Mods|MOD_NOREPEAT, newHK.VK) {
		if !wasPaused {
			registerHotKey(a.hwnd, hotkeyID, oldHK.Mods|MOD_NOREPEAT, oldHK.VK)
		}
		return fmt.Errorf("快捷键 %s 注册失败，可能已被其他程序占用，请更换", newHK.String())
	}
	a.hotkey = newHK
	a.hotkeyPaused = false

	restoreHotkey := func() {
		unregisterHotKey(a.hwnd, hotkeyID)
		a.hotkey = oldHK
		a.hotkeyPaused = wasPaused
		if !wasPaused {
			registerHotKey(a.hwnd, hotkeyID, oldHK.Mods|MOD_NOREPEAT, oldHK.VK)
		}
	}

	// 2. Auto-start registration.
	autoChanged := newCfg.AutoStart != oldCfg.AutoStart
	if autoChanged {
		if err := applyAutoStart(newCfg.AutoStart); err != nil {
			restoreHotkey()
			return err
		}
	}

	// 3. Persist settings (the only local data ever written).
	if err := core.SaveConfig(a.cfgPath, newCfg); err != nil {
		if autoChanged {
			_ = applyAutoStart(oldCfg.AutoStart)
		}
		restoreHotkey()
		return err
	}
	a.cfg = newCfg
	a.updateTrayTip()
	return nil
}

// ---------------------------------------------------------------------------
// Translation flow
// ---------------------------------------------------------------------------

func (a *App) onHotkey() {
	if a.hotkeyPaused || a.shuttingDown || a.busy || a.active != nil {
		return
	}
	fg := getForegroundWindow()
	if fg == 0 || fg == a.hwnd {
		return
	}
	if a.settings != nil && !a.settings.closed && fg == a.settings.hwnd {
		return
	}
	if a.panel != nil && a.panel.visible && fg == a.panel.hwnd {
		return
	}

	a.busy = true
	defer func() { a.busy = false }()

	oldText, oldHad := clipboardGetText(a.hwnd)
	waitModifiersReleased(a.hotkey.Mods, 280*time.Millisecond)
	releaseHotkeyModifiers(a.hotkey.VK)
	waitMenuModeClear(fg, 200*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	copiedRaw, copied, sendOK := copySelection(a.hwnd, runWaitMs*time.Millisecond)
	if !sendOK {
		a.showBalloon("无法读取选区",
			"系统阻止了按键模拟，请尝试以管理员身份运行本工具。", NIIF_WARNING)
		return
	}

	trimmed := strings.TrimSpace(copiedRaw)
	if copied && trimmed != "" {
		if plan, ok := core.PlanTranslation(trimmed); ok {
			if plan.Route == core.RouteLocal {
				a.finishLocalSelection(fg, copiedRaw, plan, trimmed, oldText, oldHad)
				return
			}
			a.startLLM(&pendingReq{
				target:      fg,
				input:       trimmed,
				dir:         plan.Direction,
				restoreText: oldText,
				restoreHad:  oldHad,
				copiedRaw:   copiedRaw,
			})
			return
		}
	}
	// No usable selection: silently undo the copy and do nothing.
	if copied {
		a.restoreCopiedClipboard(copiedRaw, oldText, oldHad)
	}
}

// restoreCopiedClipboard undoes the Ctrl+C performed by copySelection when the
// copied text will not be replaced.
func (a *App) restoreCopiedClipboard(copiedRaw, oldText string, oldHad bool) {
	if !oldHad {
		return
	}
	if cur, had := clipboardGetText(a.hwnd); had && cur == copiedRaw {
		clipboardSetText(a.hwnd, oldText)
	}
}

func (a *App) addRecord(original, translated string, dir core.Direction, local bool, tokens int) {
	a.stats.add(translationRecord{
		at:         time.Now(),
		original:   strings.TrimSpace(original),
		translated: translated,
		dir:        dir,
		local:      local,
		tokens:     tokens,
	})
	a.notifyStatsChanged()
}

func (a *App) cancelActive() {
	if a.active == nil {
		return
	}
	seq := a.active.seq
	a.active = nil
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.mu.Lock()
	delete(a.results, seq)
	a.mu.Unlock()
}

func (a *App) startLLM(req *pendingReq) {
	a.seq++
	req.seq = a.seq
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	a.active = req
	a.cancel = cancel
	seq := req.seq
	cfg := core.LLMConfig{APIURL: a.cfg.APIURL, APIKey: a.cfg.APIKey, Model: a.cfg.Model}
	text := req.input
	dir := req.dir
	go func() {
		res, err := a.llm.TranslateWithUsage(ctx, cfg, text, dir)
		cancel()
		a.mu.Lock()
		a.results[seq] = llmResult{text: res.Text, tokens: res.Usage.TotalTokens, err: err}
		a.mu.Unlock()
		postMessage(a.hwnd, wmAppTranslateDone, uintptr(seq), 0)
	}()
}

func (a *App) onTranslateDone(seq uint64) {
	a.mu.Lock()
	res, ok := a.results[seq]
	if ok {
		delete(a.results, seq)
	}
	a.mu.Unlock()
	if !ok || a.active == nil || a.active.seq != seq {
		return // stale/cancelled result
	}
	req := a.active
	a.active = nil
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}

	if res.err != nil {
		a.restoreCopiedClipboard(req.copiedRaw, req.restoreText, req.restoreHad)
		if errors.Is(res.err, context.Canceled) {
			return
		}
		a.showBalloon("翻译失败", core.UserMessage(res.err), NIIF_WARNING)
		return
	}
	a.finishSelectionInjection(req, res.text, res.tokens)
}

// pasteAndRestore writes translation to the clipboard, sends Ctrl+V to the
// current foreground window, and restores the previous clipboard text after
// the paste has been consumed.
func (a *App) pasteAndRestore(translation, restoreText string, restoreHad bool) bool {
	if !clipboardSetText(a.hwnd, translation) {
		return false
	}
	sendVOK := sendCtrlV()
	if !sendVOK {
		if cur, had := clipboardGetText(a.hwnd); had && cur == translation && restoreHad {
			clipboardSetText(a.hwnd, restoreText)
		}
		return false
	}
	pumpFor(120 * time.Millisecond)
	cur, had := clipboardGetText(a.hwnd)
	if had && cur == translation && restoreHad {
		if a.clipRestore != nil {
			a.clipRestore.restore(restoreText)
		} else {
			clipboardSetText(a.hwnd, restoreText)
		}
	}
	return true
}

func (a *App) finishLocalSelection(fg HWND, copiedRaw string, plan core.Plan, original, restoreText string, restoreHad bool) {
	if getForegroundWindow() != fg || !isWindow(fg) {
		a.restoreCopiedClipboard(copiedRaw, restoreText, restoreHad)
		a.showBalloon("未自动替换", "翻译完成，但焦点已切换，已取消替换。", NIIF_INFO)
		return
	}
	if !a.pasteAndRestore(plan.Local, restoreText, restoreHad) {
		clipboardSetText(a.hwnd, plan.Local)
		a.showBalloon("注入失败",
			"无法向目标窗口发送粘贴按键，目标程序可能以管理员身份运行。译文已复制到剪贴板，可手动粘贴。", NIIF_WARNING)
		return
	}
	a.addRecord(original, plan.Local, plan.Direction, true, 0)
}

func (a *App) finishSelectionInjection(req *pendingReq, translation string, tokens int) {
	if !isWindow(req.target) || getForegroundWindow() != req.target {
		a.restoreCopiedClipboard(req.copiedRaw, req.restoreText, req.restoreHad)
		a.showBalloon("未自动替换", "翻译完成，但当前窗口已切换，已取消替换。", NIIF_INFO)
		return
	}
	if !a.pasteAndRestore(translation, req.restoreText, req.restoreHad) {
		clipboardSetText(a.hwnd, translation)
		a.showBalloon("注入失败",
			"无法向目标窗口发送粘贴按键，目标程序可能以管理员身份运行。译文已复制到剪贴板，可手动粘贴。", NIIF_WARNING)
		return
	}
	a.addRecord(req.input, translation, req.dir, false, tokens)
}
