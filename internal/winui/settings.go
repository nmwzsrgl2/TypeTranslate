package winui

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"typetranslate/internal/core"
)

const settingsClassName = "TypeTranslateSettingsWnd"

const (
	statusInfo = iota
	statusOK
	statusError
)

const (
	ctrlNone = iota
	ctrlClose
	ctrlURL
	ctrlKey
	ctrlModel
	ctrlHotkey
	ctrlToggle
	ctrlTest
	ctrlSave
)

const (
	settingsLogicalW = 560
	settingsLogicalH = 506
)

var (
	settingsClassOnce sync.Once
	settingsClassErr  error
	settingsWndProc   = syscall.NewCallback(settingsWndProcFn)
)

func registerSettingsClass() error {
	settingsClassOnce.Do(func() {
		classPtr := utf16Ptr(settingsClassName)
		wc := WNDCLASSEXW{
			Style:         0,
			LpfnWndProc:   settingsWndProc,
			HInstance:     hinstance(),
			HbrBackground: 0,
			LpszClassName: classPtr,
		}
		if registerClassEx(&wc) == 0 {
			settingsClassErr = fmt.Errorf("注册设置窗口类失败")
		}
		runtime.KeepAlive(classPtr)
	})
	return settingsClassErr
}

type settingsWindow struct {
	app  *App
	hwnd HWND
	gs   *glassSurface

	fURL      fieldState
	fKey      fieldState
	fModel    fieldState
	autoStart bool

	pendingHotkey core.Hotkey
	recording     bool

	focus     int
	hover     int
	pressed   int
	dragField int
	tracking  bool

	status     string
	statusKind int

	testPending bool
	testSeq     uint64
	closed      bool

	// Physical pixel geometry.
	rectClose  iRect
	rectURL    iRect
	rectKey    iRect
	rectModel  iRect
	rectHotkey iRect
	rectToggle iRect
	rectTest   iRect
	rectSave   iRect

	pxTitle     int
	pxLabel     int
	pxInput     int
	pxSmall     int
	pxIcon      int
	radiusField int
	radiusBtn   int
	w, h        int
}

func newSettingsWindow(a *App) (*settingsWindow, error) {
	if err := registerSettingsClass(); err != nil {
		return nil, err
	}
	s := &settingsWindow{
		app:           a,
		pendingHotkey: a.hotkey,
		autoStart:     a.cfg.AutoStart,
		focus:         ctrlNone,
		hover:         ctrlNone,
		pressed:       ctrlNone,
		dragField:     ctrlNone,
		statusKind:    statusInfo,
	}
	s.w, s.h = sci(settingsLogicalW), sci(settingsLogicalH)
	s.pxTitle = sci(16)
	s.pxLabel = sci(13)
	s.pxInput = sci(14)
	s.pxSmall = sci(12)
	s.pxIcon = sci(15)
	s.radiusField = sci(12)
	s.radiusBtn = sci(12)

	s.fURL = newField(1000, "https://api.deepseek.com/chat/completions")
	s.fURL.setText(a.cfg.APIURL)
	s.fKey = newField(500, "sk-...")
	s.fKey.password = true
	s.fKey.setText(a.cfg.APIKey)
	s.fModel = newField(200, "deepseek-chat")
	s.fModel.setText(a.cfg.Model)

	margin := sci(28)
	inputX := sci(140)
	inputW := s.w - margin - inputX
	inputH := sci(44)
	row1, row2, row3 := sci(80), sci(136), sci(192)
	row4, row5 := sci(266), sci(322)

	s.rectURL = iRect{inputX, row1, inputW, inputH}
	s.rectKey = iRect{inputX, row2, inputW, inputH}
	s.rectModel = iRect{inputX, row3, inputW, inputH}
	s.rectHotkey = iRect{inputX, row4, sci(220), inputH}
	toggleW, toggleH := sci(46), sci(26)
	s.rectToggle = iRect{inputX, row5 + (inputH-toggleH)/2, toggleW, toggleH}

	btnH := sci(42)
	btnY := sci(434)
	saveW := sci(104)
	testW := sci(116)
	s.rectSave = iRect{s.w - margin - saveW, btnY, saveW, btnH}
	s.rectTest = iRect{s.rectSave.x - sci(12) - testW, btnY, testW, btnH}

	closeR := sci(14)
	cx := s.w - margin - closeR
	cy := sci(30)
	s.rectClose = iRect{cx - closeR - sci(2), cy - closeR - sci(2), closeR*2 + sci(4), closeR*2 + sci(4)}

	wa := getMonitorWorkArea(POINT{})
	x := int(wa.Left) + (int(wa.Right-wa.Left)-s.w)/2
	y := int(wa.Top) + (int(wa.Bottom-wa.Top)-s.h)/3
	hwnd := createWindowEx(WS_EX_LAYERED|WS_EX_TOOLWINDOW, settingsClassName, "TypeTranslate", WS_POPUP,
		x, y, s.w, s.h, 0, 0, a.hInst, unsafe.Pointer(s))
	if hwnd == 0 {
		return nil, fmt.Errorf("创建设置窗口失败")
	}
	s.hwnd = hwnd
	s.gs = newGlassSurface(hwnd, s.w, s.h)
	applyAcrylic(hwnd, glassAccentColor)
	pSetTimer.Call(uintptr(hwnd), 1, 530, 0)
	return s, nil
}

