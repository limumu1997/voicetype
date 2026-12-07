//go:build windows

package setup

import (
	"fmt"

	"voicetype/internal/dictation"
)

// Hotkey validates the Windows hotkey specification and saves it to config.toml.
func Hotkey(binding string) error {
	if _, _, err := dictation.ParseHotkey(binding); err != nil {
		return err
	}
	if err := dictation.SaveConfig(map[string]string{"hotkey": binding}); err != nil {
		return err
	}
	fmt.Printf("hotkey saved to %s: %s\n", dictation.ConfigPath(), binding)
	fmt.Println("若托盘正在运行，可在设置页直接修改并立即生效，或重启 voicetype。")
	return nil
}
