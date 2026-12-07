package dictation

// FocusKind says where the pasted text would land.
type FocusKind string

const (
	FocusEditable FocusKind = "editable" // text field: Ctrl+V
	FocusTerminal FocusKind = "terminal" // VTE terminal: Ctrl+Shift+V
	FocusNone     FocusKind = "none"     // focused widget isn't an input: don't paste
	FocusUnknown  FocusKind = "unknown"  // no a11y info (Chrome/Electron, error): Ctrl+V as before
)

// AudioSource represents a selectable microphone input device.
type AudioSource struct {
	Name string `json:"name"`
	Desc string `json:"desc"`
}
