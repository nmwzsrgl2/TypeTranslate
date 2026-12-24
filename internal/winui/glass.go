package winui

import (
	"runtime"
	"syscall"
	"unsafe"
)

// ---------------------------------------------------------------------------
// Glass surface: a layered window (UpdateLayeredWindow) with per-pixel alpha,
// optionally combined with the system acrylic blur behind translucent pixels.
// ---------------------------------------------------------------------------

var (
	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
)

type bitmapInfoHeader struct {
	size             uint32
	width, height    int32
	planes, bitCount uint16
	compression      uint32
	sizeImage        uint32
	xPels, yPels     int32
	clrUsed          uint32
	clrImportant     uint32
}

type dibitmapInfo struct {
	header bitmapInfoHeader
	colors [1]uint32
}

type iRect struct {
	x, y, w, h int
}

func (r iRect) right() int  { return r.x + r.w }
func (r iRect) bottom() int { return r.y + r.h }
func (r iRect) contains(x, y int) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

type glassSurface struct {
	hwnd HWND
	w, h int
	cv   *canvas
	dc   uintptr
	dib  uintptr
	bits uintptr
}

func newGlassSurface(hwnd HWND, w, h int) *glassSurface {
	g := &glassSurface{hwnd: hwnd, w: w, h: h, cv: newCanvas(w, h)}
	screen, _, _ := pGetDC.Call(0)
	if screen == 0 {
		return g
	}
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	pReleaseDC.Call(0, screen)
	if mem == 0 {
		return g
	}
	bi := dibitmapInfo{}
	bi.header.size = uint32(unsafe.Sizeof(bi.header))
	bi.header.width = int32(w)
	bi.header.height = -int32(h)
	bi.header.planes = 1
	bi.header.bitCount = 32
	dib, _, _ := pCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&g.bits)), 0, 0)
	if dib == 0 || g.bits == 0 {
		pDeleteDC.Call(mem)
		return g
	}
	pSelectObject.Call(mem, dib)
	g.dc = mem
	g.dib = dib
	return g
}

// present pushes the current canvas to the layered window.
func (g *glassSurface) present() {
	if g == nil || g.dc == 0 || g.hwnd == 0 {
		return
	}
	if len(g.cv.pix) != g.w*g.h*4 {
		return
	}
	bits := unsafe.Slice((*byte)(unsafe.Pointer(g.bits)), len(g.cv.pix))
	copy(bits, g.cv.pix)
	sz := struct{ x, y int32 }{int32(g.w), int32(g.h)}
	rc := getWindowRect(g.hwnd)
	dstPt := struct{ x, y int32 }{rc.Left, rc.Top}
	srcPt := struct{ x, y int32 }{0, 0}
	blend := [4]byte{0, 0, 255, 1} // AC_SRC_OVER, SourceConstantAlpha 255, AC_SRC_ALPHA
	// pptSrc must be non-NULL: with NULL the call reports success but leaves
	// the layered surface unchanged.
	pUpdateLayeredWindow.Call(uintptr(g.hwnd), 0, uintptr(unsafe.Pointer(&dstPt)), uintptr(unsafe.Pointer(&sz)), g.dc, uintptr(unsafe.Pointer(&srcPt)), 0, uintptr(unsafe.Pointer(&blend[0])), 2 /* ULW_ALPHA */)
}

func (g *glassSurface) destroy() {
	if g == nil {
		return
	}
	if g.dib != 0 {
		pDeleteObject.Call(g.dib)
		g.dib = 0
	}
	if g.dc != 0 {
		pDeleteDC.Call(g.dc)
		g.dc = 0
	}
	g.bits = 0
}

type accentPolicy struct {
	state, flags, color, animation uint32
}

type winCompAttrData struct {
	attribute int32
	data      unsafe.Pointer
	size      uintptr
}

// applyAcrylic enables the system acrylic backdrop for a layered window.
// gradientColor is 0xAABBGGRR (alpha is mostly ignored by the compositor).
func applyAcrylic(hwnd HWND, gradientColor uint32) {
	policy := accentPolicy{state: 4 /* ACCENT_ENABLE_ACRYLICBLURBEHIND */, flags: 2, color: gradientColor}
	data := winCompAttrData{attribute: 19 /* WCA_ACCENT_POLICY */, data: unsafe.Pointer(&policy), size: unsafe.Sizeof(policy)}
	pSetWindowCompositionAttribute.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&data)))
}

// glassAccentColor is the system blur tint used behind the translucent canvas.
const glassAccentColor = 0x50F3F5FA

// paintGlassBase fills the rounded window backdrop. Everything left
// transparent by the canvas remains fully transparent; translucent pixels
// reveal the acrylic blur.
func paintGlassBase(cv *canvas, radius float64) {
	w, h := float64(cv.w), float64(cv.h)
	cv.fillRoundRect(0, 0, w, h, radius, 0xFFFFFF, 0.56)
	cv.strokeRoundRect(0.6, 0.6, w-1.2, h-1.2, radius-0.6, 1.1, 0xFFFFFF, 0.85)
	cv.strokeRoundRect(1.4, 1.4, w-2.8, h-2.8, radius-1.4, 0.8, 0x64748B, 0.20)
}

// ---------------------------------------------------------------------------
// Mouse cursors / capture helpers
// ---------------------------------------------------------------------------

const (
	cursorArrow = iota
	cursorHand
	cursorIBeam
)

func setCursorShape(kind int) {
	id := uintptr(32512) // IDC_ARROW
	switch kind {
	case cursorHand:
		id = 32649 // IDC_HAND
	case cursorIBeam:
		id = 32513 // IDC_IBEAM
	}
	cur, _, _ := pLoadCursorW.Call(0, id)
	pSetCursor.Call(cur)
}

