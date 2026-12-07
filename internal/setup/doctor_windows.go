//go:build windows

package setup

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"time"

	"voicetype/internal/dictation"
)

func doctorPlatform() {
	cfg := dictation.LoadConfig()

	checkUV()
	checkAudioSources()
	checkGPU()
	checkConfig(cfg)
	checkHotkey(cfg)
	checkSidecar(cfg)
	checkHotwords()
	checkLogPath()
	checkDaemon(cfg)
}

func checkUV() {
	uv := dictation.FindUV()
	if _, err := exec.LookPath(uv); err == nil {
		ok("uv           Python 环境 (" + uv + ")")
		return
	}
	if _, err := os.Stat(uv); err == nil {
		ok("uv           Python 环境 (" + uv + ")")
		return
	}
	bad("uv           缺失 — 安装见 https://docs.astral.sh/uv/")
}

func checkAudioSources() {
	srcs := dictation.ListSources()
	if len(srcs) == 0 {
		bad("mic          未检测到 Windows 录音设备 (winmm)")
		return
	}
	ok(fmt.Sprintf("mic          检测到 %d 个录音设备 (默认首项: %s)", len(srcs), srcs[0].Name))
}

func checkHotkey(cfg dictation.Config) {
	if _, _, err := dictation.ParseHotkey(cfg.Hotkey); err != nil {
		bad(fmt.Sprintf("hotkey       %q 无效: %v", cfg.Hotkey, err))
		return
	}
	ok("hotkey       " + cfg.Hotkey)
}

func checkLogPath() {
	if p := dictation.LogFilePath(); p != "" {
		ok("log          " + p)
	}
}

func checkDaemon(cfg dictation.Config) {
	if cfg.Web == "" || cfg.Web == "off" {
		warn("daemon       web 已关闭，无法检查运行状态")
		return
	}
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get("http://" + cfg.Web + "/api/state")
	if err != nil {
		warn("daemon       未运行 — 双击 voicetype-gui.exe 或运行 `voicetype daemon`")
		return
	}
	resp.Body.Close()
	ok("daemon       运行中 (http://" + cfg.Web + "/)")
}
