//go:build windows

package setup

import (
	"fmt"
	"os/exec"

	"golang.org/x/sys/windows"

	"voicetype/internal/dictation"
)

// OpenConfig opens the daemon's settings page in the default Windows browser.
func OpenConfig() error {
	addr := dictation.LoadConfig().Web
	if addr == "" || addr == "off" {
		return fmt.Errorf("设置页已关闭 (config.toml 里 web = %q)", addr)
	}
	url := "http://" + addr + "/"
	fmt.Println(url)
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &windows.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd.Start()
}
