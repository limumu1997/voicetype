//go:build windows

package dictation

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winmm                 = windows.NewLazySystemDLL("winmm.dll")
	procWaveInGetNumDevs  = winmm.NewProc("waveInGetNumDevs")
	procWaveInGetDevCapsW = winmm.NewProc("waveInGetDevCapsW")
	procWaveInOpen        = winmm.NewProc("waveInOpen")
	procWaveInClose       = winmm.NewProc("waveInClose")
	procWaveInPrepareHdr  = winmm.NewProc("waveInPrepareHeader")
	procWaveInUnprepare   = winmm.NewProc("waveInUnprepareHeader")
	procWaveInAddBuffer   = winmm.NewProc("waveInAddBuffer")
	procWaveInStart       = winmm.NewProc("waveInStart")
	procWaveInStop        = winmm.NewProc("waveInStop")
	procWaveInReset       = winmm.NewProc("waveInReset")
	procPlaySoundW        = winmm.NewProc("PlaySoundW")
)

const (
	waveMapper     = ^uintptr(0) // WAVE_MAPPER = (UINT)-1
	waveFormatPCM  = 1
	callbackEvent  = 0x00050000
	whdrDone       = 0x00000001
	recSampleRate  = 16000
	recChannels    = 1
	recBits        = 16
	recBufBytes    = 3200 // 100ms at 16kHz mono s16
	recBufCount    = 4
)

type waveFormatEx struct {
	wFormatTag      uint16
	nChannels       uint16
	nSamplesPerSec  uint32
	nAvgBytesPerSec uint32
	nBlockAlign     uint16
	wBitsPerSample  uint16
	cbSize          uint16
}

type waveInCapsW struct {
	wMid           uint16
	wPid           uint16
	vDriverVersion uint32
	szPname        [32]uint16
	dwFormats      uint32
	wChannels      uint16
	wReserved1     uint16
}

type waveHdr struct {
	lpData          uintptr
	dwBufferLength  uint32
	dwBytesRecorded uint32
	dwUser          uintptr
	dwFlags         uint32
	dwLoops         uint32
	lpNext          uintptr
	reserved        uintptr
}

// ListSources enumerates Windows waveIn microphone devices.
func ListSources() []AudioSource {
	n, _, _ := procWaveInGetNumDevs.Call()
	var srcs []AudioSource
	for i := uintptr(0); i < n; i++ {
		var caps waveInCapsW
		r, _, _ := procWaveInGetDevCapsW.Call(i, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps))
		if r != 0 {
			continue
		}
		name := windows.UTF16ToString(caps.szPname[:])
		if name != "" {
			srcs = append(srcs, AudioSource{Name: name, Desc: name})
		}
	}
	return srcs
}

type recorder struct {
	hwi      uintptr
	evt      windows.Handle
	hdrs     []*waveHdr
	bufs     [][]byte
	pcmMu    sync.Mutex
	pcm      bytes.Buffer
	stopping atomic.Bool
	done     chan struct{}
}

