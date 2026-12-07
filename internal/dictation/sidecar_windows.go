//go:build windows

package dictation

import (
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

func venvPython(dir string) string {
	return filepath.Join(dir, ".venv", "Scripts", "python.exe")
}

// FindUV locates uv.exe in PATH or standard Windows install locations.
func FindUV() string {
	if p, err := exec.LookPath("uv"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	cands := []string{
		filepath.Join(home, ".local", "bin", "uv.exe"),
		filepath.Join(home, ".cargo", "bin", "uv.exe"),
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		cands = append(cands, filepath.Join(local, "uv", "uv.exe"))
	}
	for _, cand := range cands {
		if fileExists(cand) {
			return cand
		}
	}
	return "uv"
}

func configureSidecarCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &windows.SysProcAttr{
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
}

// attachSidecarLifecycle binds the sidecar to a Windows Job Object with
// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE so even a hard kill of voicetype.exe
// tears down the GPU-holding Python process immediately.
func attachSidecarLifecycle(cmd *exec.Cmd) func() {
	if cmd.Process == nil {
		return nil
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		log.Printf("CreateJobObject: %v", err)
		return nil
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		log.Printf("SetInformationJobObject: %v", err)
		windows.CloseHandle(job)
		return nil
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		log.Printf("OpenProcess for job object: %v", err)
		windows.CloseHandle(job)
		return nil
	}
	if err := windows.AssignProcessToJobObject(job, proc); err != nil {
		log.Printf("AssignProcessToJobObject: %v", err)
		windows.CloseHandle(proc)
		windows.CloseHandle(job)
		return nil
	}
	windows.CloseHandle(proc)

	var once sync.Once
	return func() {
		once.Do(func() {
			windows.CloseHandle(job)
		})
	}
}

var (
	logWriterMu sync.Mutex
	logWriter   io.Writer = os.Stderr
)

func setLogWriter(w io.Writer) {
	logWriterMu.Lock()
	logWriter = w
	logWriterMu.Unlock()
}

func sidecarStderr() io.Writer {
	logWriterMu.Lock()
	defer logWriterMu.Unlock()
	return logWriter
}
