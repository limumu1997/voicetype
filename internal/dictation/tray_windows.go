//go:build windows

package dictation

import (
	"fmt"
	"log"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32              = windows.NewLazySystemDLL("shell32.dll")
	gdi32                = windows.NewLazySystemDLL("gdi32.dll")
	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procRegisterHotKey      = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey    = user32.NewProc("UnregisterHotKey")
	procCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	procAppendMenuW         = user32.NewProc("AppendMenuW")
	procTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	procDestroyMenu         = user32.NewProc("DestroyMenu")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procCreateIconIndirect  = user32.NewProc("CreateIconIndirect")
	procDestroyIcon         = user32.NewProc("DestroyIcon")

	procCreateBitmap     = gdi32.NewProc("CreateBitmap")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmDestroy     = 0x0002
	wmCommand     = 0x0111
	wmHotkey      = 0x0312
	wmLButtonDbl  = 0x0203
	wmRButtonUp   = 0x0205
	wmUser        = 0x0400
	wmTrayIcon    = wmUser + 1
	wmUpdateTray  = wmUser + 2
	wmApplyHotkey = wmUser + 3
	wmQuitTray    = wmUser + 4

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010

	niifInfo    = 0x00000001
	niifWarning = 0x00000002
	niifError   = 0x00000003
	niifNosound = 0x00000010

	mfString    = 0x00000000
	mfChecked   = 0x00000008
	mfSeparator = 0x00000800
	mfGrayed    = 0x00000001

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020

	hotkeyID = 1
	trayID   = 1

	menuToggle  = 1001
	menuMode    = 1002
	menuPunct   = 1003
	menuConfig  = 1004
	menuRestart = 1005
	menuQuit    = 1006
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      winPoint
}

type winPoint struct{ x, y int32 }

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uTimeoutOrVer    uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         windows.GUID
	hBalloonIcon     uintptr
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

var tray struct {
	mu         sync.Mutex
	hwnd       uintptr
	daemon     *Daemon
	status     string
	mode       string
	stripPunct string
	hotkey     string
	icons      map[string]uintptr

	pendingHK *hotkeyReq
}

type hotkeyReq struct {
	spec string
	errc chan error
}

func runTray(d *Daemon, onQuit func()) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	tray.mu.Lock()
	tray.daemon = d
	tray.status = d.status()
	tray.mode = d.getMode()
	tray.stripPunct = d.getStripPunct()
	tray.hotkey = d.getHotkey()
	tray.icons = map[string]uintptr{
		"idle":      makeCircleIcon(0x1f, 0x8a, 0x4c), // green
		"recording": makeCircleIcon(0xd6, 0x30, 0x31), // red
		"loading":   makeCircleIcon(0xd4, 0x88, 0x06), // amber
		"error":     makeCircleIcon(0xc0, 0x39, 0x2b), // dark red
	}
	tray.mu.Unlock()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	clsName := windows.StringToUTF16Ptr("voicetypeTrayClass")
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(trayWndProc),
		hInstance:     hInst,
		lpszClassName: clsName,
	}
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassExW: %w", err)
	}

	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(clsName)),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("voicetype"))),
		0, 0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW: %w", err)
	}

	tray.mu.Lock()
	tray.hwnd = hwnd
	hk := tray.hotkey
	tray.mu.Unlock()

	addTrayIcon(hwnd)
	if hk != "" {
		if err := registerHotkeyOnThread(hwnd, hk); err != nil {
			log.Printf("register hotkey %q: %v", hk, err)
			notify(fmt.Sprintf("⚠️ 热键 %s 注册失败，可在设置页修改", hk), 5000)
		} else {
			log.Printf("global hotkey registered: %s", hk)
		}
	}

	var msg winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	procUnregisterHotKey.Call(hwnd, hotkeyID)
	deleteTrayIcon(hwnd)
	tray.mu.Lock()
	tray.hwnd = 0
	for _, h := range tray.icons {
		if h != 0 {
			procDestroyIcon.Call(h)
		}
	}
	tray.icons = nil
	tray.mu.Unlock()

	if onQuit != nil {
		onQuit()
	}
	return nil
}

func stopTray() {
	tray.mu.Lock()
	hwnd := tray.hwnd
	tray.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmQuitTray, 0, 0)
	}
}

func trayWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmHotkey:
		tray.mu.Lock()
		d := tray.daemon
		tray.mu.Unlock()
		if d != nil {
			go d.toggle()
		}
		return 0

	case wmTrayIcon:
		switch lParam {
		case wmRButtonUp:
			showTrayMenu(hwnd)
		case wmLButtonDbl:
			openConfigUI()
		}
		return 0

	case wmUpdateTray:
		refreshTrayIcon(hwnd)
		return 0

	case wmApplyHotkey:
		tray.mu.Lock()
		req := tray.pendingHK
		tray.pendingHK = nil
		tray.mu.Unlock()
		if req != nil {
			err := registerHotkeyOnThread(hwnd, req.spec)
			if err == nil {
				tray.mu.Lock()
				tray.hotkey = req.spec
				tray.mu.Unlock()
				refreshTrayIcon(hwnd)
			}
			req.errc <- err
		}
		return 0

	case wmCommand:
		handleMenuCommand(hwnd, uint32(wParam&0xFFFF))
		return 0

	case wmQuitTray:
		procDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func registerHotkeyOnThread(hwnd uintptr, spec string) error {
	mods, vk, err := ParseHotkey(spec)
	if err != nil {
		return err
	}
	procUnregisterHotKey.Call(hwnd, hotkeyID)
	r, _, callErr := procRegisterHotKey.Call(hwnd, hotkeyID, uintptr(mods), uintptr(vk))
	if r == 0 {
		// Restore previous hotkey if one was active so the user isn't left without any hotkey.
		tray.mu.Lock()
		prev := tray.hotkey
		tray.mu.Unlock()
		if prev != "" && prev != spec {
			if pm, pv, pe := ParseHotkey(prev); pe == nil {
				procRegisterHotKey.Call(hwnd, hotkeyID, uintptr(pm), uintptr(pv))
			}
		}
		return fmt.Errorf("热键 %q 已被其他程序占用或无效 (%v)", spec, callErr)
	}
	return nil
}

func applyHotkeyLive(spec string) error {
	if _, _, err := ParseHotkey(spec); err != nil {
		return err
	}
	tray.mu.Lock()
	hwnd := tray.hwnd
	if hwnd == 0 {
		tray.hotkey = spec
		tray.mu.Unlock()
		return nil
	}
	req := &hotkeyReq{spec: spec, errc: make(chan error, 1)}
	tray.pendingHK = req
	tray.mu.Unlock()

	procPostMessageW.Call(hwnd, wmApplyHotkey, 0, 0)
	return <-req.errc
}

func updateTrayStatus(status string) {
	tray.mu.Lock()
	tray.status = status
	hwnd := tray.hwnd
	tray.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmUpdateTray, 0, 0)
	}
}

func updateTrayConfig(mode, stripPunct, hotkey string) {
	tray.mu.Lock()
	if mode != "" {
		tray.mode = mode
	}
	if stripPunct != "" {
		tray.stripPunct = stripPunct
	}
	if hotkey != "" {
		tray.hotkey = hotkey
	}
	hwnd := tray.hwnd
	tray.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmUpdateTray, 0, 0)
	}
}

func trayTooltip() string {
	tray.mu.Lock()
	st, mode, hk := tray.status, tray.mode, tray.hotkey
	tray.mu.Unlock()
	label := map[string]string{
		"idle": "就绪", "recording": "录音中", "loading": "模型加载中", "error": "启动失败",
	}[st]
	if label == "" {
		label = st
	}
	modeStr := "自动粘贴"
	if mode == "clipboard" {
		modeStr = "仅剪贴板"
	}
	if hk != "" {
		return fmt.Sprintf("voicetype · %s | %s | 热键 %s", label, modeStr, hk)
	}
	return fmt.Sprintf("voicetype · %s | %s", label, modeStr)
}

