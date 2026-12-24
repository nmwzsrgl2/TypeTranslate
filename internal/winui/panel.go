package winui

import (
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"typetranslate/internal/core"
)

const panelClassName = "TypeTranslatePanelWnd"

const (
	panelLogicalW = 420
	panelLogicalH = 620
)

const (
	pctrlNone = iota
	pctrlClose
	pctrlPrice
)

const (
	panelRowLogicalH = 62
	panelRowLogicalG = 8
)

var (
	panelClassOnce sync.Once
	panelClassErr  error
	panelWndProc   = syscall.NewCallback(panelWndProcFn)
)

func registerPanelClass() error {
	panelClassOnce.Do(func() {
		classPtr := utf16Ptr(panelClassName)
		wc := WNDCLASSEXW{
			Style:         CS_DROPSHADOW,
			LpfnWndProc:   panelWndProc,
			HInstance:     hinstance(),
			HbrBackground: 0,
			LpszClassName: classPtr,
		}
		if registerClassEx(&wc) == 0 {
			panelClassErr = fmt.Errorf("注册统计面板窗口类失败")
		}
		runtime.KeepAlive(classPtr)
	})
	return panelClassErr
}

type panelWindow struct {
	app  *App
	hwnd HWND
	gs   *glassSurface
	w, h int

	visible bool
	closed  bool

	priceField fieldState
	focus      int
	hover      int
	pressed    int
	dragging   bool
	tracking   bool

	scroll    int
	maxScroll int

	rectClose iRect
	rectPrice iRect
	listRect  iRect

	pxTitle      int
	pxLabel      int
	pxInput      int
	pxSmall      int
	pxBig        int
	pxCard       int
	radiusCard   int
	radiusField  int
	radiusBtn    int
	rowH, rowGap int
	card1, card2 iRect
}

func newPanelWindow(a *App) (*panelWindow, error) {
	if err := registerPanelClass(); err != nil {
		return nil, err
	}
	p := &panelWindow{
		app:         a,
		focus:       pctrlNone,
		hover:       pctrlNone,
		pressed:     pctrlNone,
		pxTitle:     sci(16),
		pxLabel:     sci(13),
		pxInput:     sci(14),
		pxSmall:     sci(12),
		pxBig:       sci(26),
		pxCard:      sci(26),
		radiusCard:  sci(16),
		radiusField: sci(12),
		radiusBtn:   sci(12),
		rowH:        sci(panelRowLogicalH),
		rowGap:      sci(panelRowLogicalG),
	}
	p.w, p.h = sci(panelLogicalW), sci(panelLogicalH)
	p.priceField = newField(12, "0.00")
	p.priceField.numeric = true
	p.priceField.prefix = "¥"
	p.priceField.setText(formatPrice(a.cfg.PricePerMillion))

	margin := sci(24)
	top := sci(64)
	cardH := sci(96)
	gap := sci(12)
	cardW := (p.w - 2*margin - gap) / 2
	p.card1 = iRect{margin, top, cardW, cardH}
	p.card2 = iRect{margin + cardW + gap, top, cardW, cardH}

	priceY := sci(174)
	priceH := sci(40)
	priceW := sci(128)
	p.rectPrice = iRect{p.w - margin - priceW, priceY, priceW, priceH}

	listTop := sci(256)
	listBottom := p.h - sci(22)
	p.listRect = iRect{margin, listTop, p.w - 2*margin, listBottom - listTop}

	closeR := sci(14)
	cx := p.w - margin - closeR
	cy := sci(32)
	p.rectClose = iRect{cx - closeR - sci(2), cy - closeR - sci(2), closeR*2 + sci(4), closeR*2 + sci(4)}

	hwnd := createWindowEx(WS_EX_LAYERED|WS_EX_TOOLWINDOW|WS_EX_TOPMOST, panelClassName, "TypeTranslate", WS_POPUP,
		0, 0, p.w, p.h, 0, 0, a.hInst, unsafe.Pointer(p))
	if hwnd == 0 {
		return nil, fmt.Errorf("创建统计面板失败")
	}
	p.hwnd = hwnd
	p.gs = newGlassSurface(hwnd, p.w, p.h)
	applyAcrylic(hwnd, glassAccentColor)
	pSetTimer.Call(uintptr(hwnd), 1, 530, 0)
	return p, nil
}

