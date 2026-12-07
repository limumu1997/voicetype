//go:build linux

package setup

import (
	"fmt"
	"net"
	"os"
	"os/exec"

	"voicetype/internal/dictation"
)

func doctorPlatform() {
	cfg := dictation.LoadConfig()

	checkCmd("pw-record", "录音 (PipeWire)")
	checkCmd("wl-copy", "剪贴板 (wl-clipboard)")
	checkCmd("notify-send", "桌面通知 (libnotify)")
	checkCmd("uv", "Python 环境 (uv)")

	checkUinput()
	checkGPU()
	checkConfig(cfg)
	checkSidecar(cfg)
	checkHotwords()
	checkFocus()
	checkDaemon()
}

func checkFocus() {
	err := exec.Command("python3", "-I", "-c",
		`import gi; gi.require_version("Atspi", "2.0"); from gi.repository import Atspi`).Run()
	if err != nil {
		warn("focus        系统 python3 载入不了 AT-SPI (缺 python3-gi / gir1.2-atspi-2.0) — 一律 Ctrl+V")
		return
	}
	k := dictation.DetectFocus()
	note := ""
	if k == dictation.FocusUnknown {
		note = "，焦点在 Chrome/Electron 等不暴露无障碍信息的程序里时就是这样"
	}
	ok(fmt.Sprintf("focus        AT-SPI 焦点识别可用 (当前: %s%s)", k, note))
}

func checkCmd(name, desc string) {
	if path, err := exec.LookPath(name); err == nil {
		ok(fmt.Sprintf("%-12s %s (%s)", name, desc, path))
	} else {
		bad(fmt.Sprintf("%-12s %s — 缺失", name, desc))
	}
}

func checkUinput() {
	f, err := os.OpenFile("/dev/uinput", os.O_WRONLY, 0)
	if err != nil {
		bad("/dev/uinput  无法写入 — 需要 input 组 + udev 规则: " + err.Error())
		return
	}
	f.Close()
	ok("/dev/uinput  可写 (虚拟键盘可用)")
}

func checkDaemon() {
	conn, err := net.Dial("unix", dictation.SocketPath())
	if err != nil {
		warn("daemon       未运行 — `systemctl --user start voicetype` 或 `voicetype daemon`")
		return
	}
	conn.Close()
	ok("daemon       运行中 (" + dictation.SocketPath() + ")")
}