func (s *settingsWindow) fieldByCtrl(id int) *fieldState {
	switch id {
	case ctrlURL:
		return &s.fURL
	case ctrlKey:
		return &s.fKey
	case ctrlModel:
		return &s.fModel
	}
	return nil
}

func (s *settingsWindow) fieldTextX(id int) int {
	r := s.rectURL
	switch id {
	case ctrlKey:
		r = s.rectKey
	case ctrlModel:
		r = s.rectModel
	}
	return r.x + s.pxInput
}

func (s *settingsWindow) show() {
	if strings.TrimSpace(s.app.cfg.APIKey) == "" {
		s.focus = ctrlKey
	} else {
		s.focus = ctrlURL
	}
	s.fKey.blink, s.fURL.blink, s.fModel.blink = true, true, true
	showWindow(s.hwnd, SW_SHOW)
	s.redraw()
	forceForeground(s.hwnd)
	s.redraw()
}

func (s *settingsWindow) setStatus(text string, kind int) {
	s.status = text
	s.statusKind = kind
	s.redraw()
}

func (s *settingsWindow) redraw() {
	if s == nil || s.closed || s.hwnd == 0 || s.gs == nil {
		return
	}
	s.render()
	s.gs.present()
}

func (s *settingsWindow) readFields() (url, key, model string) {
	return strings.TrimSpace(s.fURL.text()),
		strings.TrimSpace(s.fKey.text()),
		strings.TrimSpace(s.fModel.text())
}

func validateFields(url, key, model string, forTest bool) string {
	if url == "" {
		if forTest {
			return "请先填写 API 地址"
		}
		return ""
	}
	lower := strings.ToLower(url)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return "API 地址需以 http:// 或 https:// 开头"
	}
	if model == "" {
		return "请填写模型名称"
	}
	return ""
}

func (s *settingsWindow) focusFieldForError(msg string) {
	switch {
	case strings.Contains(msg, "API 地址"):
		s.focus = ctrlURL
	case strings.Contains(msg, "模型"):
		s.focus = ctrlModel
	case strings.Contains(msg, "Key"):
		s.focus = ctrlKey
	}
}

func (s *settingsWindow) onTest() {
	if s.testPending {
		return
	}
	url, key, model := s.readFields()
	if msg := validateFields(url, key, model, true); msg != "" {
		s.setStatus(msg, statusError)
		s.focusFieldForError(msg)
		s.redraw()
		return
	}
	s.testPending = true
	s.testSeq++
	seq := s.testSeq
	s.setStatus("正在测试连接…", statusInfo)
	cfg := core.LLMConfig{APIURL: url, APIKey: key, Model: model}
	hwnd := s.hwnd
	app := s.app
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		dur, err := app.llm.TestConnection(ctx, cfg)
		app.mu.Lock()
		app.testResult = testOutcome{dur: dur, err: err}
		app.testResultSeq = seq
		app.mu.Unlock()
		postMessage(hwnd, wmAppTestDone, uintptr(seq), 0)
	}()
}

