package setup

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"voicetype/internal/dictation"
)

// Doctor prints the status of every runtime dependency so problems are obvious.
func Doctor() {
	fmt.Println("voicetype doctor  (v" + dictation.Version + ")")
	fmt.Println("================")
	doctorPlatform()
}

func checkConfig(cfg dictation.Config) {
	lang := cfg.Lang
	if lang == "" {
		lang = "auto"
	}
	ok(fmt.Sprintf("config       backend=%s model=%s device=%s mode=%s lang=%s", cfg.Backend, cfg.Model, cfg.Device, cfg.Mode, lang))
	// A local model dir can't be checked by name; just make sure it exists.
	if dictation.IsAbsModelPath(cfg.Model) {
		if _, err := os.Stat(cfg.Model); err != nil {
			bad("config       本地模型目录不存在: " + cfg.Model)
		}
		return
	}
	// Otherwise the single `model` key must match the backend by name.
	var mismatch bool
	switch cfg.Backend {
	case "qwen":
		mismatch = !strings.HasPrefix(cfg.Model, "Qwen/")
	case "funasr":
		mismatch = !strings.HasPrefix(cfg.Model, "FunAudioLLM/") && !strings.Contains(cfg.Model, "paraformer")
	default:
		mismatch = strings.Contains(cfg.Model, "/")
	}
	if mismatch {
		warn(fmt.Sprintf("config       model=%s 看起来不属于 backend=%s — 会加载失败", cfg.Model, cfg.Backend))
	}
}

func checkHotwords() {
	data, err := os.ReadFile(dictation.HotwordsPath())
	if err != nil {
		warn("hotwords     无热词表 (" + dictation.HotwordsPath() + ")")
		return
	}
	n := 0
	for _, line := range strings.Split(string(data), "\n") {
		if w, _, _ := strings.Cut(line, "#"); strings.TrimSpace(w) != "" {
			n++
		}
	}
	ok(fmt.Sprintf("hotwords     %d 个 (%s)", n, dictation.HotwordsPath()))
}

func checkGPU() {
	out, err := exec.Command("nvidia-smi",
		"--query-gpu=name,memory.total", "--format=csv,noheader").Output()
	if err != nil {
		warn("nvidia-smi  无 GPU 或驱动 — 将回退到 CPU 转写")
		return
	}
	ok("GPU          " + trim(string(out)))
}

func checkSidecar(cfg dictation.Config) {
	dir := dictation.BackendDir(cfg.Backend)
	if _, err := os.Stat(filepath.Join(dir, ".venv")); err != nil {
		bad(fmt.Sprintf("sidecar      %s 后端环境未安装 (%s) — 运行 `voicetype setup`", cfg.Backend, dir))
		return
	}
	ok(fmt.Sprintf("sidecar      %s @ %s", cfg.Backend, dir))
}

func ok(s string)   { fmt.Println("  ✅ " + s) }
func warn(s string) { fmt.Println("  ⚠️  " + s) }
func bad(s string)  { fmt.Println("  ❌ " + s) }

func trim(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == ' ' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