func scf(v float64) float64 { return v * dpiScale }
func sci(v float64) int     { return int(v*dpiScale + 0.5) }

var pScreenToClient = user32.NewProc("ScreenToClient")

// cursorInClient returns the cursor position in client coordinates.
func cursorInClient(hwnd HWND) (int, int) {
	pt := getCursorPos()
	pScreenToClient.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&pt)))
	return int(pt.X), int(pt.Y)
}

func captureMouse(hwnd HWND) {
	pSetCapture.Call(uintptr(hwnd))
}

func releaseMouse() {
	pReleaseCapture.Call()
}

type trackMouseEvent struct {
	size, flags uint32
	hwnd        HWND
	hoverTime   uint32
}

// trackMouseLeave asks Windows to post WM_MOUSELEAVE when the cursor exits hwnd.
func trackMouseLeave(hwnd HWND) {
	ev := trackMouseEvent{size: uint32(unsafe.Sizeof(trackMouseEvent{})), flags: 2 /* TME_LEAVE */, hwnd: hwnd}
	pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&ev)))
	runtime.KeepAlive(ev)
}

// beginWindowDrag hands the drag over to the system move loop.
func beginWindowDrag(hwnd HWND) {
	releaseMouse()
	pSendMessageW.Call(uintptr(hwnd), WM_NCLBUTTONDOWN, 2 /* HTCAPTION */, 0)
}

// ---------------------------------------------------------------------------
// Common control painting helpers (buttons, toggles, icons)
// ---------------------------------------------------------------------------

type buttonStyle int

const (
	buttonPrimary buttonStyle = iota
	buttonSecondary
)

func drawButton(cv *canvas, r iRect, label string, style buttonStyle, hovered, pressed, disabled, focused bool, radius, fontPx int) {
	alpha := 1.0
	if disabled {
		alpha = 0.45
	}
	switch style {
	case buttonPrimary:
		color := uint32(colAccent)
		if pressed {
			color = colAccentPressed
		} else if hovered {
			color = colAccentHover
		}
		cv.fillRoundRect(float64(r.x), float64(r.y), float64(r.w), float64(r.h), float64(radius), color, alpha)
		col := uint32(colWhite)
		drawTextCenter(cv, label, r.x+r.w/2, r.y+(r.h-textHeight(fontPx, 700))/2, fontPx, 700, col, alpha)
	default:
		fill := 0.55
		if pressed {
			fill = 0.74
		} else if hovered {
			fill = 0.78
		}
		cv.fillRoundRect(float64(r.x), float64(r.y), float64(r.w), float64(r.h), float64(radius), 0xFFFFFF, fill*alpha+0.0)
		border := uint32(0x94A3B8)
		borderA := 0.34
		if hovered || focused {
			border = colAccent
			borderA = 0.55
		}
		cv.strokeRoundRect(float64(r.x)+0.75, float64(r.y)+0.75, float64(r.w)-1.5, float64(r.h)-1.5, float64(radius)-0.75, 1.1, border, borderA*alpha)
		drawTextCenter(cv, label, r.x+r.w/2, r.y+(r.h-textHeight(fontPx, 700))/2, fontPx, 700, colText, alpha)
	}
}

func drawToggle(cv *canvas, x, y, w, h int, on, hovered bool) {
	track := uint32(0xCBD5E1)
	trackA := 0.75
	if on {
		track = colAccent
		trackA = 1.0
		if hovered {
			track = colAccentHover
		}
	} else if hovered {
		track = 0x94A3B8
		trackA = 0.85
	}
	cv.fillRoundRect(float64(x), float64(y), float64(w), float64(h), float64(h)/2, track, trackA)
	ks := float64(h) - 8
	kx := float64(x) + 4
	if on {
		kx = float64(x+w) - 4 - ks
	}
	// Subtle knob shadow.
	cv.fillCircle(kx+ks/2, float64(y)+float64(h)/2+1, ks/2, 0x0F172A, 0.16)
	cv.fillCircle(kx+ks/2, float64(y)+float64(h)/2, ks/2, 0xFFFFFF, 1)
}

func drawCloseIcon(cv *canvas, cx, cy int, size float64, color uint32, alpha float64) {
	s := size / 2
	cv.drawLine(float64(cx)-s, float64(cy)-s, float64(cx)+s, float64(cy)+s, 1.7, color, alpha)
	cv.drawLine(float64(cx)+s, float64(cy)-s, float64(cx)-s, float64(cy)+s, 1.7, color, alpha)
}

// drawCloseButton paints a round hover background and the close glyph.
func drawCloseButton(cv *canvas, cx, cy, radius int, hovered, pressed bool) {
	if hovered || pressed {
		a := 0.08
		if pressed {
			a = 0.14
		}
		cv.fillCircle(float64(cx), float64(cy), float64(radius), 0x0F172A, a)
	}
	drawCloseIcon(cv, cx, cy, float64(radius)*0.62, colTextSecondary, 1)
}

// formatThousands formats n with comma group separators.
func formatThousands(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	digits := make([]byte, 0, 12)
	if n == 0 {
		digits = append(digits, '0')
	}
	for n > 0 {
		digits = append(digits, byte('0'+n%10))
		n /= 10
	}
	out := make([]byte, 0, len(digits)+len(digits)/3+1)
	for i := len(digits) - 1; i >= 0; i-- {
		out = append(out, digits[i])
		if i > 0 && i%3 == 0 {
			out = append(out, ',')
		}
	}
	s := string(out)
	if neg {
		s = "-" + s
	}
	return s
}

// utf16Ptr returns a NUL-terminated UTF-16 pointer for a Go string.
func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}