func (s *settingsWindow) onTestDone(seq uint64) {
	if s.closed || !s.testPending || seq != s.testSeq {
		return
	}
	s.testPending = false
	s.app.mu.Lock()
	res := s.app.testResult
	gotSeq := s.app.testResultSeq
	s.app.mu.Unlock()
	if gotSeq != seq {
		s.redraw()
		return
	}
	if res.err != nil {
		s.setStatus("连接失败："+core.UserMessage(res.err), statusError)
		return
	}
	s.setStatus(fmt.Sprintf("连接成功，耗时 %d 毫秒", res.dur.Milliseconds()), statusOK)
}

func (s *settingsWindow) onSave() {
	url, key, model := s.readFields()
	if msg := validateFields(url, key, model, false); msg != "" {
		s.setStatus(msg, statusError)
		s.focusFieldForError(msg)
		s.redraw()
		return
	}
	newCfg := core.Config{
		APIURL:          url,
		APIKey:          key,
		Model:           model,
		Hotkey:          s.pendingHotkey.String(),
		AutoStart:       s.autoStart,
		PricePerMillion: s.app.cfg.PricePerMillion,
	}
	if err := s.app.applySettings(newCfg, s.pendingHotkey); err != nil {
		s.setStatus(err.Error(), statusError)
		return
	}
	s.app.closeSettings()
}

func (s *settingsWindow) moveFocus(shift bool) {
	order := []int{ctrlURL, ctrlKey, ctrlModel, ctrlHotkey}
	idx := -1
	for i, c := range order {
		if c == s.focus {
			idx = i
			break
		}
	}
	if idx < 0 {
		idx = 0
		if shift {
			idx = len(order) - 1
		}
	} else if shift {
		idx = (idx - 1 + len(order)) % len(order)
	} else {
		idx = (idx + 1) % len(order)
	}
	s.recording = false
	s.focus = order[idx]
	if f := s.fieldByCtrl(s.focus); f != nil {
		f.selectAll()
		f.blink = true
	} else if s.focus == ctrlHotkey {
		s.recording = true
	}
	s.redraw()
}

func (s *settingsWindow) hitTest(x, y int) int {
	padded := func(r iRect, pad int) iRect {
		return iRect{r.x - pad, r.y - pad, r.w + 2*pad, r.h + 2*pad}
	}
	switch {
	case padded(s.rectClose, sci(4)).contains(x, y):
		return ctrlClose
	case s.rectURL.contains(x, y):
		return ctrlURL
	case s.rectKey.contains(x, y):
		return ctrlKey
	case s.rectModel.contains(x, y):
		return ctrlModel
	case s.rectHotkey.contains(x, y):
		return ctrlHotkey
	case padded(s.rectToggle, sci(8)).contains(x, y):
		return ctrlToggle
	case s.rectTest.contains(x, y):
		return ctrlTest
	case s.rectSave.contains(x, y):
		return ctrlSave
	}
	return ctrlNone
}

func (s *settingsWindow) cursorForHit(hit int) int {
	switch hit {
	case ctrlClose, ctrlToggle, ctrlTest, ctrlSave, ctrlHotkey:
		return cursorHand
	case ctrlURL, ctrlKey, ctrlModel:
		return cursorIBeam
	}
	return cursorArrow
}

func keyDownState(vk int) bool {
	return uint16(getKeyState(vk))&0x8000 != 0
}

func currentModifierKeys() uint32 {
	mods := uint32(0)
	if keyDownState(VK_CONTROL) || keyDownState(VK_LCONTROL) || keyDownState(VK_RCONTROL) {
		mods |= MOD_CONTROL
	}
	if keyDownState(VK_MENU) || keyDownState(VK_LMENU) || keyDownState(VK_RMENU) {
		mods |= MOD_ALT
	}
	if keyDownState(VK_SHIFT) || keyDownState(VK_LSHIFT) || keyDownState(VK_RSHIFT) {
		mods |= MOD_SHIFT
	}
	if keyDownState(VK_LWIN) || keyDownState(VK_RWIN) {
		mods |= MOD_WIN
	}
	return mods
}

func loWord16(v uintptr) int { return int(v & 0xFFFF) }

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

