//go:build linux

package dictation

func updateTrayStatus(string)                          {}
func updateTrayConfig(mode, stripPunct, hotkey string) {}
func applyHotkeyLive(string) error                     { return nil }