func (p *panelWindow) show() {
	if p == nil || p.closed || p.hwnd == 0 {
		return
	}
	// Place near the cursor inside the monitor work area.
	pt := getCursorPos()
	wa := getMonitorWorkArea(pt)
	margin := sci(12)
	x := int(pt.X) + sci(14)
	y := int(pt.Y) + sci(16)
	if x+p.w > int(wa.Right)-margin {
		x = int(pt.X) - p.w - sci(14)
	}
	if y+p.h > int(wa.Bottom)-margin {
		y = int(wa.Bottom) - margin - p.h
	}
	if x < int(wa.Left)+margin {
		x = int(wa.Left) + margin
	}
	if y < int(wa.Top)+margin {
		y = int(wa.Top) + margin
	}
	p.visible = true
	p.scroll = 0
	p.focus = pctrlNone
	p.hover = pctrlNone
	p.pressed = pctrlNone
	p.priceField.setText(formatPrice(p.app.cfg.PricePerMillion))
	p.redraw()
	setWindowPos(p.hwnd, HWND_TOPMOST, x, y, 0, 0, SWP_NOSIZE)
	p.refreshMaxScroll()
	p.redraw()
	showWindow(p.hwnd, SW_SHOW)
	forceForeground(p.hwnd)
}

func (p *panelWindow) hide() {
	if p == nil || p.closed {
		return
	}
	if p.focus == pctrlPrice {
		p.commitPrice()
	}
	if p.dragging {
		p.dragging = false
		releaseMouse()
	}
	p.closeEditor()
	p.visible = false
	p.hover = pctrlNone
	p.pressed = pctrlNone
	showWindow(p.hwnd, SW_HIDE)
}

func (p *panelWindow) closeEditor() {
	if p.focus == pctrlPrice {
		p.commitPrice()
	}
	p.focus = pctrlNone
	p.hover = pctrlNone
}

func (p *panelWindow) destroy() {
	if p == nil || p.closed {
		return
	}
	p.closed = true
	p.visible = false
	if p.hwnd != 0 {
		destroyWindow(p.hwnd)
	}
}

func (p *panelWindow) setPriceTextFromConfig() {
	p.priceField.setText(formatPrice(p.app.cfg.PricePerMillion))
}

// commitPrice parses the price field and persists it through the app. Invalid
// input simply reverts to the current value.
func (p *panelWindow) commitPrice() {
	txt := strings.TrimSpace(p.priceField.text())
	if txt == "" {
		txt = "0"
	}
	v, err := strconv.ParseFloat(txt, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		p.setPriceTextFromConfig()
		return
	}
	if v != p.app.cfg.PricePerMillion {
		if err := p.app.applyPrice(v); err != nil {
			p.app.showBalloon("保存设置失败", err.Error(), NIIF_WARNING)
		}
	}
	p.setPriceTextFromConfig()
}

func (p *panelWindow) refreshMaxScroll() {
	n := len(p.app.stats.records)
	content := 0
	if n > 0 {
		content = n*p.rowH + (n-1)*p.rowGap
	}
	maxScroll := content - p.listRect.h
	if maxScroll < 0 {
		maxScroll = 0
	}
	p.maxScroll = maxScroll
	if p.scroll > p.maxScroll {
		p.scroll = p.maxScroll
	}
	if p.scroll < 0 {
		p.scroll = 0
	}
}

func (p *panelWindow) refresh() {
	if p == nil || p.closed || !p.visible {
		return
	}
	p.refreshMaxScroll()
	p.redraw()
}

func (p *panelWindow) redraw() {
	if p == nil || p.closed || p.hwnd == 0 || p.gs == nil {
		return
	}
	p.render()
	p.gs.present()
}

func (p *panelWindow) hitTest(x, y int) int {
	if (iRect{p.rectClose.x - sci(2), p.rectClose.y - sci(2), p.rectClose.w + sci(4), p.rectClose.h + sci(4)}).contains(x, y) {
		return pctrlClose
	}
	if p.rectPrice.contains(x, y) {
		return pctrlPrice
	}
	return pctrlNone
}