func (s *settingsWindow) render() {
	cv := s.gs.cv
	cv.reset()
	paintGlassBase(cv, scf(18))
	margin := sci(28)

	iconRect := iRect{margin, sci(16), sci(28), sci(28)}
	cv.fillRoundRect(float64(iconRect.x), float64(iconRect.y), float64(iconRect.w), float64(iconRect.h), scf(8), colAccent, 1)
	drawTextCenterBlock(cv, "译", iconRect.x, iconRect.y, iconRect.w, iconRect.h, s.pxIcon, 700, colWhite, 1)
	drawTextVCenter(cv, "TypeTranslate", iconRect.right()+sci(12), iconRect.y, iconRect.h, s.pxTitle, 700, colText, 1)

	cb := s.rectClose
	drawCloseButton(cv, cb.x+cb.w/2, cb.y+cb.h/2, cb.w/2, s.hover == ctrlClose, s.pressed == ctrlClose)

	drawTextVCenter(cv, "API 地址", margin, s.rectURL.y, s.rectURL.h, s.pxLabel, 400, colTextSecondary, 1)
	drawTextVCenter(cv, "API Key", margin, s.rectKey.y, s.rectKey.h, s.pxLabel, 400, colTextSecondary, 1)
	drawTextVCenter(cv, "模型名称", margin, s.rectModel.y, s.rectModel.h, s.pxLabel, 400, colTextSecondary, 1)
	drawTextVCenter(cv, "翻译快捷键", margin, s.rectHotkey.y, s.rectHotkey.h, s.pxLabel, 400, colTextSecondary, 1)
	row5Top := s.rectToggle.y + s.rectToggle.h/2 - sci(22)
	drawTextVCenter(cv, "开机自动启动", margin, row5Top, sci(44), s.pxLabel, 400, colTextSecondary, 1)

	drawField(cv, s.rectURL, &s.fURL, s.focus == ctrlURL, s.hover == ctrlURL, s.radiusField, s.pxInput)
	drawField(cv, s.rectKey, &s.fKey, s.focus == ctrlKey, s.hover == ctrlKey, s.radiusField, s.pxInput)
	drawField(cv, s.rectModel, &s.fModel, s.focus == ctrlModel, s.hover == ctrlModel, s.radiusField, s.pxInput)

	hkFocus := s.focus == ctrlHotkey || s.recording
	drawFieldShell(cv, s.rectHotkey, hkFocus, s.hover == ctrlHotkey, s.radiusField)
	hkText := s.pendingHotkey.String()
	hkColor := uint32(colText)
	hkWeight := 600
	if s.recording {
		hkText = "按下新的快捷键"
		hkColor = colAccent
	}
	hkTh := textHeight(s.pxInput, 400)
	drawTextClipped(cv, hkText, s.rectHotkey.x+s.pxInput, s.rectHotkey.y+(s.rectHotkey.h-hkTh)/2, s.pxInput, hkWeight, hkColor, 1,
		s.rectHotkey.x+s.pxInput, s.rectHotkey.right()-s.pxInput)

	cv.fillRoundRect(float64(margin), float64(sci(254)), float64(s.w-2*margin), 1, 0.5, 0x64748B, 0.20)
	drawToggle(cv, s.rectToggle.x, s.rectToggle.y, s.rectToggle.w, s.rectToggle.h, s.autoStart, s.hover == ctrlToggle)
	cv.fillRoundRect(float64(margin), float64(sci(382)), float64(s.w-2*margin), 1, 0.5, 0x64748B, 0.20)

	if s.status != "" {
		col := uint32(colTextSecondary)
		switch s.statusKind {
		case statusOK:
			col = colSuccess
		case statusError:
			col = colDanger
		}
		statusW := s.rectTest.x - sci(16) - margin
		txt := ellipsizeText(s.status, statusW, s.pxLabel, 400)
		drawTextVCenter(cv, txt, margin, sci(392), sci(34), s.pxLabel, 400, col, 1)
	}

	drawButton(cv, s.rectTest, "测试连接", buttonSecondary, s.hover == ctrlTest, s.pressed == ctrlTest, s.testPending, false, s.radiusBtn, s.pxInput)
	drawButton(cv, s.rectSave, "保存", buttonPrimary, s.hover == ctrlSave, s.pressed == ctrlSave, false, false, s.radiusBtn, s.pxInput)
}

