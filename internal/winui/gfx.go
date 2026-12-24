package winui

import (
	"math"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// ---------------------------------------------------------------------------
// Palette
// ---------------------------------------------------------------------------

const (
	colAccent        = 0x2F6BFF
	colAccentHover   = 0x4A7FFF
	colAccentPressed = 0x2457D6
	colText          = 0x0F172A
	colTextSecondary = 0x475569
	colTextMuted     = 0x64748B
	colPlaceholder   = 0x94A3B8
	colSuccess       = 0x15803D
	colDanger        = 0xDC2626
	colWhite         = 0xFFFFFF
)

// ---------------------------------------------------------------------------
// Canvas: premultiplied BGRA pixels matching a top-down 32bpp DIB
// ---------------------------------------------------------------------------

type canvas struct {
	w, h int
	pix  []byte
	clip iRect
}

func newCanvas(w, h int) *canvas {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	c := &canvas{w: w, h: h, pix: make([]byte, w*h*4)}
	c.clip = iRect{0, 0, w, h}
	return c
}

func (c *canvas) reset() {
	clear(c.pix)
	c.clip = iRect{0, 0, c.w, c.h}
}

func (c *canvas) setClip(r iRect) {
	c.clip = r
}

func (c *canvas) resetClip() {
	c.clip = iRect{0, 0, c.w, c.h}
}

// blend composites a straight (non-premultiplied) color with opacity a.
func (c *canvas) blend(x, y int, r, g, b, a float64) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h || a <= 0 {
		return
	}
	if !c.clip.contains(x, y) {
		return
	}
	o := (y*c.w + x) * 4
	inv := 1 - a
	if inv < 0 {
		inv = 0
	}
	nb := b*a + float64(c.pix[o])/255*inv
	ng := g*a + float64(c.pix[o+1])/255*inv
	nr := r*a + float64(c.pix[o+2])/255*inv
	na := a + float64(c.pix[o+3])/255*inv
	c.pix[o] = clampByte(nb * 255)
	c.pix[o+1] = clampByte(ng * 255)
	c.pix[o+2] = clampByte(nr * 255)
	c.pix[o+3] = clampByte(na * 255)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func rgbParts(color uint32) (float64, float64, float64) {
	return float64((color>>16)&0xFF) / 255, float64((color>>8)&0xFF) / 255, float64(color&0xFF) / 255
}

// shade lightens (positive delta) or darkens (negative delta) an RGB color.
func shade(color uint32, delta int) uint32 {
	r := int((color>>16)&0xFF) + delta
	g := int((color>>8)&0xFF) + delta
	b := int(color&0xFF) + delta
	cl := func(v int) uint32 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint32(v)
	}
	return cl(r)<<16 | cl(g)<<8 | cl(b)
}

// roundedRectSDF returns the signed distance from pixel center (px,py) to a
// rounded rectangle centered at (cx,cy) with half extents (hw,hh) and radius r.
func roundedRectSDF(px, py, cx, cy, hw, hh, rad float64) float64 {
	if rad > hw {
		rad = hw
	}
	if rad > hh {
		rad = hh
	}
	dx := math.Abs(px-cx) - (hw - rad)
	dy := math.Abs(py-cy) - (hh - rad)
	if dx < 0 {
		dx = 0
	}
	if dy < 0 {
		dy = 0
	}
	return math.Hypot(dx, dy) - rad
}

// fillRoundRect fills an anti-aliased rounded rectangle.
func (c *canvas) fillRoundRect(x, y, w, h, rad float64, color uint32, alpha float64) {
	if w <= 0 || h <= 0 || alpha <= 0 {
		return
	}
	r, g, b := rgbParts(color)
	cx, cy := x+w/2, y+h/2
	hw, hh := w/2, h/2
	x0 := int(math.Floor(x - 1))
	y0 := int(math.Floor(y - 1))
	x1 := int(math.Ceil(x + w + 1))
	y1 := int(math.Ceil(y + h + 1))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.w {
		x1 = c.w
	}
	if y1 > c.h {
		y1 = c.h
	}
	for py := y0; py < y1; py++ {
		fy := float64(py) + 0.5
		for px := x0; px < x1; px++ {
			d := roundedRectSDF(float64(px)+0.5, fy, cx, cy, hw, hh, rad)
			cov := 0.5 - d
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			c.blend(px, py, r, g, b, alpha*cov)
		}
	}
}

