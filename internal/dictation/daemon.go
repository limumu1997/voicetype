package dictation

import (
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// Daemon owns the warm sidecar and the recording state machine, and serves
// commands plus the config web UI.
type Daemon struct {
	cfg Config
	kbd *virtualKeyboard

	mu         sync.Mutex
	rec        *recorder // non-nil while recording
	sound      string    // cue setting; changed live from the web UI
	mode       string    // output mode: "paste" | "clipboard"
	stripPunct string    // "on" | "off"
	hotkey     string    // Windows global hotkey string
	sc         *sidecar  // nil until the model has loaded
	loadErr    error     // why the sidecar failed to start, if it did
	sidecarGen uint64    // incremented on reload so old sidecar exits don't trigger crash recovery
	reloading  atomic.Bool
	stopping   atomic.Bool
}

func newDaemon(cfg Config, kbd *virtualKeyboard) *Daemon {
	return &Daemon{
		cfg:        cfg,
		kbd:        kbd,
		sound:      cfg.Sound,
		mode:       cfg.Mode,
		stripPunct: cfg.StripPunct,
		hotkey:     cfg.Hotkey,
	}
}

func (d *Daemon) getMode() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.mode
}

func (d *Daemon) setMode(v string) {
	d.mu.Lock()
	d.mode = v
	d.mu.Unlock()
}

func (d *Daemon) getStripPunct() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.stripPunct
}

func (d *Daemon) setStripPunct(v string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stripPunct = v
}

func (d *Daemon) getHotkey() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.hotkey
}

func (d *Daemon) setHotkey(v string) {
	d.mu.Lock()
	d.hotkey = v
	d.mu.Unlock()
}

// loadSidecar starts the model and watches it. A failed load is retried a few
// times (a transient OOM or a kill mid-load shouldn't stick), then kept for the
// web UI rather than exiting: restarting on a bad config would just crash-loop.
func (d *Daemon) loadSidecar(gen uint64) {
	d.mu.Lock()
	cfg := d.cfg
	d.mu.Unlock()

	t0 := time.Now()
	var sc *sidecar
	var err error
	for attempt, backoff := range []time.Duration{5 * time.Second, 15 * time.Second, 0} {
		if d.stopping.Load() {
			return
		}
		d.mu.Lock()
		stale := d.sidecarGen != gen
		d.mu.Unlock()
		if stale {
			return
		}
		log.Printf("starting sidecar (backend=%s model=%s device=%s compute=%s)...", cfg.Backend, cfg.Model, cfg.Device, cfg.Compute)
		if sc, err = startSidecar(cfg); err == nil || backoff == 0 {
			break
		}
		log.Printf("sidecar failed to start (attempt %d): %v; retrying in %s", attempt+1, err, backoff)
		time.Sleep(backoff)
	}

	d.mu.Lock()
	if d.sidecarGen != gen {
		d.mu.Unlock()
		if sc != nil {
			sc.close()
		}
		return
	}
	d.sc, d.loadErr = sc, err
	d.mu.Unlock()

	updateTrayStatus(d.status())

	if err != nil {
		log.Printf("sidecar failed to start: %v", err)
		notify("❌ 识别引擎启动失败（打开 voicetype config 查看）", 6000)
		return
	}
	took := time.Since(t0).Seconds()
	log.Printf("sidecar ready in %.1fs", took)

	what := "语音输入已就绪"
	if marker := recoveredMarker(); marker != "" {
		if _, err := os.Stat(marker); err == nil {
			os.Remove(marker)
			what = "语音输入已恢复"
		}
	}
	notify(fmt.Sprintf("🎙️ %s（%s，加载 %.0f 秒）", what, cfg.Backend, took), 4000)

	// Watch for unexpected sidecar death (OOM, CUDA error, timeout kill).
	<-sc.done
	if d.stopping.Load() {
		return
	}
	d.mu.Lock()
	isCurrent := d.sidecarGen == gen
	d.mu.Unlock()
	if !isCurrent {
		return
	}
	d.onSidecarCrash(sc.exitState)
}

// reloadSidecar closes the current sidecar (if any), reloads config.toml, and
// starts a fresh sidecar inside the same process (used on Windows).
func (d *Daemon) reloadSidecar() {
	if !d.reloading.CompareAndSwap(false, true) {
		return
	}
	defer d.reloading.Store(false)

	cfg := LoadConfig()
	d.mu.Lock()
	if d.rec != nil {
		d.mu.Unlock()
		notify("⚠️ 正在录音，请结束后再重启识别引擎", 3000)
		return
	}
	d.sidecarGen++
	gen := d.sidecarGen
	oldSc := d.sc
	d.sc = nil
	d.loadErr = nil
	d.cfg = cfg
	d.sound = cfg.Sound
	d.mode = cfg.Mode
	d.stripPunct = cfg.StripPunct
	d.hotkey = cfg.Hotkey
	d.mu.Unlock()

	updateTrayConfig(cfg.Mode, cfg.StripPunct, cfg.Hotkey)
	updateTrayStatus("loading")
	if oldSc != nil {
		oldSc.close()
	}
	d.loadSidecar(gen)
}

