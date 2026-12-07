//go:build windows

package dictation

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// RunDaemon starts the single-instance Windows tray daemon, local web UI, global
// hotkey listener, and warm ASR sidecar.
func RunDaemon() error {
	cfg := LoadConfig()

	// Ensure only one daemon runs per user session.
	mutexName := windows.StringToUTF16Ptr("Local\\voicetype-daemon-mutex")
	hMutex, err := windows.CreateMutex(nil, false, mutexName)
	if err != nil && err == windows.ERROR_ALREADY_EXISTS {
		if hMutex != 0 {
			windows.CloseHandle(hMutex)
		}
		if cfg.Web != "" && cfg.Web != "off" {
			_ = openURL("http://" + cfg.Web + "/")
		}
		return nil
	}
	if hMutex != 0 {
		defer windows.CloseHandle(hMutex)
	}

	logFile := initWindowsLogger()
	if logFile != nil {
		defer logFile.Close()
	}

	log.Printf("voicetype %s starting (windows, mode=%s, hotkey=%s)", Version, cfg.Mode, cfg.Hotkey)

	kbd, err := openKeyboard()
	if err != nil {
		return err
	}
	defer kbd.close()

	d := newDaemon(cfg, kbd)
	if cfg.Web != "" && cfg.Web != "off" {
		go func() {
			if err := d.serveWeb(cfg.Web); err != nil {
				log.Printf("web ui: %v", err)
			}
		}()
	}

	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigc
		d.stopping.Store(true)
		stopTray()
	}()

	go d.loadSidecar(0)

	return runTray(d, func() {
		d.stopping.Store(true)
		log.Printf("shutting down")
		d.mu.Lock()
		sc := d.sc
		d.mu.Unlock()
		if sc != nil {
			sc.close()
		}
	})
}

func initWindowsLogger() *os.File {
	path := LogFilePath()
	if path == "" {
		return nil
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	// Keep the log file bounded across runs.
	if fi, err := os.Stat(path); err == nil && fi.Size() > 5<<20 {
		_ = os.Remove(path + ".old")
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil
	}
	// When built with -H=windowsgui, os.Stderr has no console handle; write to
	// the log file (and stderr if attached to a console).
	if hasConsole() {
		mw := io.MultiWriter(os.Stderr, f)
		log.SetOutput(mw)
		setLogWriter(mw)
	} else {
		log.SetOutput(f)
		setLogWriter(f)
	}
	return f
}

func hasConsole() bool {
	h, err := windows.GetStdHandle(windows.STD_ERROR_HANDLE)
	if err != nil || h == 0 || h == windows.InvalidHandle {
		return false
	}
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		// Might still be redirected to a file/pipe in CLI mode; check GetFileType.
		ft, _ := windows.GetFileType(h)
		return ft == windows.FILE_TYPE_CHAR || ft == windows.FILE_TYPE_PIPE || ft == windows.FILE_TYPE_DISK
	}
	return true
}

func (d *Daemon) onSidecarCrash(exitState string) {
	log.Printf("sidecar exited unexpectedly (%s); restarting in-process", exitState)
	notify("⚠️ 识别引擎异常退出，正在自动重启…", 4000)
	time.Sleep(2 * time.Second)
	if d.stopping.Load() {
		return
	}
	d.reloadSidecar()
}

// Toggle triggers a toggle via the running daemon's local HTTP endpoint.
func Toggle() error {
	addr := LoadConfig().Web
	if addr == "" || addr == "off" {
		return fmt.Errorf("未开启 web 接口 (config.toml 里 web = %q)，无法从命令行触发 toggle", addr)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post("http://"+addr+"/api/toggle", "application/json", nil)
	if err != nil {
		return fmt.Errorf("daemon not running? (%w)", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	fmt.Println(string(body))
	return nil
}

func recoveredMarker() string { return "" }

func canRestartDaemon() bool { return true }

func triggerRestart(d *Daemon) error {
	go d.reloadSidecar()
	return nil
}

func openURL(url string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &windows.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd.Start()
}

// Ensure struct padding assumption matches amd64 Windows.
var _ = unsafe.Sizeof(winInput{})
