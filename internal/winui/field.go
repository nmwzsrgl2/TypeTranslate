package winui

import (
	"strings"
)

const (
	vkBack   = 0x08
	vkEnd    = 0x23
	vkHome   = 0x24
	vkLeft   = 0x25
	vkUp     = 0x26
	vkRight  = 0x27
	vkDown   = 0x28
	vkDelete = 0x2E
	vkKeyA   = 0x41
	vkKeyC   = 0x43
	vkKeyV   = 0x56
	vkKeyX   = 0x58
)

// fieldState is a minimal single-line text editor rendered on the glass
// canvas (no native child controls exist inside layered windows).
type fieldState struct {
	value       []rune
	maxLen      int
	numeric     bool
	password    bool
	placeholder string
	prefix      string

	caret  int
	anchor int
	scroll float64
	blink  bool
}

func newField(maxLen int, placeholder string) fieldState {
	return fieldState{maxLen: maxLen, placeholder: placeholder, blink: true}
}

func (f *fieldState) setText(s string) {
	rs := []rune(s)
	if f.maxLen > 0 && len(rs) > f.maxLen {
		rs = rs[:f.maxLen]
	}
	f.value = rs
	f.caret = len(rs)
	f.anchor = f.caret
	f.scroll = 0
	f.blink = true
}

func (f *fieldState) text() string {
	return string(f.value)
}

func (f *fieldState) display() string {
	if !f.password {
		return string(f.value)
	}
	return strings.Repeat("•", len(f.value))
}

func (f *fieldState) selRange() (int, int) {
	a, b := f.anchor, f.caret
	if a > b {
		a, b = b, a
	}
	if a < 0 {
		a = 0
	}
	if b > len(f.value) {
		b = len(f.value)
	}
	if a > len(f.value) {
		a = len(f.value)
	}
	return a, b
}

func (f *fieldState) hasSelection() bool {
	a, b := f.selRange()
	return a < b
}

func (f *fieldState) selectAll() {
	f.anchor = 0
	f.caret = len(f.value)
	f.blink = true
}

func (f *fieldState) clearSelection() bool {
	a, b := f.selRange()
	if a == b {
		return false
	}
	f.value = append(f.value[:a], f.value[b:]...)
	f.caret = a
	f.anchor = a
	f.blink = true
	return true
}

func (f *fieldState) numericAllowed(rs []rune) []rune {
	out := rs[:0:0]
	hasDot := false
	for _, r := range f.value {
		if r == '.' {
			hasDot = true
			break
		}
	}
	for _, r := range rs {
		if r >= '0' && r <= '9' {
			out = append(out, r)
		} else if r == '.' && !hasDot {
			hasDot = true
			out = append(out, r)
		}
	}
	return out
}

func (f *fieldState) insertRunes(rs []rune) bool {
	if f.numeric {
		rs = f.numericAllowed(rs)
	}
	var clean []rune
	for _, r := range rs {
		if r < 32 || r == 127 {
			continue
		}
		clean = append(clean, r)
	}
	if len(clean) == 0 {
		return false
	}
	f.clearSelection()
	space := f.maxLen - len(f.value)
	if f.maxLen > 0 && space <= 0 {
		return false
	}
	if f.maxLen > 0 && len(clean) > space {
		clean = clean[:space]
	}
	tail := append([]rune{}, f.value[f.caret:]...)
	f.value = append(f.value[:f.caret], clean...)
	f.value = append(f.value, tail...)
	f.caret += len(clean)
	f.anchor = f.caret
	f.blink = true
	return true
}

func (f *fieldState) backspace() bool {
	if f.clearSelection() {
		return true
	}
	if f.caret <= 0 {
		return false
	}
	f.value = append(f.value[:f.caret-1], f.value[f.caret:]...)
	f.caret--
	f.anchor = f.caret
	f.blink = true
	return true
}

func (f *fieldState) deleteForward() bool {
	if f.clearSelection() {
		return true
	}
	if f.caret >= len(f.value) {
		return false
	}
	f.value = append(f.value[:f.caret], f.value[f.caret+1:]...)
	f.blink = true
	return true
}

func (f *fieldState) moveCaret(delta int, extend bool) {
	if !extend && f.hasSelection() && delta != 0 {
		a, b := f.selRange()
		if delta < 0 {
			f.caret = a
		} else {
			f.caret = b
		}
		f.anchor = f.caret
		f.blink = true
		return
	}
	nc := f.caret + delta
	if nc < 0 {
		nc = 0
	}
	if nc > len(f.value) {
		nc = len(f.value)
	}
	f.caret = nc
	if !extend {
		f.anchor = nc
	}
	f.blink = true
}

func (f *fieldState) moveCaretTo(pos int, extend bool) {
	if pos < 0 {
		pos = 0
	}
	if pos > len(f.value) {
		pos = len(f.value)
	}
	f.caret = pos
	if !extend {
		f.anchor = pos
	}
	f.blink = true
}