// strokeRoundRect strokes an anti-aliased rounded rectangle ring.
func (c *canvas) strokeRoundRect(x, y, w, h, rad, thick float64, color uint32, alpha float64) {
	if w <= 0 || h <= 0 || thick <= 0 || alpha <= 0 {
		return
	}
	r, g, b := rgbParts(color)
	cx, cy := x+w/2, y+h/2
	hw, hh := w/2, h/2
	x0 := int(math.Floor(x - thick - 1))
	y0 := int(math.Floor(y - thick - 1))
	x1 := int(math.Ceil(x + w + thick + 1))
	y1 := int(math.Ceil(y + h + thick + 1))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.w {
		x1 = c.w
	}
	if y1 > c.h {
		y1 = c.h
	}
	for py := y0; py < y1; py++ {
		fy := float64(py) + 0.5
		for px := x0; px < x1; px++ {
			d := roundedRectSDF(float64(px)+0.5, fy, cx, cy, hw, hh, rad)
			outer := 0.5 - d
			if outer <= 0 {
				continue
			}
			if outer > 1 {
				outer = 1
			}
			inner := 0.5 - (d + thick)
			if inner < 0 {
				inner = 0
			}
			if inner > 1 {
				inner = 1
			}
			cov := outer - inner
			if cov <= 0 {
				continue
			}
			c.blend(px, py, r, g, b, alpha*cov)
		}
	}
}

func (c *canvas) fillCircle(cx, cy, rad float64, color uint32, alpha float64) {
	if rad <= 0 || alpha <= 0 {
		return
	}
	r, g, b := rgbParts(color)
	x0, y0 := int(math.Floor(cx-rad-1)), int(math.Floor(cy-rad-1))
	x1, y1 := int(math.Ceil(cx+rad+1)), int(math.Ceil(cy+rad+1))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.w {
		x1 = c.w
	}
	if y1 > c.h {
		y1 = c.h
	}
	for py := y0; py < y1; py++ {
		dy := float64(py) + 0.5 - cy
		for px := x0; px < x1; px++ {
			dx := float64(px) + 0.5 - cx
			d := math.Hypot(dx, dy) - rad
			cov := 0.5 - d
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			c.blend(px, py, r, g, b, alpha*cov)
		}
	}
}

// drawLine draws a straight anti-aliased line segment with the given thickness.
func (c *canvas) drawLine(x1, y1, x2, y2, thick float64, color uint32, alpha float64) {
	if alpha <= 0 {
		return
	}
	half := thick / 2
	r, g, b := rgbParts(color)
	minX := int(math.Floor(math.Min(x1, x2) - half - 1))
	maxX := int(math.Ceil(math.Max(x1, x2) + half + 1))
	minY := int(math.Floor(math.Min(y1, y2) - half - 1))
	maxY := int(math.Ceil(math.Max(y1, y2) + half + 1))
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX > c.w {
		maxX = c.w
	}
	if maxY > c.h {
		maxY = c.h
	}
	dx, dy := x2-x1, y2-y1
	len2 := dx*dx + dy*dy
	for py := minY; py < maxY; py++ {
		fy := float64(py) + 0.5
		for px := minX; px < maxX; px++ {
			fx := float64(px) + 0.5
			var d float64
			if len2 == 0 {
				d = math.Hypot(fx-x1, fy-y1)
			} else {
				t := ((fx-x1)*dx + (fy-y1)*dy) / len2
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				d = math.Hypot(fx-(x1+t*dx), fy-(y1+t*dy))
			}
			cov := (half - d) + 0.5
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			c.blend(px, py, r, g, b, alpha*cov)
		}
	}
}

// ---------------------------------------------------------------------------
// Text: GDI coverage masks cached per (text, size, weight)
// ---------------------------------------------------------------------------

var (
	pDrawTextW                     = user32.NewProc("DrawTextW")
	pGetDC                         = user32.NewProc("GetDC")
	pReleaseDC                     = user32.NewProc("ReleaseDC")
	pSetBkColor                    = gdi32.NewProc("SetBkColor")
	pGetTextExtentPoint32          = gdi32.NewProc("GetTextExtentPoint32W")
	pUpdateLayeredWindow           = user32.NewProc("UpdateLayeredWindow")
	pSetCapture                    = user32.NewProc("SetCapture")
	pReleaseCapture                = user32.NewProc("ReleaseCapture")
	pSetCursor                     = user32.NewProc("SetCursor")
	pTrackMouseEvent               = user32.NewProc("TrackMouseEvent")
	pSetWindowCompositionAttribute = user32.NewProc("SetWindowCompositionAttribute")
)