// status is one of recording | idle | loading | error.
func (d *Daemon) status() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.rec != nil:
		return "recording"
	case d.sc != nil:
		return "idle"
	case d.loadErr != nil:
		return "error"
	}
	return "loading"
}

// engine returns the loaded sidecar, or nil plus a user-facing reason.
func (d *Daemon) engine() (*sidecar, string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.sc != nil:
		return d.sc, ""
	case d.loadErr != nil:
		return nil, "❌ 识别引擎启动失败（打开 voicetype config 查看）"
	}
	return nil, "⏳ 模型加载中，请稍后再试"
}

// toggle flips between idle and recording. On the stop edge it transcribes the
// captured audio and outputs the result according to mode ("paste" or "clipboard").
func (d *Daemon) toggle() string {
	sc, why := d.engine()
	if sc == nil {
		notify(why, 3000)
		return d.status()
	}

	d.mu.Lock()
	if d.rec == nil {
		// Let the cue's loud body finish so the mic doesn't pick it up; its
		// faint tail rings on into the recording.
		playCue(d.sound, false, 250*time.Millisecond)
		r, err := startRecording(d.cfg.Source)
		if err != nil {
			d.mu.Unlock()
			log.Printf("start recording: %v", err)
			notify("❌ 录音失败: "+err.Error(), 4000)
			return "error"
		}
		d.rec = r
		d.mu.Unlock()
		updateTrayStatus("recording")
		notify("🎤 录音中… 再按一次结束", 0)
		time.AfterFunc(maxRecording, func() { d.autoStop(r) })
		return "recording"
	}

	// Stop edge: take ownership of the recorder, then release the lock so a new
	// toggle isn't blocked by transcription.
	r := d.rec
	d.rec = nil
	sound := d.sound
	mode := d.mode
	stripPunct := d.stripPunct
	lang := d.cfg.Lang
	d.mu.Unlock()
	updateTrayStatus("idle")
	closeNotify() // drop the "recording" banner now, not after transcription (~20ms)

	wav, err := r.stop()
	playCue(sound, true, 0)
	if err != nil {
		log.Printf("stop recording: %v", err)
		notify("❌ "+err.Error(), 4000)
		return "error"
	}
	defer os.Remove(wav)

	// Look up the focus while the model runs when we're going to paste.
	focusc := make(chan FocusKind, 1)
	if mode != "clipboard" {
		go func() { focusc <- DetectFocus() }()
	} else {
		focusc <- FocusUnknown
	}

	text, err := sc.transcribe(wav, lang)
	if err != nil {
		log.Printf("transcribe: %v", err)
		notify("❌ 转写失败: "+err.Error(), 4000)
		return "error"
	}
	if text == "" {
		log.Printf("transcribed nothing")
		notify("🤔 没听清（无内容）", 2000)
		return "empty"
	}
	text = applyRules(text, loadRules())
	if stripPunct == "on" {
		text = stripTrailingPunct(text)
	}
	if text == "" {
		log.Printf("transcribed nothing after post-processing")
		notify("🤔 没听清（无内容）", 2000)
		return "empty"
	}

	if mode == "clipboard" {
		if err := copyToClipboard(text); err != nil {
			log.Printf("copy to clipboard: %v", err)
			notify("❌ 复制到剪贴板失败: "+err.Error(), 4000)
			return "error"
		}
		log.Printf("transcribed %d chars (clipboard mode)", len([]rune(text)))
		notify("📋 已复制到剪贴板", 2500)
		return "copied"
	}

	focus := <-focusc
	log.Printf("transcribed %d chars, focus=%s", len([]rune(text)), focus)
	pasted, err := typeText(d.kbd, text, focus)
	if err != nil {
		log.Printf("paste (focus=%s): %v", focus, err)
		notify("⚠️ 已转写，但粘贴失败，内容已在剪贴板可手动粘贴", 4000)
		return "copied"
	}
	if !pasted {
		log.Printf("no input focused; left on clipboard")
		notify("📋 没有输入框，已存入剪贴板（GPaste 可找回）", 3000)
		return "copied"
	}
	// Keep GPaste's history clean, but only where the paste surely landed:
	// with an unknown focus the history entry is the fallback.
	if focus == FocusEditable || focus == FocusTerminal {
		go forgetPasted(text)
	}
	// No success notification: the pasted text and the stop cue are the
	// feedback, and the recording banner is already gone.
	return "ok"
}

// maxRecording caps a recording whose second press never came, so it can't
// grow without bound and then blow the sidecar's transcribe timeout.
var maxRecording = 5 * time.Minute

// autoStop ends recording r if it is still the active one once the cap hits.
func (d *Daemon) autoStop(r *recorder) {
	d.mu.Lock()
	active := d.rec == r
	d.mu.Unlock()
	if !active {
		return
	}
	log.Printf("recording hit the %s cap; stopping", maxRecording)
	d.toggle()
	notify(fmt.Sprintf("⏱️ 录音已满 %.0f 分钟，已自动结束并转写", maxRecording.Minutes()), 4000)
}
