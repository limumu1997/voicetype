//go:build windows

package dictation

import (
	"os"
	"path/filepath"
)

// DataDir is where the extracted sidecar, uv environments, and daemon logs live.
func DataDir() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "voicetype")
	}
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return filepath.Join(d, "voicetype")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "AppData", "Local", "voicetype")
}

// ConfigDir holds the user's persistent config.toml, hotwords.txt, and replace.txt.
func ConfigDir() string {
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return filepath.Join(d, "voicetype")
	}
	return DataDir()
}

// RuntimeDir holds transient runtime files.
func RuntimeDir() string {
	return os.TempDir()
}

// SocketPath is unused on Windows (CLI toggle uses local HTTP instead).
func SocketPath() string { return "" }

func defaultMode() string   { return "clipboard" }
func defaultHotkey() string { return "F8" }

// IsAbsModelPath reports whether p is an absolute local model path (e.g. C:\...).
func IsAbsModelPath(p string) bool {
	return filepath.IsAbs(p)
}

// LogFilePath is where the GUI daemon writes logs when detached from a console.
func LogFilePath() string {
	return filepath.Join(DataDir(), "voicetype.log")
}
