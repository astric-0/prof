//go:build windows

package window

import (
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	procMessageBoxW      = user32.NewProc("MessageBoxW")
	procShowWindow       = user32.NewProc("ShowWindow")
	procSetForeground    = user32.NewProc("SetForegroundWindow")
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procGetClipboardData = user32.NewProc("GetClipboardData")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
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

// FocusWindow restores and brings hwnd to the foreground.
func FocusWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	procShowWindow.Call(hwnd, swRestore)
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
