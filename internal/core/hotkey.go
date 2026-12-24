package core

import (
	"fmt"
	"strings"
)

// Hotkey modifier bits (same values as the Win32 MOD_* constants).
const (
	ModAlt     uint32 = 0x0001
	ModControl uint32 = 0x0002
	ModShift   uint32 = 0x0004
	ModWin     uint32 = 0x0008
)

// Hotkey is a parsed global hotkey such as Alt+Q.
type Hotkey struct {
	Mods uint32
	VK   uint32
}

var keyNameToVK = map[string]uint32{
	"SPACE": 0x20,
}

var vkToKeyName = map[uint32]string{
	0x20: "Space",
}

func init() {
	for c := 'A'; c <= 'Z'; c++ {
		vk := uint32(c)
		keyNameToVK[string(c)] = vk
		vkToKeyName[vk] = string(c)
	}
	for c := '0'; c <= '9'; c++ {
		vk := uint32(c)
		keyNameToVK[string(c)] = vk
		vkToKeyName[vk] = string(c)
	}
	for i := 1; i <= 24; i++ {
		vk := uint32(0x70 + i - 1)
		name := fmt.Sprintf("F%d", i)
		keyNameToVK[name] = vk
		vkToKeyName[vk] = name
	}
}

// ParseHotkey parses strings like "Alt+Q", "Ctrl+Shift+T" or "F9".
// At least one modifier (Ctrl/Alt/Shift/Win) is required to avoid stealing
// normal typing.
func ParseHotkey(s string) (Hotkey, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Hotkey{}, fmt.Errorf("快捷键不能为空")
	}
	parts := strings.Split(s, "+")
	var mods uint32
	var vk uint32
	haveKey := false
	for _, raw := range parts {
		token := strings.ToUpper(strings.TrimSpace(raw))
		if token == "" {
			return Hotkey{}, fmt.Errorf("快捷键格式无效：%s", s)
		}
		switch token {
		case "CTRL", "CONTROL":
			mods |= ModControl
		case "ALT":
			mods |= ModAlt
		case "SHIFT":
			mods |= ModShift
		case "WIN", "WINDOWS", "SUPER":
			mods |= ModWin
		default:
			code, ok := keyNameToVK[token]
			if !ok {
				return Hotkey{}, fmt.Errorf("不支持的按键：%s（支持字母、数字、F1-F24、Space）", raw)
			}
			if haveKey && vk != code {
				return Hotkey{}, fmt.Errorf("快捷键只能包含一个主按键")
			}
			vk = code
			haveKey = true
		}
	}
	if mods == 0 {
		return Hotkey{}, fmt.Errorf("快捷键必须包含 Ctrl、Alt、Shift 或 Win 中的至少一个")
	}
	if !haveKey {
		return Hotkey{}, fmt.Errorf("快捷键缺少主按键")
	}
	return Hotkey{Mods: mods, VK: vk}, nil
}

// KeyNameFromVK converts a virtual-key code to the canonical display name used
// by Hotkey.String, or "" when unsupported.
func KeyNameFromVK(vk uint32) string {
	return vkToKeyName[vk]
}

// IsModifierVK reports whether vk is one of the modifier keys themselves.
func IsModifierVK(vk uint32) bool {
	switch vk {
	case 0x10, 0x11, 0x12, 0x5B, 0x5C, 0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5:
		return true
	}
	return false
}

// String returns the canonical display form, e.g. "Ctrl+Alt+Q".
func (h Hotkey) String() string {
	var b strings.Builder
	if h.Mods&ModControl != 0 {
		b.WriteString("Ctrl+")
	}
	if h.Mods&ModAlt != 0 {
		b.WriteString("Alt+")
	}
	if h.Mods&ModShift != 0 {
		b.WriteString("Shift+")
	}
	if h.Mods&ModWin != 0 {
		b.WriteString("Win+")
	}
	if name, ok := vkToKeyName[h.VK]; ok {
		b.WriteString(name)
	} else {
		fmt.Fprintf(&b, "0x%02X", h.VK)
	}
	return b.String()
}

// HotkeyFromCapture builds a Hotkey from live keyboard state during recording.
func HotkeyFromCapture(mods uint32, vk uint32) (Hotkey, error) {
	mods &^= 0x4000 // strip MOD_NOREPEAT if a caller passed Win32 flags through
	name := KeyNameFromVK(vk)
	if name == "" || IsModifierVK(vk) {
		return Hotkey{}, fmt.Errorf("仅支持字母、数字、F1-F24 和空格键")
	}
	if mods == 0 {
		return Hotkey{}, fmt.Errorf("请按住 Ctrl、Alt、Shift 或 Win 中的至少一个")
	}
	return Hotkey{Mods: mods, VK: vk}, nil
}
