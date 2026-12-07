//go:build windows

package window

import (
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	procMessageBoxW         = user32.NewProc("MessageBoxW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procIsIconic            = user32.NewProc("IsIconic")
	procSetForeground       = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop    = user32.NewProc("BringWindowToTop")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procAttachThreadInput   = user32.NewProc("AttachThreadInput")
	procOpenClipboard       = user32.NewProc("OpenClipboard")
	procCloseClipboard      = user32.NewProc("CloseClipboard")
	procGetClipboardData    = user32.NewProc("GetClipboardData")
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	procGlobalLock          = kernel32.NewProc("GlobalLock")
	procGlobalUnlock        = kernel32.NewProc("GlobalUnlock")
)

const (
	mbIconError   uintptr = 0x00000010
	swRestore     uintptr = 9
	cfUnicodeText uintptr = 13
)

// ShowErrorDialog displays a native Windows modal error dialog before or during Wails startup.
func ShowErrorDialog(title, message string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(message)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError)
}

// FocusWindow restores (if minimized) and brings hwnd to the foreground without taskbar flashing.
func FocusWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	curTID, _, _ := procGetCurrentThreadId.Call()
	fgHwnd, _, _ := procGetForegroundWindow.Call()
	var fgTID uintptr
	if fgHwnd != 0 && fgHwnd != hwnd {
		fgTID, _, _ = procGetWindowThreadProcessId.Call(fgHwnd, 0)
	}
	hwndTID, _, _ := procGetWindowThreadProcessId.Call(hwnd, 0)

	if fgTID != 0 && fgTID != curTID {
		procAttachThreadInput.Call(curTID, fgTID, 1)
		defer procAttachThreadInput.Call(curTID, fgTID, 0)
	}
	if hwndTID != 0 && hwndTID != curTID && hwndTID != fgTID {
		procAttachThreadInput.Call(curTID, hwndTID, 1)
		defer procAttachThreadInput.Call(curTID, hwndTID, 0)
	}

	iconic, _, _ := procIsIconic.Call(hwnd)
	if iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}
	procBringWindowToTop.Call(hwnd)
	procSetForeground.Call(hwnd)
}

// ReadClipboardText reads CF_UNICODETEXT from the Windows clipboard, capped at maxRunes.
func ReadClipboardText(maxRunes int) string {
	if maxRunes <= 0 {
		maxRunes = 6000
	}
	r, _, _ := procOpenClipboard.Call(0)
	if r == 0 {
		return ""
	}
	defer procCloseClipboard.Call()

	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return ""
	}
	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 {
		return ""
	}
	defer procGlobalUnlock.Call(h)

	// Read UTF-16 null-terminated buffer up to maxRunes*2 code units.
	limit := maxRunes * 2
	buf := make([]uint16, 0, 256)
	for i := 0; i < limit; i++ {
		ch := *(*uint16)(unsafe.Pointer(ptr + uintptr(i)*2))
		if ch == 0 {
			break
		}
		buf = append(buf, ch)
	}
	runes := utf16.Decode(buf)
	if len(runes) > maxRunes {
		runes = runes[:maxRunes]
	}
	return string(runes)
}
