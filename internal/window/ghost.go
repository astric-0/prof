package window

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	user32                         = syscall.NewLazyDLL("user32.dll")
	procEnumWindows                = user32.NewProc("EnumWindows")
	procFindWindowW                = user32.NewProc("FindWindowW")
	procGetWindowLongW             = user32.NewProc("GetWindowLongW")
	procSetWindowLongW             = user32.NewProc("SetWindowLongW")
	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procGetWindowThreadProcessId   = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible            = user32.NewProc("IsWindowVisible")
)

const (
	wsExLayered uintptr = 0x00080000
	lwaAlpha    uintptr = 0x02
)

// FindCurrentProcessWindow locates the main visible top-level HWND belonging to this process.
func FindCurrentProcessWindow() uintptr {
	targetPID := uint32(os.Getpid())
	var found uintptr

	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		var pid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid == targetPID {
			found = hwnd
			return 0 // stop enumeration
		}
		return 1
	})

	procEnumWindows.Call(cb, 0)
	return found
}

// FindByTitle returns the HWND for a top-level window matching the given title.
func FindByTitle(title string) uintptr {
	t, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return 0
	}
	h, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(t)))
	return h
}

// SetOpacity adjusts a window's overall alpha transparency (0.05 to 1.0).
func SetOpacity(hwnd uintptr, alpha float64) {
	if hwnd == 0 {
		return
	}

	var nIndex int32 = -20 // GWL_EXSTYLE
	style, _, _ := procGetWindowLongW.Call(hwnd, uintptr(nIndex))

	if alpha >= 0.995 {
		if style&wsExLayered != 0 {
			procSetWindowLongW.Call(hwnd, uintptr(nIndex), style&^wsExLayered)
		}
		return
	}

	if alpha < 0.05 {
		alpha = 0.05
	}

	if style&wsExLayered == 0 {
		procSetWindowLongW.Call(hwnd, uintptr(nIndex), style|wsExLayered)
	}

	b := byte(alpha * 255)
	procSetLayeredWindowAttributes.Call(hwnd, 0, uintptr(b), lwaAlpha)
}
