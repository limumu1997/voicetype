//go:build windows

package setup

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

const runRegPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// Service registers voicetype in the current user's Windows startup Run key.
// If voicetype-gui.exe sits beside the current binary, it is preferred so
// login autostart runs silently in the system tray without a console window.
func Service() error {
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	bin, _ = filepath.Abs(bin)
	gui := filepath.Join(filepath.Dir(bin), "voicetype-gui.exe")
	if _, err := os.Stat(gui); err == nil {
		bin = gui
	}

	k, _, err := registry.CreateKey(registry.CURRENT_USER, runRegPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open HKCU\\%s: %w", runRegPath, err)
	}
	defer k.Close()

	val := fmt.Sprintf("%q daemon", bin)
	if err := k.SetStringValue("voicetype", val); err != nil {
		return fmt.Errorf("set Run value: %w", err)
	}
	fmt.Printf("registered startup entry: HKCU\\%s\\voicetype = %s\n", runRegPath, val)
	fmt.Println("提示: 直接运行 voicetype-gui.exe（或 voicetype daemon）即可在后台托盘运行。")
	return nil
}
