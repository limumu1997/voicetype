//go:build linux

package dictation

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func venvPython(dir string) string {
	return filepath.Join(dir, ".venv", "bin", "python")
}

// FindUV resolves the uv binary by absolute path so the daemon works under
// systemd --user, whose PATH excludes ~/.local/bin where uv is usually installed.
func FindUV() string {
	if p, err := exec.LookPath("uv"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	if cand := filepath.Join(home, ".local", "bin", "uv"); fileExists(cand) {
		return cand
	}
	return "uv"
}

func configureSidecarCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}

func attachSidecarLifecycle(*exec.Cmd) func() { return nil }

func sidecarStderr() io.Writer { return os.Stderr }
