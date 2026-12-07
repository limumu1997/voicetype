//go:build linux

package dictation

import (
	"os"
	"path/filepath"
	"strings"
)

// DataDir is where the extracted sidecar and the uv environment live.
func DataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "voicetype")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "voicetype")
}

// ConfigDir holds the user's persistent config, deliberately separate from the
// systemd unit so reinstalling the service never clobbers it.
func ConfigDir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "voicetype")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "voicetype")
}

// RuntimeDir holds transient runtime files (socket, cue WAVs).
func RuntimeDir() string {
	if r := os.Getenv("XDG_RUNTIME_DIR"); r != "" {
		return r
	}
	return os.TempDir()
}

// SocketPath is the unix socket the daemon listens on and `toggle` connects to.
func SocketPath() string {
	return filepath.Join(RuntimeDir(), "voicetype.sock")
}

func defaultMode() string   { return "paste" }
func defaultHotkey() string { return "" }

// IsAbsModelPath reports whether p looks like a local filesystem path rather
// than a model Hub identifier.
func IsAbsModelPath(p string) bool {
	return strings.HasPrefix(p, "/")
}

// LogFilePath returns "" on Linux because systemd/journald captures stderr.
func LogFilePath() string { return "" }
