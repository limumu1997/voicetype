package dictation

import "testing"

func TestApplyRulesLongestFirst(t *testing.T) {
	rules := parseRules("他 => 它\n其他 => 其他\n嗯那个 => \n")
	got := applyRules("嗯那个其他人都说他好用", rules)
	want := "其他人都说它好用"
	if got != want {
		t.Fatalf("applyRules = %q, want %q", got, want)
	}
}

func TestStripTrailingPunct(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"上路缺人。", "上路缺人"},
		{"打大龙！？ ", "打大龙"},
		{"push mid, ", "push mid"},
		{"闪现好了...", "闪现好了"},
		{"。", ""},
		{"没有标点", "没有标点"},
	}
	for _, tc := range tests {
		if got := stripTrailingPunct(tc.in); got != tc.want {
			t.Errorf("stripTrailingPunct(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