func startRecording(source string) (*recorder, error) {
	devID := waveMapper
	if source != "" {
		n, _, _ := procWaveInGetNumDevs.Call()
		for i := uintptr(0); i < n; i++ {
			var caps waveInCapsW
			r, _, _ := procWaveInGetDevCapsW.Call(i, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps))
			if r == 0 && windows.UTF16ToString(caps.szPname[:]) == source {
				devID = i
				break
			}
		}
	}

	evt, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("CreateEvent: %w", err)
	}

	wfx := waveFormatEx{
		wFormatTag:      waveFormatPCM,
		nChannels:       recChannels,
		nSamplesPerSec:  recSampleRate,
		nBlockAlign:     recChannels * (recBits / 8),
		nAvgBytesPerSec: recSampleRate * recChannels * (recBits / 8),
		wBitsPerSample:  recBits,
	}

	var hwi uintptr
	r, _, _ := procWaveInOpen.Call(
		uintptr(unsafe.Pointer(&hwi)),
		devID,
		uintptr(unsafe.Pointer(&wfx)),
		uintptr(evt),
		0,
		callbackEvent,
	)
	if r != 0 {
		windows.CloseHandle(evt)
		return nil, fmt.Errorf("waveInOpen failed (code %d)", r)
	}

	rec := &recorder{
		hwi:  hwi,
		evt:  evt,
		hdrs: make([]*waveHdr, recBufCount),
		bufs: make([][]byte, recBufCount),
		done: make(chan struct{}),
	}

	cleanupOnErr := func() {
		procWaveInReset.Call(hwi)
		for _, h := range rec.hdrs {
			if h != nil {
				procWaveInUnprepare.Call(hwi, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h))
			}
		}
		procWaveInClose.Call(hwi)
		windows.CloseHandle(evt)
	}

	for i := range recBufCount {
		buf := make([]byte, recBufBytes)
		hdr := &waveHdr{
			lpData:         uintptr(unsafe.Pointer(&buf[0])),
			dwBufferLength: uint32(len(buf)),
		}
		if r, _, _ := procWaveInPrepareHdr.Call(hwi, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr)); r != 0 {
			cleanupOnErr()
			return nil, fmt.Errorf("waveInPrepareHeader failed (code %d)", r)
		}
		rec.bufs[i] = buf
		rec.hdrs[i] = hdr
		if r, _, _ := procWaveInAddBuffer.Call(hwi, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr)); r != 0 {
			cleanupOnErr()
			return nil, fmt.Errorf("waveInAddBuffer failed (code %d)", r)
		}
	}

	go rec.drainLoop()

	if r, _, _ := procWaveInStart.Call(hwi); r != 0 {
		rec.stopping.Store(true)
		windows.SetEvent(evt)
		<-rec.done
		cleanupOnErr()
		return nil, fmt.Errorf("waveInStart failed (code %d)", r)
	}
	return rec, nil
}

func (r *recorder) drainLoop() {
	defer close(r.done)
	for {
		windows.WaitForSingleObject(r.evt, 100)
		stopping := r.stopping.Load()
		for i, hdr := range r.hdrs {
			if hdr.dwFlags&whdrDone == 0 {
				continue
			}
			if hdr.dwBytesRecorded > 0 {
				n := min(int(hdr.dwBytesRecorded), len(r.bufs[i]))
				r.pcmMu.Lock()
				r.pcm.Write(r.bufs[i][:n])
				r.pcmMu.Unlock()
				hdr.dwBytesRecorded = 0
			}
			if !stopping {
				procWaveInAddBuffer.Call(r.hwi, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr))
			}
		}
		if stopping {
			return
		}
	}
}

func (r *recorder) stop() (string, error) {
	r.stopping.Store(true)
	procWaveInStop.Call(r.hwi)
	procWaveInReset.Call(r.hwi)
	windows.SetEvent(r.evt)
	<-r.done

	for _, hdr := range r.hdrs {
		procWaveInUnprepare.Call(r.hwi, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr))
	}
	procWaveInClose.Call(r.hwi)
	windows.CloseHandle(r.evt)
	runtime.KeepAlive(r.bufs)
	runtime.KeepAlive(r.hdrs)

	r.pcmMu.Lock()
	pcm := r.pcm.Bytes()
	r.pcmMu.Unlock()
	if len(pcm) == 0 {
		return "", fmt.Errorf("no audio captured")
	}

	f, err := os.CreateTemp("", "voicetype-*.wav")
	if err != nil {
		return "", fmt.Errorf("temp file: %w", err)
	}
	path := f.Name()

	wav := buildPCMWAV(pcm, recSampleRate, recChannels, recBits)
	if _, err := f.Write(wav); err != nil {
		f.Close()
		os.Remove(path)
		return "", fmt.Errorf("write wav: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("close wav: %w", err)
	}
	return path, nil
}

func buildPCMWAV(pcm []byte, rate, channels, bits int) []byte {
	byteRate := rate * channels * (bits / 8)
	blockAlign := channels * (bits / 8)
	var b bytes.Buffer
	b.Grow(44 + len(pcm))
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+len(pcm)))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint16(channels))
	binary.Write(&b, binary.LittleEndian, uint32(rate))
	binary.Write(&b, binary.LittleEndian, uint32(byteRate))
	binary.Write(&b, binary.LittleEndian, uint16(blockAlign))
	binary.Write(&b, binary.LittleEndian, uint16(bits))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(len(pcm)))
	b.Write(pcm)
	return b.Bytes()
}
