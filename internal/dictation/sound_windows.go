//go:build windows

package dictation

import (
	"log"
	"sync"
	"time"
	"unsafe"
)

const (
	sndAsync     = 0x0001
	sndNodefault = 0x0002
	sndMemory    = 0x0004
)

var (
	cueCacheMu sync.Mutex
	cueCache   = map[string][]byte{}
)

func cueWAV(name string, stop bool) []byte {
	key := name + ":start"
	if stop {
		key = name + ":stop"
	}
	cueCacheMu.Lock()
	defer cueCacheMu.Unlock()
	if b, ok := cueCache[key]; ok {
		return b
	}
	c := cues[name][0]
	if stop {
		c = cues[name][1]
	}
	b := c.render()
	cueCache[key] = b
	return b
}

// playCue plays the synthesized cue from memory via winmm PlaySoundW.
func playCue(setting string, stop bool, lead time.Duration) {
	name := soundName(setting)
	if name == "" {
		return
	}
	wav := cueWAV(name, stop)
	if len(wav) == 0 {
		return
	}
	r, _, err := procPlaySoundW.Call(
		uintptr(unsafe.Pointer(&wav[0])),
		0,
		sndMemory|sndAsync|sndNodefault,
	)
	if r == 0 {
		log.Printf("play cue: %v", err)
	}
	if lead > 0 {
		time.Sleep(lead)
	}
}
