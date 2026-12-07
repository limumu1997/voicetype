//go:build windows

package dictation

// DetectFocus on Windows defaults to FocusUnknown (standard Ctrl+V).
func DetectFocus() FocusKind {
	return FocusUnknown
}
