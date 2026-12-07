//go:build linux

package dictation

import (
	"context"
	_ "embed"
	"log"
	"os/exec"
	"strings"
	"time"
)

// Wayland gives us no way to ask the compositor what has keyboard focus, so we
// ask the accessibility bus (AT-SPI) instead. The query runs with the system
// python3 + PyGObject, which GNOME ships, keeping the Go side dependency-free.

//go:embed focus.py
var focusScript string

// DetectFocus classifies the currently focused widget. Any failure degrades to
// FocusUnknown, which keeps the old always-Ctrl+V behaviour.
func DetectFocus() FocusKind {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "python3", "-I", "-c", focusScript).Output()
	if err != nil {
		log.Printf("focus detection: %v", err)
		return FocusUnknown
	}
	switch k := FocusKind(strings.TrimSpace(string(out))); k {
	case FocusEditable, FocusTerminal, FocusNone:
		return k
	}
	return FocusUnknown
}