type textMask struct {
	w, h   int
	tw, th int
	alpha  []uint8
}

type textKey struct {
	px, weight int
	text       string
}

type measureKey = textKey

var (
	maskCache    = make(map[textKey]*textMask)
	measureCache = make(map[measureKey][2]int)
	fontCache    = make(map[[2]int]HFONT)

	scratchDC   uintptr
	scratchDIB  uintptr
	scratchBits uintptr
	scratchW    = 1800
	scratchH    = 160
)

func uiFont(px, weight int) HFONT {
	if px < 6 {
		px = 6
	}
	if weight < 100 {
		weight = 400
	}
	// Snap weights to the two faces shipped with Microsoft YaHei UI.
	if weight >= 600 {
		weight = 700
	} else {
		weight = 400
	}
	key := [2]int{px, weight}
	if f, ok := fontCache[key]; ok {
		return f
	}
	face, _ := syscall.UTF16PtrFromString("Microsoft YaHei UI")
	h := -px
	f, _, _ := pCreateFontW.Call(uintptr(h), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 4 /* ANTIALIASED_QUALITY */, 0, uintptr(unsafe.Pointer(face)))
	runtime.KeepAlive(face)
	fontCache[key] = HFONT(f)
	return HFONT(f)
}

func ensureScratch() bool {
	if scratchDC != 0 {
		return true
	}
	hdc, _, _ := pGetDC.Call(0)
	if hdc == 0 {
		return false
	}
	mem, _, _ := pCreateCompatibleDC.Call(hdc)
	pReleaseDC.Call(0, hdc)
	if mem == 0 {
		return false
	}
	bi := dibitmapInfo{}
	bi.header.size = uint32(unsafe.Sizeof(bi.header))
	bi.header.width = int32(scratchW)
	bi.header.height = -int32(scratchH)
	bi.header.planes = 1
	bi.header.bitCount = 32
	dib, _, _ := pCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&scratchBits)), 0, 0)
	if dib == 0 || scratchBits == 0 {
		pDeleteDC.Call(mem)
		return false
	}
	pSelectObject.Call(mem, dib)
	scratchDC = mem
	scratchDIB = dib
	return true
}

func measureText(s string, px, weight int) (int, int) {
	if s == "" {
		return 0, int(float64(px) * 1.34)
	}
	if w, ok := measureCache[measureKey{px, weight, s}]; ok {
		return w[0], w[1]
	}
	if !ensureScratch() {
		return len(s) * px, int(float64(px) * 1.34)
	}
	f := uiFont(px, weight)
	pSelectObject.Call(scratchDC, uintptr(f))
	u, _ := syscall.UTF16FromString(s)
	var sz struct{ cx, cy int32 }
	pGetTextExtentPoint32.Call(scratchDC, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&sz)))
	w, h := int(sz.cx), int(sz.cy)
	if w <= 0 {
		w = 1
	}
	if h <= 0 {
		h = int(float64(px) * 1.34)
	}
	if len(measureCache) > 4000 {
		measureCache = make(map[measureKey][2]int)
	}
	measureCache[measureKey{px, weight, s}] = [2]int{w, h}
	return w, h
}

func textWidth(s string, px, weight int) int {
	w, _ := measureText(s, px, weight)
	return w
}

func textHeight(px, weight int) int {
	_, h := measureText("Ag", px, weight)
	return h
}

func getTextMask(s string, px, weight int) *textMask {
	if s == "" {
		return &textMask{}
	}
	key := textKey{px, weight, s}
	if m, ok := maskCache[key]; ok {
		return m
	}
	if len(maskCache) > 700 {
		maskCache = make(map[textKey]*textMask)
	}
	if !ensureScratch() {
		return &textMask{}
	}
	tw, th := measureText(s, px, weight)
	w, h := tw+2, th+2
	if w > scratchW {
		w = scratchW
	}
	if h > scratchH {
		h = scratchH
	}
	if w <= 2 || h <= 2 {
		return &textMask{}
	}
	bits := unsafe.Slice((*uint32)(unsafe.Pointer(scratchBits)), scratchW*scratchH)
	for row := 0; row < h; row++ {
		base := row * scratchW
		for col := 0; col < w; col++ {
			bits[base+col] = 0xFF000000
		}
	}
	f := uiFont(px, weight)
	pSelectObject.Call(scratchDC, uintptr(f))
	pSetBkMode.Call(scratchDC, 2) // OPAQUE
	pSetBkColor.Call(scratchDC, 0x00000000)
	pSetTextColor.Call(scratchDC, 0x00FFFFFF)
	u, _ := syscall.UTF16FromString(s)
	rc := RECT{Left: 0, Top: 0, Right: int32(w), Bottom: int32(h)}
	pDrawTextW.Call(scratchDC, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&rc)), 0x0000 /* LEFT|TOP */)
	alpha := make([]uint8, w*h)
	for row := 0; row < h; row++ {
		base := row * scratchW
		ob := row * w
		for col := 0; col < w; col++ {
			alpha[ob+col] = uint8((bits[base+col] >> 16) & 0xFF)
		}
	}
	m := &textMask{w: w, h: h, tw: tw, th: th, alpha: alpha}
	maskCache[key] = m
	return m
}

