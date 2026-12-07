package dictation

import "testing"

func TestParseHotkey(t *testing.T) {
	tests := []struct {
		spec     string
		wantMods uint32
		wantVK   uint32
		wantErr  bool
	}{
		{"F8", ModNoRepeat, 0x77, false},
		{"Alt+V", ModNoRepeat | ModAlt, 'V', false},
		{"Ctrl+Shift+Space", ModNoRepeat | ModControl | ModShift, 0x20, false},
		{"<Alt>v", ModNoRepeat | ModAlt, 'V', false},
		{"<Control><Shift>F9", ModNoRepeat | ModControl | ModShift, 0x78, false},
		{"~", ModNoRepeat, 0xC0, false},
		{"", 0, 0, true},
		{"Alt+", 0, 0, true},
		{"Foo+V", 0, 0, true},
		{"Alt+UnknownKey", 0, 0, true},
	}
	for _, tc := range tests {
		mods, vk, err := ParseHotkey(tc.spec)
		if (err != nil) != tc.wantErr {
			t.Errorf("ParseHotkey(%q) err = %v, wantErr=%v", tc.spec, err, tc.wantErr)
			continue
		}
		if err == nil && (mods != tc.wantMods || vk != tc.wantVK) {
			t.Errorf("ParseHotkey(%q) = (0x%x, 0x%x), want (0x%x, 0x%x)", tc.spec, mods, vk, tc.wantMods, tc.wantVK)
		}
	}
}