func drawFieldShell(cv *canvas, r iRect, focused, hover bool, radius int) {
	rad := float64(radius)
	if focused {
		cv.strokeRoundRect(float64(r.x)-3, float64(r.y)-3, float64(r.w)+6, float64(r.h)+6, rad+3, 3, colAccent, 0.16)
	}
	fillA := 0.60
	if hover {
		fillA = 0.70
	}
	if focused {
		fillA = 0.80
	}
	cv.fillRoundRect(float64(r.x), float64(r.y), float64(r.w), float64(r.h), rad, 0xFFFFFF, fillA)
	if focused {
		cv.strokeRoundRect(float64(r.x)+0.75, float64(r.y)+0.8, float64(r.w)-1.5, float64(r.h)-1.5, rad-0.75, 1.5, colAccent, 0.95)
	} else {
		cv.strokeRoundRect(float64(r.x)+0.75, float64(r.y)+0.8, float64(r.w)-1.5, float64(r.h)-1.5, rad-0.75, 1.0, 0x64748B, 0.24)
	}
}

// ---------------------------------------------------------------------------
// Window procedure and input handling
// ---------------------------------------------------------------------------

func settingsOf(hwnd HWND) *settingsWindow {
	p := getWindowLongPtr(hwnd, GWLP_USERDATA)
	if p == 0 {
		return nil
	}
	return (*settingsWindow)(unsafe.Pointer(p))
}