// drawText draws s with the line box anchored at top-left (x,y).
func drawText(cv *canvas, s string, x, y, px, weight int, color uint32, alpha float64) int {
	if s == "" || alpha <= 0 {
		return 0
	}
	m := getTextMask(s, px, weight)
	if m.alpha == nil {
		return 0
	}
	r, g, b := rgbParts(color)
	for row := 0; row < m.h; row++ {
		py := y + row
		if py < 0 || py >= cv.h {
			continue
		}
		src := row * m.w
		for col := 0; col < m.w; col++ {
			a := m.alpha[src+col]
			if a == 0 {
				continue
			}
			px2 := x + col
			if px2 < 0 || px2 >= cv.w {
				continue
			}
			cv.blend(px2, py, r, g, b, float64(a)/255*alpha)
		}
	}
	return m.tw
}

// drawTextClipped draws text clipped horizontally to [clipL, clipR).
func drawTextClipped(cv *canvas, s string, x, y, px, weight int, color uint32, alpha float64, clipL, clipR int) int {
	if s == "" || alpha <= 0 || clipR <= clipL {
		return 0
	}
	m := getTextMask(s, px, weight)
	if m.alpha == nil {
		return 0
	}
	r, g, b := rgbParts(color)
	for row := 0; row < m.h; row++ {
		py := y + row
		if py < 0 || py >= cv.h {
			continue
		}
		src := row * m.w
		for col := 0; col < m.w; col++ {
			a := m.alpha[src+col]
			if a == 0 {
				continue
			}
			px2 := x + col
			if px2 < clipL || px2 >= clipR || px2 < 0 || px2 >= cv.w {
				continue
			}
			cv.blend(px2, py, r, g, b, float64(a)/255*alpha)
		}
	}
	return m.tw
}

// drawTextCenter draws s horizontally centered at centerX with line box top y.
func drawTextCenter(cv *canvas, s string, centerX, y, px, weight int, color uint32, alpha float64) int {
	w := textWidth(s, px, weight)
	return drawText(cv, s, centerX-w/2, y, px, weight, color, alpha)
}

// drawTextVCenter draws s left-aligned at x, vertically centered in [top, top+h).
func drawTextVCenter(cv *canvas, s string, x, top, h, px, weight int, color uint32, alpha float64) int {
	th := textHeight(px, weight)
	return drawText(cv, s, x, top+(h-th)/2, px, weight, color, alpha)
}

// drawTextRightVCenter draws s right-aligned at rightX, vertically centered.
func drawTextRightVCenter(cv *canvas, s string, rightX, top, h, px, weight int, color uint32, alpha float64) int {
	w := textWidth(s, px, weight)
	th := textHeight(px, weight)
	return drawText(cv, s, rightX-w, top+(h-th)/2, px, weight, color, alpha)
}

// drawTextCenterBlock centers s both horizontally and vertically in a rect.
func drawTextCenterBlock(cv *canvas, s string, x, y, w, h, px, weight int, color uint32, alpha float64) {
	tw := textWidth(s, px, weight)
	th := textHeight(px, weight)
	drawText(cv, s, x+(w-tw)/2, y+(h-th)/2, px, weight, color, alpha)
}

// ellipsizeText shortens s with an ellipsis so it fits within maxW pixels.
func ellipsizeText(s string, maxW, px, weight int) string {
	if s == "" {
		return ""
	}
	if textWidth(s, px, weight) <= maxW {
		return s
	}
	if maxW <= 0 {
		return ""
	}
	const ell = "…"
	ew := textWidth(ell, px, weight)
	if ew > maxW {
		return ""
	}
	rs := []rune(s)
	lo, hi := 0, len(rs)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if textWidth(string(rs[:mid]), px, weight)+ew <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return ell
	}
	return strings.TrimRight(string(rs[:lo]), " ") + ell
}