func (p *panelWindow) cursorForHit(hit int) int {
	switch hit {
	case pctrlClose:
		return cursorHand
	case pctrlPrice:
		return cursorIBeam
	}
	return cursorArrow
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

func (p *panelWindow) render() {
	cv := p.gs.cv
	cv.reset()
	paintGlassBase(cv, scf(18))
	margin := sci(24)

	// Header.
	drawTextVCenter(cv, "翻译统计", margin, sci(14), sci(36), p.pxTitle, 700, colText, 1)
	cb := p.rectClose
	drawCloseButton(cv, cb.x+cb.w/2, cb.y+cb.h/2, cb.w/2, p.hover == pctrlClose, p.pressed == pctrlClose)

	st := &p.app.stats
	price := p.app.cfg.PricePerMillion

	// Summary cards.
	drawSummaryCard(cv, p.card1, "总 Tokens", formatTokens(st.totalTokens), p.pxSmall, p.pxCard, p.radiusCard)
	drawSummaryCard(cv, p.card2, "总花费", formatCost(st.cost(price)), p.pxSmall, p.pxCard, p.radiusCard)

	// Price row.
	drawTextVCenter(cv, "每百万 Tokens 单价", margin, p.rectPrice.y, p.rectPrice.h, p.pxLabel, 400, colTextSecondary, 1)
	drawField(cv, p.rectPrice, &p.priceField, p.focus == pctrlPrice, p.hover == pctrlPrice, p.radiusField, p.pxInput)

	// Summary line.
	line := fmt.Sprintf("共 %d 次翻译 · 词库 %d · 大模型 %d", st.totalCount, st.localCount, st.llmCount)
	drawTextVCenter(cv, line, margin, sci(222), sci(24), p.pxSmall, 400, colTextMuted, 1)

	// Record list.
	cv.setClip(p.listRect)
	listY := p.listRect.y - p.scroll
	if len(st.records) == 0 {
		empty := p.listRect
		cv.fillRoundRect(float64(empty.x), float64(empty.y), float64(empty.w), float64(empty.h), float64(p.radiusCard), 0xFFFFFF, 0.30)
		cv.strokeRoundRect(float64(empty.x)+0.75, float64(empty.y)+0.75, float64(empty.w)-1.5, float64(empty.h)-1.5, float64(p.radiusCard)-0.75, 1.0, 0xFFFFFF, 0.55)
		drawTextCenterBlock(cv, "暂无翻译记录", empty.x, empty.y, empty.w, empty.h, p.pxInput, 400, colTextMuted, 1)
	} else {
		for i := range st.records {
			rec := &st.records[i]
			rowY := listY + i*(p.rowH+p.rowGap)
			if rowY+p.rowH < p.listRect.y-sci(2) || rowY > p.listRect.bottom()+sci(2) {
				continue
			}
			p.drawRecord(cv, rec, rowY, price)
		}
	}
	cv.resetClip()

	// Scrollbar.
	if p.maxScroll > 0 {
		trackX := p.w - margin + sci(6)
		trackW := sci(4)
		cv.fillRoundRect(float64(trackX), float64(p.listRect.y), float64(trackW), float64(p.listRect.h), float64(trackW)/2, 0x64748B, 0.14)
		n := len(st.records)
		content := n*p.rowH + (n-1)*p.rowGap
		thumbH := p.listRect.h * p.listRect.h / content
		if thumbH < sci(30) {
			thumbH = sci(30)
		}
		if thumbH > p.listRect.h {
			thumbH = p.listRect.h
		}
		thumbY := p.listRect.y
		if p.maxScroll > 0 {
			thumbY += (p.listRect.h - thumbH) * p.scroll / p.maxScroll
		}
		cv.fillRoundRect(float64(trackX), float64(thumbY), float64(trackW), float64(thumbH), float64(trackW)/2, 0x64748B, 0.42)
	}
}

func drawSummaryCard(cv *canvas, r iRect, label, value string, pxLabel, pxValue, radius int) {
	cv.fillRoundRect(float64(r.x), float64(r.y), float64(r.w), float64(r.h), float64(radius), 0xFFFFFF, 0.44)
	cv.strokeRoundRect(float64(r.x)+0.75, float64(r.y)+0.75, float64(r.w)-1.5, float64(r.h)-1.5, float64(radius)-0.75, 1.0, 0xFFFFFF, 0.75)
	pad := int(float64(pxValue) * 0.62)
	drawTextVCenter(cv, label, r.x+pad, r.y+int(float64(r.h)*0.12), int(float64(r.h)*0.30), pxLabel, 400, colTextMuted, 1)
	valPx := pxValue
	// Shrink the value font if it would overflow the card.
	for valPx > pxLabel && textWidth(value, valPx, 700) > r.w-2*pad {
		valPx -= 2
	}
	drawText(cv, value, r.x+pad, r.y+int(float64(r.h)*0.46), valPx, 700, colText, 1)
}

func (p *panelWindow) drawRecord(cv *canvas, rec *translationRecord, rowY int, price float64) {
	r := iRect{p.listRect.x, rowY, p.listRect.w, p.rowH}
	cv.fillRoundRect(float64(r.x), float64(r.y), float64(r.w), float64(r.h), float64(p.radiusCard), 0xFFFFFF, 0.42)
	cv.strokeRoundRect(float64(r.x)+0.75, float64(r.y)+0.75, float64(r.w)-1.5, float64(r.h)-1.5, float64(p.radiusCard)-0.75, 1.0, 0xFFFFFF, 0.65)

	barCol := uint32(0x94A3B8)
	if !rec.local {
		barCol = colAccent
	}
	barX := r.x + sci(14)
	barY := r.y + sci(16)
	cv.fillRoundRect(float64(barX), float64(barY), float64(sci(3)), float64(r.h-sci(32)), float64(sci(1.5)), barCol, 0.90)

	left := r.x + sci(26)
	right := r.right() - sci(14)
	firstY := r.y + sci(10)
	secondY := r.y + sci(32)

	timeStr := rec.at.Format("15:04")
	tw := textWidth(timeStr, p.pxSmall, 400)
	drawText(cv, timeStr, right-tw, firstY+sci(1), p.pxSmall, 400, colPlaceholder, 1)

	origMax := right - tw - sci(8) - left
	drawTextClipped(cv, ellipsizeText(rec.original, origMax, p.pxInput, 600), left, firstY-sci(1), p.pxInput, 600, colText, 1, left, right-tw-sci(8))

	var meta string
	if rec.local {
		meta = "词库"
	} else if rec.tokens > 0 {
		meta = fmt.Sprintf("%s tok · %s", formatTokens(rec.tokens), formatCost(recordCost(rec.tokens, price)))
	} else {
		meta = "大模型"
	}
	mw := textWidth(meta, p.pxSmall, 400)
	drawText(cv, meta, right-mw, secondY+sci(1), p.pxSmall, 400, colTextMuted, 1)

	transMax := right - mw - sci(8) - left
	drawTextClipped(cv, ellipsizeText(rec.translated, transMax, p.pxLabel, 400), left, secondY+sci(1), p.pxLabel, 400, colTextSecondary, 1, left, right-mw-sci(8))
}

// ---------------------------------------------------------------------------
// Window procedure
// ---------------------------------------------------------------------------

func panelOf(hwnd HWND) *panelWindow {
	p := getWindowLongPtr(hwnd, GWLP_USERDATA)
	if p == 0 {
		return nil
	}
	return (*panelWindow)(unsafe.Pointer(p))
}

func panelWndProcFn(hwnd HWND, msg uint32, wp, lp uintptr) uintptr {
	if msg == WM_NCCREATE {
		cs := (*CREATESTRUCT)(unsafe.Pointer(lp))
		p := (*panelWindow)(cs.LpCreateParams)
		if p != nil {
			p.hwnd = hwnd
		}
		setWindowLongPtr(hwnd, GWLP_USERDATA, uintptr(unsafe.Pointer(p)))
	} else if msg == WM_NCDESTROY {
		setWindowLongPtr(hwnd, GWLP_USERDATA, 0)
	}
	p := panelOf(hwnd)
	if p == nil {
		return defWindowProc(hwnd, msg, wp, lp)
	}

	switch msg {
	case WM_ERASEBKGND:
		return 1
	case WM_PAINT:
		var ps PAINTSTRUCT
		pBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		pEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		p.redraw()
		return 0
	case WM_TIMER:
		if wp == 1 && p.focus == pctrlPrice {
			p.priceField.blink = !p.priceField.blink
			p.redraw()
		}
		return 0
	case WM_SETCURSOR:
		x, y := cursorInClient(hwnd)
		setCursorShape(p.cursorForHit(p.hitTest(x, y)))
		return 1
	case WM_MOUSEMOVE:
		x, y := int(int16FromLParam(lp)), int(int16(hiWord(lp)))
		if !p.tracking {
			p.tracking = true
			trackMouseLeave(hwnd)
		}
		if p.dragging && p.focus == pctrlPrice {
			idx := p.priceField.indexAtX(x, p.rectPrice.x+p.pxInput+pricePrefixWidth(p, p.pxInput), p.pxInput, 400)
			p.priceField.moveCaretTo(idx, true)
			p.priceField.blink = true
			p.redraw()
			return 0
		}
		hit := p.hitTest(x, y)
		if hit != p.hover {
			p.hover = hit
			p.redraw()
		}
		return 0
	case WM_MOUSELEAVE:
		p.tracking = false
		if p.hover != pctrlNone {
			p.hover = pctrlNone
			p.redraw()
		}
		return 0
	case WM_LBUTTONDOWN:
		x, y := int(int16FromLParam(lp)), int(int16(hiWord(lp)))
		hit := p.hitTest(x, y)
		p.pressed = hit
		switch hit {
		case pctrlClose:
			p.hide()
			return 0
		case pctrlPrice:
			p.focus = pctrlPrice
			textX := p.rectPrice.x + p.pxInput + pricePrefixWidth(p, p.pxInput)
			idx := p.priceField.indexAtX(x, textX, p.pxInput, 400)
			p.priceField.moveCaretTo(idx, keyDownState(VK_SHIFT))
			p.priceField.blink = true
			p.dragging = true
			captureMouse(hwnd)
		default:
			if y < sci(56) {
				beginWindowDrag(hwnd)
				return 0
			}
			p.closeEditor()
		}
		p.redraw()
		return 0
	case WM_LBUTTONUP:
		p.pressed = pctrlNone
		if p.dragging {
			p.dragging = false
			releaseMouse()
		}
		p.redraw()
		return 0
	case WM_MOUSEWHEEL:
		delta := int(int16(hiWord(wp)))
		if p.maxScroll > 0 && delta != 0 {
			p.scroll -= delta / 120 * (p.rowH + p.rowGap)
			if p.scroll < 0 {
				p.scroll = 0
			}
			if p.scroll > p.maxScroll {
				p.scroll = p.maxScroll
			}
			p.redraw()
		}
		return 0
	case WM_CHAR:
		if p.focus == pctrlPrice {
			r := rune(wp)
			if r >= 32 && r != 127 {
				if p.priceField.insertRunes([]rune{r}) {
					p.priceField.blink = true
					p.redraw()
				}
			}
		}
		return 0
	case WM_KEYDOWN:
		vk := wp
		if p.focus == pctrlPrice {
			ctrl := keyDownState(VK_CONTROL) || keyDownState(VK_LCONTROL) || keyDownState(VK_RCONTROL)
			shift := keyDownState(VK_SHIFT) || keyDownState(VK_LSHIFT) || keyDownState(VK_RSHIFT)
			switch vk {
			case VK_RETURN:
				p.commitPrice()
				p.focus = pctrlNone
				p.redraw()
				return 0
			case VK_ESCAPE:
				p.hide()
				return 0
			case VK_TAB:
				p.commitPrice()
				p.focus = pctrlNone
				p.dragging = false
				p.redraw()
				return 0
			}
			if p.priceField.handleKey(hwnd, vk, ctrl, shift) {
				p.priceField.blink = true
				p.redraw()
			}
			return 0
		}
		if vk == VK_ESCAPE {
			p.hide()
		}
		return 0
	case WM_ACTIVATE:
		if loWord16(wp) == WA_INACTIVE {
			if p.dragging {
				p.dragging = false
				releaseMouse()
			}
			p.pressed = pctrlNone
			if p.focus == pctrlPrice {
				p.commitPrice()
				p.focus = pctrlNone
				p.redraw()
			}
		}
		return 0
	case WM_CLOSE:
		p.hide()
		return 0
	case WM_DESTROY:
		pKillTimer.Call(uintptr(hwnd), 1)
		if p.gs != nil {
			p.gs.destroy()
			p.gs = nil
		}
		return 0
	}
	return defWindowProc(hwnd, msg, wp, lp)
}

func pricePrefixWidth(p *panelWindow, fontPx int) int {
	if p.priceField.prefix == "" {
		return 0
	}
	return textWidth(p.priceField.prefix, fontPx, 400) + int(float64(fontPx)*0.35)
}

// ---------------------------------------------------------------------------
// App integration
// ---------------------------------------------------------------------------

func (a *App) openPanel() {
	if a.panel == nil || a.panel.closed {
		p, err := newPanelWindow(a)
		if err != nil {
			a.showBalloon("打开统计面板失败", err.Error(), NIIF_WARNING)
			return
		}
		a.panel = p
	}
	a.panel.show()
}

func (a *App) applyPrice(v float64) error {
	newCfg := a.cfg
	newCfg.PricePerMillion = v
	if err := core.SaveConfig(a.cfgPath, newCfg); err != nil {
		return err
	}
	a.cfg = newCfg
	return nil
}

// notifyStatsChanged refreshes the panel if it is currently visible.
func (a *App) notifyStatsChanged() {
	if a.panel != nil && a.panel.visible {
		a.panel.refresh()
	}
}
