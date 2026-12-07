//go:build windows

package dictation

import (
	"log"
	"strings"
)

// notify logs the message and shows a non-blocking Windows tray balloon tip
// for status/error updates (recording state itself is reflected by the red
// tray icon + start/stop sound cues).
func notify(body string, timeoutMs int) {
	log.Printf("notice: %s", body)
	if timeoutMs == 0 {
		return
	}
	flag := uint32(niifInfo)
	switch {
	case strings.Contains(body, "❌"):
		flag = niifError
	case strings.Contains(body, "⚠️"):
		flag = niifWarning
	}
	showBalloon(body, flag)
}

func closeNotify() {}
