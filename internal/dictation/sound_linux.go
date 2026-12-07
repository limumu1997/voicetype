//go:build linux

package dictation

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

var (
	renderedMu sync.Mutex
	rendered   = map[string]bool{}
)

// cueFile renders the cue once into the runtime dir and returns its path.
func cueFile(name string, stop bool) (string, error) {
	which := "start"
	if stop {
		which = "stop"
	}
	path := filepath.Join(RuntimeDir(), fmt.Sprintf("voicetype-cue-%s-%s.wav", name, which))
	renderedMu.Lock()
	defer renderedMu.Unlock()
	if rendered[path] {
		return path, nil
	}
	c := cues[name][0]
	if stop {
		c = cues[name][1]
	}
	if err := os.WriteFile(path, c.render(), 0o644); err != nil {
		return "", err
	}
	rendered[path] = true
	return path, nil
}

// playCue plays the start or stop cue of a `sound` setting through PipeWire.
func playCue(setting string, stop bool, lead time.Duration) {
	name := soundName(setting)
	if name == "" {
		return
	}
	path, err := cueFile(name, stop)
	if err != nil {
		log.Printf("render cue: %v", err)
		return
	}
	cmd := exec.Command("pw-play", path)
	if err := cmd.Start(); err != nil {
		log.Printf("play cue: %v", err)
		return
	}
	go cmd.Wait()
	if lead > 0 {
		time.Sleep(lead)
	}
}