func settingsWndProcFn(hwnd HWND, msg uint32, wp, lp uintptr) uintptr {
	if msg == WM_NCCREATE {
		cs := (*CREATESTRUCT)(unsafe.Pointer(lp))
		s := (*settingsWindow)(cs.LpCreateParams)
		if s != nil {
			s.hwnd = hwnd
		}
		setWindowLongPtr(hwnd, GWLP_USERDATA, uintptr(unsafe.Pointer(s)))
	} else if msg == WM_NCDESTROY {
		setWindowLongPtr(hwnd, GWLP_USERDATA, 0)
	}
	s := settingsOf(hwnd)
	if s == nil {
		return defWindowProc(hwnd, msg, wp, lp)
	}

	switch msg {
	case WM_ERASEBKGND:
		return 1
	case WM_PAINT:
		var ps PAINTSTRUCT
		pBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		pEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		s.redraw()
		return 0
	case WM_TIMER:
		if wp == 1 {
			if f := s.fieldByCtrl(s.focus); f != nil {
				f.blink = !f.blink
				s.redraw()
			}
		}
		return 0
	case WM_SETCURSOR:
		x, y := cursorInClient(hwnd)
		setCursorShape(s.cursorForHit(s.hitTest(x, y)))
		return 1
	case WM_MOUSEMOVE:
		x, y := int(int16FromLParam(lp)), int(int16(hiWord(lp)))
		if !s.tracking {
			s.tracking = true
			trackMouseLeave(hwnd)
		}
		if s.dragField != ctrlNone {
			if f := s.fieldByCtrl(s.dragField); f != nil {
				idx := f.indexAtX(x, s.fieldTextX(s.dragField), s.pxInput, 400)
				f.moveCaretTo(idx, true)
				f.blink = true
				s.redraw()
			}
			return 0
		}
		hit := s.hitTest(x, y)
		if hit != s.hover {
			s.hover = hit
			s.redraw()
		}
		return 0
	case WM_MOUSELEAVE:
		s.tracking = false
		if s.hover != ctrlNone {
			s.hover = ctrlNone
			s.redraw()
		}
		return 0
	case WM_LBUTTONDOWN:
		x, y := int(int16FromLParam(lp)), int(int16(hiWord(lp)))
		hit := s.hitTest(x, y)
		s.pressed = hit
		switch hit {
		case ctrlClose:
			s.app.closeSettings()
			return 0
		case ctrlURL, ctrlKey, ctrlModel:
			s.focus = hit
			s.recording = false
			if f := s.fieldByCtrl(hit); f != nil {
				idx := f.indexAtX(x, s.fieldTextX(hit), s.pxInput, 400)
				f.moveCaretTo(idx, keyDownState(VK_SHIFT))
				f.blink = true
			}
			s.dragField = hit
			captureMouse(hwnd)
		case ctrlHotkey:
			s.focus = ctrlHotkey
			s.recording = true
			s.status = ""
		case ctrlToggle:
			s.autoStart = !s.autoStart
		case ctrlTest, ctrlSave:
		default:
			if y < sci(56) {
				beginWindowDrag(hwnd)
				return 0
			}
			s.focus = ctrlNone
			s.recording = false
			s.dragField = ctrlNone
		}
		s.redraw()
		return 0
	case WM_LBUTTONUP:
		x, y := int(int16FromLParam(lp)), int(int16(hiWord(lp)))
		hit := s.hitTest(x, y)
		was := s.pressed
		s.pressed = ctrlNone
		if s.dragField != ctrlNone {
			s.dragField = ctrlNone
			releaseMouse()
		}
		if was == ctrlTest && hit == ctrlTest {
			s.onTest()
		} else if was == ctrlSave && hit == ctrlSave {
			s.onSave()
		}
		s.redraw()
		return 0
	case WM_CHAR:
		if s.recording {
			return 0
		}
		if f := s.fieldByCtrl(s.focus); f != nil {
			r := rune(wp)
			if r >= 32 && r != 127 {
				if f.insertRunes([]rune{r}) {
					f.blink = true
					s.status = ""
					s.redraw()
				}
			}
		}
		return 0
	case WM_KEYDOWN:
		vk := wp
		if s.recording {
			if vk == VK_ESCAPE {
				s.recording = false
				s.status = ""
				s.redraw()
				return 0
			}
			if core.IsModifierVK(uint32(vk)) {
				return 0
			}
			mods := currentModifierKeys()
			hk, err := core.HotkeyFromCapture(mods, uint32(vk))
			if err != nil {
				s.status = err.Error() + "，请重试"
				s.statusKind = statusError
				s.redraw()
				return 0
			}
			s.pendingHotkey = hk
			s.recording = false
			s.status = "已录制快捷键 " + hk.String() + "，点击保存后生效"
			s.statusKind = statusInfo
			s.redraw()
			return 0
		}
		ctrl := keyDownState(VK_CONTROL) || keyDownState(VK_LCONTROL) || keyDownState(VK_RCONTROL)
		shift := keyDownState(VK_SHIFT) || keyDownState(VK_LSHIFT) || keyDownState(VK_RSHIFT)
		if f := s.fieldByCtrl(s.focus); f != nil {
			switch vk {
			case VK_TAB:
				s.moveFocus(shift)
				return 0
			case VK_RETURN:
				s.onSave()
				return 0
			case VK_ESCAPE:
				s.app.closeSettings()
				return 0
			}
			if f.handleKey(hwnd, vk, ctrl, shift) {
				f.blink = true
				s.redraw()
			}
			return 0
		}
		switch vk {
		case VK_TAB:
			s.moveFocus(shift)
		case VK_RETURN:
			s.onSave()
		case VK_ESCAPE:
			s.app.closeSettings()
		}
		return 0
	case wmAppTestDone:
		s.onTestDone(uint64(wp))
		return 0
	case WM_ACTIVATE:
		if loWord16(wp) == WA_INACTIVE {
			if s.dragField != ctrlNone {
				s.dragField = ctrlNone
				releaseMouse()
			}
			s.pressed = ctrlNone
		}
		return 0
	case WM_CLOSE:
		s.app.closeSettings()
		return 0
	case WM_DESTROY:
		pKillTimer.Call(uintptr(hwnd), 1)
		if s.gs != nil {
			s.gs.destroy()
			s.gs = nil
		}
		return 0
	}
	return defWindowProc(hwnd, msg, wp, lp)
}

// ---------------------------------------------------------------------------
// Lifecycle helpers used by App
// ---------------------------------------------------------------------------

func (a *App) openSettings() {
	if a.settings != nil && a.settings.hwnd != 0 && isWindow(a.settings.hwnd) && !a.settings.closed {
		forceForeground(a.settings.hwnd)
		return
	}
	s, err := newSettingsWindow(a)
	if err != nil {
		messageBox(a.hwnd, "打开设置窗口失败："+err.Error(), "TypeTranslate", MB_OK|MB_ICONERROR)
		return
	}
	a.settings = s
	if a.loadErr != nil {
		s.status = "配置文件读取失败，已使用默认设置：" + a.loadErr.Error()
		s.statusKind = statusError
		a.loadErr = nil
	}
	s.show()
}

func (a *App) closeSettings() {
	s := a.settings
	if s == nil {
		return
	}
	if s.closed {
		a.settings = nil
		return
	}
	s.closed = true
	a.settings = nil
	if s.hwnd != 0 {
		destroyWindow(s.hwnd)
	}
}