func addTrayIcon(hwnd uintptr) {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = trayID
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayIcon
	nid.hIcon = currentTrayIcon()
	copyUTF16(nid.szTip[:], trayTooltip())
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func refreshTrayIcon(hwnd uintptr) {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = trayID
	nid.uFlags = nifIcon | nifTip
	nid.hIcon = currentTrayIcon()
	copyUTF16(nid.szTip[:], trayTooltip())
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func deleteTrayIcon(hwnd uintptr) {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = trayID
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func showBalloon(body string, infoFlags uint32) {
	tray.mu.Lock()
	hwnd := tray.hwnd
	tray.mu.Unlock()
	if hwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = trayID
	nid.uFlags = nifInfo
	nid.dwInfoFlags = infoFlags | niifNosound
	copyUTF16(nid.szInfoTitle[:], "voicetype")
	copyUTF16(nid.szInfo[:], body)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func currentTrayIcon() uintptr {
	tray.mu.Lock()
	defer tray.mu.Unlock()
	if h := tray.icons[tray.status]; h != 0 {
		return h
	}
	return tray.icons["loading"]
}

func showTrayMenu(hwnd uintptr) {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	tray.mu.Lock()
	st, mode, punct, hk := tray.status, tray.mode, tray.stripPunct, tray.hotkey
	tray.mu.Unlock()

	stLabel := map[string]string{
		"idle": "状态: 就绪", "recording": "状态: 录音中…", "loading": "状态: 模型加载中…", "error": "状态: 引擎启动失败",
	}[st]
	if stLabel == "" {
		stLabel = "状态: " + st
	}
	appendMenuItem(hMenu, mfGrayed|mfString, 0, stLabel)
	appendMenuItem(hMenu, mfSeparator, 0, "")

	toggleLabel := "开始/停止录音"
	if hk != "" {
		toggleLabel += " (" + hk + ")"
	}
	appendMenuItem(hMenu, mfString, menuToggle, toggleLabel)

	modeFlags := uintptr(mfString)
	if mode == "clipboard" {
		modeFlags |= mfChecked
	}
	appendMenuItem(hMenu, modeFlags, menuMode, "仅剪贴板模式（推荐游戏/LoL）")

	punctFlags := uintptr(mfString)
	if punct == "on" {
		punctFlags |= mfChecked
	}
	appendMenuItem(hMenu, punctFlags, menuPunct, "去掉句末标点")

	appendMenuItem(hMenu, mfSeparator, 0, "")
	appendMenuItem(hMenu, mfString, menuConfig, "打开设置页")
	appendMenuItem(hMenu, mfString, menuRestart, "重启识别引擎")
	appendMenuItem(hMenu, mfSeparator, 0, "")
	appendMenuItem(hMenu, mfString, menuQuit, "退出")

	var pt winPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)
	procTrackPopupMenu.Call(hMenu, tpmRightButton|tpmBottomAlign, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
}

func appendMenuItem(hMenu, flags, id uintptr, text string) {
	var ptr uintptr
	if text != "" {
		ptr = uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(text)))
	}
	procAppendMenuW.Call(hMenu, flags, id, ptr)
}

func handleMenuCommand(hwnd uintptr, id uint32) {
	tray.mu.Lock()
	d := tray.daemon
	tray.mu.Unlock()

	switch id {
	case menuToggle:
		if d != nil {
			go d.toggle()
		}
	case menuMode:
		if d != nil {
			next := "clipboard"
			if d.getMode() == "clipboard" {
				next = "paste"
			}
			d.setMode(next)
			if err := SaveConfig(map[string]string{"mode": next}); err != nil {
				log.Printf("save mode: %v", err)
			}
			updateTrayConfig(next, "", "")
		}
	case menuPunct:
		if d != nil {
			next := "on"
			if d.getStripPunct() == "on" {
				next = "off"
			}
			d.setStripPunct(next)
			if err := SaveConfig(map[string]string{"strip_punct": next}); err != nil {
				log.Printf("save strip_punct: %v", err)
			}
			updateTrayConfig("", next, "")
		}
	case menuConfig:
		openConfigUI()
	case menuRestart:
		if d != nil {
			go d.reloadSidecar()
		}
	case menuQuit:
		procDestroyWindow.Call(hwnd)
	}
}

func openConfigUI() {
	addr := LoadConfig().Web
	if addr == "" || addr == "off" {
		return
	}
	go func() {
		if err := openURL("http://" + addr + "/"); err != nil {
			log.Printf("open config ui: %v", err)
		}
	}()
}

func copyUTF16(dst []uint16, s string) {
	u16, err := windows.UTF16FromString(s)
	if err != nil {
		return
	}
	n := min(len(u16), len(dst)-1)
	copy(dst[:n], u16[:n])
	dst[n] = 0
}

func makeCircleIcon(r, g, b uint8) uintptr {
	const sz = 16
	px := make([]byte, sz*sz*4)
	cx, cy := 7.5, 7.5
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			dist2 := dx*dx + dy*dy
			off := (y*sz + x) * 4
			if dist2 <= 6.2*6.2 {
				// Premultiplied BGRA
				px[off+0] = b
				px[off+1] = g
				px[off+2] = r
				px[off+3] = 255
			} else if dist2 <= 7.4*7.4 {
				// Crisp white ring for visibility on light & dark taskbars
				px[off+0] = 245
				px[off+1] = 245
				px[off+2] = 245
				px[off+3] = 255
			}
		}
	}

	hColor, _, _ := procCreateBitmap.Call(sz, sz, 1, 32, uintptr(unsafe.Pointer(&px[0])))
	runtime.KeepAlive(px)
	if hColor == 0 {
		return 0
	}
	defer procDeleteObject.Call(hColor)

	var mask [sz * 2]byte // 16px wide = 2 bytes per row, 16 rows
	hMask, _, _ := procCreateBitmap.Call(sz, sz, 1, 1, uintptr(unsafe.Pointer(&mask[0])))
	if hMask == 0 {
		return 0
	}
	defer procDeleteObject.Call(hMask)

	ii := iconInfo{fIcon: 1, hbmMask: hMask, hbmColor: hColor}
	hIcon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return hIcon
}
