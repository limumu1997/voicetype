//go:build windows

package setup

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"

	"voicetype/internal/dictation"
)

// Uninstall removes the Windows startup Run registry entry.
func Uninstall() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runRegPath, registry.SET_VALUE)
	if err != nil {
		if !errors.Is(err, registry.ErrNotExist) {
			return err
		}
	} else {
		defer k.Close()
		if err := k.DeleteValue("voicetype"); err == nil {
			fmt.Println("removed startup entry HKCU\\" + runRegPath + "\\voicetype")
		}
	}
	fmt.Println("voicetype uninstalled (sidecar env kept at", dictation.DataDir()+")")
	return nil
}