// handleKey processes navigation and clipboard shortcuts. Returns true when the
// key was consumed.
func (f *fieldState) handleKey(owner HWND, vk uintptr, ctrl, shift bool) bool {
	switch vk {
	case vkLeft:
		f.moveCaret(-1, shift)
		return true
	case vkRight:
		f.moveCaret(1, shift)
		return true
	case vkHome:
		f.moveCaretTo(0, shift)
		return true
	case vkEnd:
		f.moveCaretTo(len(f.value), shift)
		return true
	case vkBack:
		f.backspace()
		return true
	case vkDelete:
		f.deleteForward()
		return true
	}
	if !ctrl {
		return false
	}
	switch vk {
	case vkKeyA:
		f.selectAll()
		return true
	case vkKeyC:
		if f.password {
			return true
		}
		if a, b := f.selRange(); a < b {
			clipboardSetText(owner, string(f.value[a:b]))
		}
		return true
	case vkKeyX:
		if f.password {
			return true
		}
		if a, b := f.selRange(); a < b {
			clipboardSetText(owner, string(f.value[a:b]))
			f.clearSelection()
		}
		return true
	case vkKeyV:
		if txt, had := clipboardGetText(owner); had {
			txt = strings.ReplaceAll(txt, "\r\n", " ")
			txt = strings.ReplaceAll(txt, "\n", " ")
			txt = strings.ReplaceAll(txt, "\r", " ")
			f.insertRunes([]rune(txt))
		}
		return true
	}
	return false
}

// advance returns the pixel advance of a single rune at the given font.
func advance(r rune, px, weight int) int {
	return textWidth(string(r), px, weight)
}

// indexAtX maps a canvas x coordinate to a caret index inside the text.
func (f *fieldState) indexAtX(x int, textX int, px, weight int) int {
	disp := []rune(f.display())
	rel := float64(x) - (float64(textX) - f.scroll)
	if rel <= 0 {
		return 0
	}
	acc := 0.0
	for i, r := range disp {
		w := float64(advance(r, px, weight))
		if rel < acc+w/2 {
			return i
		}
		acc += w
	}
	return len(disp)
}

// ensureVisible adjusts the horizontal scroll so the caret stays inside the
// available text width.
func (f *fieldState) ensureVisible(textX, clipW, px, weight int) {
	if clipW <= 0 {
		f.scroll = 0
		return
	}
	disp := []rune(f.display())
	caret := f.caret
	if caret > len(disp) {
		caret = len(disp)
	}
	caretPx := float64(textWidth(string(disp[:caret]), px, weight))
	avail := float64(clipW)
	if caretPx-f.scroll > avail-2 {
		f.scroll = caretPx - avail + 2
	}
	if caretPx < f.scroll {
		f.scroll = caretPx
	}
	if f.scroll < 0 {
		f.scroll = 0
	}
	total := float64(textWidth(string(disp), px, weight))
	maxScroll := total - avail + 2
	if maxScroll < 0 {
		maxScroll = 0
	}
	if f.scroll > maxScroll {
		f.scroll = maxScroll
	}
}

// drawField paints a glass input pill and its text, selection and caret.
func drawField(cv *canvas, r iRect, f *fieldState, focused, hover bool, radius, fontPx int) {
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
		cv.strokeRoundRect(float64(r.x)+0.75, float64(r.y)+0.75, float64(r.w)-1.5, float64(r.h)-1.5, rad-0.75, 1.5, colAccent, 0.95)
	} else {
		cv.strokeRoundRect(float64(r.x)+0.75, float64(r.y)+0.75, float64(r.w)-1.5, float64(r.h)-1.5, rad-0.75, 1.0, 0x64748B, 0.24)
	}

	padX := fontPx
	left := r.x + padX
	right := r.right() - padX
	textX := left
	th := textHeight(fontPx, 400)
	ty := r.y + (r.h-th)/2

	if f.prefix != "" {
		drawTextVCenter(cv, f.prefix, left, r.y, r.h, fontPx, 400, colTextSecondary, 0.95)
		textX += textWidth(f.prefix, fontPx, 400) + int(float64(fontPx)*0.35)
	}

	disp := []rune(f.display())
	if len(disp) == 0 {
		if f.placeholder != "" {
			drawTextClipped(cv, f.placeholder, textX, ty, fontPx, 400, colPlaceholder, 1, textX, right)
		}
	} else {
		clipW := right - textX
		if focused {
			f.ensureVisible(textX, clipW, fontPx, 400)
		}
		if f.scroll < 0 {
			f.scroll = 0
		}
		if focused && f.anchor != f.caret {
			a, b := f.selRange()
			x1 := float64(textX) + float64(textWidth(string(disp[:a]), fontPx, 400)) - f.scroll
			x2 := float64(textX) + float64(textWidth(string(disp[:b]), fontPx, 400)) - f.scroll
			if x1 < float64(textX) {
				x1 = float64(textX)
			}
			if x2 > float64(right) {
				x2 = float64(right)
			}
			if x2 > x1 {
				cv.fillRoundRect(x1, float64(r.y)+float64(r.h)*0.20, x2-x1, float64(r.h)*0.60, 4, colAccent, 0.22)
			}
		}
		drawTextClipped(cv, string(disp), textX-int(f.scroll+0.5), ty, fontPx, 400, colText, 1, textX, right)
		if focused && f.blink {
			caretPos := f.caret
			if caretPos > len(disp) {
				caretPos = len(disp)
			}
			cx := textX + textWidth(string(disp[:caretPos]), fontPx, 400) - int(f.scroll+0.5)
			if cx < textX {
				cx = textX
			}
			if cx > right-1 {
				cx = right - 1
			}
			cv.fillRoundRect(float64(cx)-1, float64(ty)-float64(fontPx)*0.10, 2, float64(th)+float64(fontPx)*0.20, 1, colText, 0.90)
		}
	}
}
