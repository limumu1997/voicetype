//go:build windows

package dictation

import (
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	ntdll                = windows.NewLazySystemDLL("ntdll.dll")
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procSendInput        = user32.NewProc("SendInput")
	procMapVirtualKeyW   = user32.NewProc("MapVirtualKeyW")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procRtlMoveMemory    = ntdll.NewProc("RtlMoveMemory")
)

const (
	cfUnicodeText  = 13
	gmemMoveable   = 0x0002
	inputKeyboard  = 1
	keyeventfKeyup = 0x0002
	vkControl      = 0x11
	vkV            = 0x56
	mapvkVkToVsc   = 0
)

type virtualKeyboard struct{}

func openKeyboard() (*virtualKeyboard, error) { return &virtualKeyboard{}, nil }
func (k *virtualKeyboard) close() error     { return nil }

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	_           uint32
	dwExtraInfo uintptr
	_           [8]byte // pad union to sizeof(MOUSEINPUT) = 32 bytes on amd64
}

type winInput struct {
	inputType uint32
	_         uint32
	ki        keybdInput
}

func copyToClipboard(text string) error {
	clean := strings.ReplaceAll(text, "\x00", "")
	u16, err := windows.UTF16FromString(clean)
	if err != nil {
		return err
	}
	byteLen := uintptr(len(u16) * 2)

	var opened bool
	for range 5 {
		r, _, _ := procOpenClipboard.Call(0)
		if r != 0 {
			opened = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !opened {
		return fmt.Errorf("OpenClipboard failed (clipboard busy)")
	}
	defer procCloseClipboard.Call()

	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("EmptyClipboard: %w", err)
	}

	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc: %w", err)
	}

	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock: %w", err)
	}
	procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&u16[0])), byteLen)
	procGlobalUnlock.Call(hMem)

	if r, _, err := procSetClipboardData.Call(cfUnicodeText, hMem); r == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData: %w", err)
	}
	// Ownership of hMem transfers to the OS after SetClipboardData succeeds.
	return nil
}

func typeText(_ *virtualKeyboard, text string, _ FocusKind) (bool, error) {
	if strings.TrimSpace(text) == "" {
		return false, nil
	}
	if err := copyToClipboard(text); err != nil {
		return false, err
	}
	time.Sleep(50 * time.Millisecond)
	if err := sendCtrlV(); err != nil {
		return false, err
	}
	return true, nil
}

func sendCtrlV() error {
	steps := []struct {
		vk    uint16
		flags uint32
	}{
		{vkControl, 0},
		{vkV, 0},
		{vkV, keyeventfKeyup},
		{vkControl, keyeventfKeyup},
	}
	for _, s := range steps {
		scan, _, _ := procMapVirtualKeyW.Call(uintptr(s.vk), mapvkVkToVsc)
		in := winInput{
			inputType: inputKeyboard,
			ki: keybdInput{
				wVk:     s.vk,
				wScan:   uint16(scan),
				dwFlags: s.flags,
			},
		}
		n, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
		if n != 1 {
			return fmt.Errorf("SendInput: %w", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil
}

func forgetPasted(string) {}
