package dictation

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSplitValueBackslashAndComments(t *testing.T) {
	tests := []struct {
		rhs     string
		wantVal string
		wantCmt string
	}{
		{`"C:\\Users\\villain\\models\\asr\\fun-asr-nano"  # local`, `C:\Users\villain\models\asr\fun-asr-nano`, "  # local"},
		{`"a\"b" # quote`, `a"b`, "  # quote"},
		{`'C:\Users\literal\path'  # lit`, `C:\Users\literal\path`, "  # lit"},
		{`clipboard # bare`, "clipboard", "  # bare"},
		{`""`, "", ""},
	}
	for _, tc := range tests {
		gotVal, gotCmt := splitValue(tc.rhs)
		if gotVal != tc.wantVal || gotCmt != tc.wantCmt {
			t.Errorf("splitValue(%q) = (%q, %q), want (%q, %q)", tc.rhs, gotVal, gotCmt, tc.wantVal, tc.wantCmt)
		}
	}
}

func TestSaveAndLoadConfigRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)

	// Seed an initial CRLF file with inline comments.
	cfgDir := filepath.Dir(ConfigPath())
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	initial := "backend = \"whisper\"  # engine\r\nmodel = \"large-v3\"  # model\r\n"
	if err := os.WriteFile(ConfigPath(), []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	winModelPath := `C:\Users\villain\models\asr\fun-asr-nano`
	err := SaveConfig(map[string]string{
		"backend":     "funasr",
		"model":       winModelPath,
		"mode":        "clipboard",
		"strip_punct": "on",
		"hotkey":      "Alt+V",
	})
	if err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	got := loadConfigFile()
	if got["backend"] != "funasr" {
		t.Fatalf("backend = %q, want funasr", got["backend"])
	}
	if got["model"] != winModelPath {
		t.Fatalf("model = %q, want %q", got["model"], winModelPath)
	}
	if got["mode"] != "clipboard" || got["strip_punct"] != "on" || got["hotkey"] != "Alt+V" {
		t.Fatalf("unexpected saved fields: %+v", got)
	}

	// Verify inline comment survived.
	raw, err := os.ReadFile(ConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	if !containsSubstr(string(raw), "# model") {
		t.Fatalf("inline comment lost in %q", string(raw))
	}
}

func containsSubstr(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexStr(s, sub) >= 0)
}

func indexStr(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
