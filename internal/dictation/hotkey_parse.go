package dictation

import (
	"fmt"
	"strings"
)

// Win32 RegisterHotKey modifier flags.
const (
	ModAlt      uint32 = 0x0001
	ModControl  uint32 = 0x0002
	ModShift    uint32 = 0x0004
	ModWin      uint32 = 0x0008
	ModNoRepeat uint32 = 0x4000
)

var namedVK = map[string]uint32{
	"BACKSPACE":  0x08,
	"TAB":        0x09,
	"ENTER":      0x0D,
	"RETURN":     0x0D,
	"PAUSE":      0x13,
	"CAPSLOCK":   0x14,
	"ESC":        0x1B,
	"ESCAPE":     0x1B,
	"SPACE":      0x20,
	"PAGEUP":     0x21,
	"PGUP":       0x21,
	"PAGEDOWN":   0x22,
	"PGDN":       0x22,
	"END":        0x23,
	"HOME":       0x24,
	"LEFT":       0x25,
	"UP":         0x26,
	"RIGHT":      0x27,
	"DOWN":       0x28,
	"INSERT":     0x2D,
	"INS":        0x2D,
	"DELETE":     0x2E,
	"DEL":        0x2E,
	"NUM0":       0x60,
	"NUM1":       0x61,
	"NUM2":       0x62,
	"NUM3":       0x63,
	"NUM4":       0x64,
	"NUM5":       0x65,
	"NUM6":       0x66,
	"NUM7":       0x67,
	"NUM8":       0x68,
	"NUM9":       0x69,
	"F1":         0x70,
	"F2":         0x71,
	"F3":         0x72,
	"F4":         0x73,
	"F5":         0x74,
	"F6":         0x75,
	"F7":         0x76,
	"F8":         0x77,
	"F9":         0x78,
	"F10":        0x79,
	"F11":        0x7A,
	"F12":        0x7B,
	"SCROLLLOCK": 0x91,
	"GRAVE":      0xC0,
	"TILDE":      0xC0,
	"`":          0xC0,
	"~":          0xC0,
}

// ParseHotkey parses a hotkey specification (e.g. "F8", "Alt+V",
// "Ctrl+Shift+Space", "<Alt>v") into Win32 RegisterHotKey modifiers and virtual
// key code. ModNoRepeat is always set.
func ParseHotkey(spec string) (mods uint32, vk uint32, err error) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return 0, 0, fmt.Errorf("快捷键不能为空")
	}

	var tokens []string
	if strings.Contains(s, "<") && strings.Contains(s, ">") {
		// Support GNOME-style "<Control><Alt>v" as a convenience.
		for len(s) > 0 {
			if s[0] == '<' {
				end := strings.IndexByte(s, '>')
				if end < 0 {
					return 0, 0, fmt.Errorf("无效的快捷键格式: %q", spec)
				}
				tokens = append(tokens, s[1:end])
				s = s[end+1:]
				continue
			}
			tokens = append(tokens, s)
			break
		}
	} else {
		for _, p := range strings.Split(s, "+") {
			p = strings.TrimSpace(p)
			if p != "" {
				tokens = append(tokens, p)
			}
		}
	}

	if len(tokens) == 0 {
		return 0, 0, fmt.Errorf("无效的快捷键格式: %q", spec)
	}

	mods = ModNoRepeat
	for i, tok := range tokens {
		up := strings.ToUpper(tok)
		isLast := i == len(tokens)-1
		if !isLast {
			switch up {
			case "ALT":
				mods |= ModAlt
			case "CTRL", "CONTROL", "PRIMARY":
				mods |= ModControl
			case "SHIFT":
				mods |= ModShift
			case "WIN", "SUPER", "META":
				mods |= ModWin
			default:
				return 0, 0, fmt.Errorf("未知修饰键 %q（可用 Alt / Ctrl / Shift / Win）", tok)
			}
			continue
		}

		if code, ok := namedVK[up]; ok {
			vk = code
			continue
		}
		if len(up) == 1 {
			c := up[0]
			if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
				vk = uint32(c)
				continue
			}
		}
		return 0, 0, fmt.Errorf("不支持的按键 %q（支持 F1-F12、A-Z、0-9、Space、Tab、Insert、Delete、Home、End、PageUp、PageDown、Pause、ScrollLock、CapsLock、`）", tok)
	}
	if vk == 0 {
		return 0, 0, fmt.Errorf("缺少主键: %q", spec)
	}
	return mods, vk, nil
}
