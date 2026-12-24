package winui

import (
	_ "embed"
	"encoding/binary"
	"runtime"
	"unsafe"
)

//go:embed assets/app.ico
var appICO []byte

var pCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")

// loadAppIcon decodes one image from the embedded multi-size ICO and creates
// an HICON. want is the desired edge length in pixels (e.g. 16, 32, 48).
func loadAppIcon(want int) HICON {
	data := appICO
	if len(data) < 6 {
		return 0
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count <= 0 {
		return 0
	}
	bestIdx := -1
	bestDiff := 1 << 30
	bestW := 0
	var bestSize, bestOff int
	for i := 0; i < count; i++ {
		off := 6 + i*16
		if off+16 > len(data) {
			break
		}
		w := int(data[off])
		if w == 0 {
			w = 256
		}
		size := int(binary.LittleEndian.Uint32(data[off+8 : off+12]))
		imgOff := int(binary.LittleEndian.Uint32(data[off+12 : off+16]))
		if imgOff < 0 || size <= 0 || imgOff+size > len(data) {
			continue
		}
		diff := w - want
		if diff < 0 {
			diff = -diff
		}
		// On a tie prefer the larger image so Windows downsamples rather than
		// blurring an upscaled small icon.
		if diff < bestDiff || (diff == bestDiff && w > bestW) {
			bestDiff = diff
			bestW = w
			bestIdx = i
			bestSize = size
			bestOff = imgOff
		}
	}
	if bestIdx < 0 {
		return 0
	}
	entry := data[bestOff : bestOff+bestSize]
	r, _, _ := pCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&entry[0])), uintptr(len(entry)),
		1, 0x00030000, 0, 0, 0,
	)
	runtime.KeepAlive(entry)
	return HICON(r)
}
