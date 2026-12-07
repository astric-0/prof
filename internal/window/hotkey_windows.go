//go:build windows

package window

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procRegisterHotKey     = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procPeekMessageW       = user32.NewProc("PeekMessageW")
	procPostThreadMessageW = user32.NewProc("PostThreadMessageW")
	procGetCurrentThreadId = kernel32.NewProc("GetCurrentThreadId")
)

const (
	modAlt      uint32 = 0x0001
	modControl  uint32 = 0x0002
	modShift    uint32 = 0x0004
	modWin      uint32 = 0x0008
	modNoRepeat uint32 = 0x4000

	wmQuit   uint32 = 0x0012
	wmHotkey uint32 = 0x0312
	wmAppSet uint32 = 0x8001

	profHotkeyID uintptr = 0x5052 // "PR"
)

type winPoint struct {
	X int32
	Y int32
}

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

// HotkeyStatus reports whether the configured global hotkey is active.
type HotkeyStatus struct {
	Hotkey     string `json:"hotkey"`
	Active     bool   `json:"active"`
	Mode       string `json:"mode"` // "hotkey" | "shortcut" | "disabled" | "error"
	Error      string `json:"error,omitempty"`
}

// ParseHotkey parses a human-readable hotkey string (e.g. "Shift+Alt+P") into Win32 modifiers,
// virtual key code, and a canonical representation. An empty string disables the hotkey.
func ParseHotkey(spec string) (mods uint32, vk uint32, canonical string, err error) {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" || strings.EqualFold(trimmed, "none") {
		return 0, 0, "", nil
	}

	parts := strings.Split(trimmed, "+")
	var keyName string
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		switch strings.ToLower(tok) {
		case "ctrl", "control":
			mods |= modControl
		case "alt", "menu":
			mods |= modAlt
		case "shift":
			mods |= modShift
		case "win", "windows", "super", "meta":
			mods |= modWin
		default:
			if vk != 0 {
				return 0, 0, "", fmt.Errorf("hotkey %q has multiple main keys (%s and %s)", spec, keyName, tok)
			}
			parsedVK, canonKey, ok := parseVirtualKey(tok)
			if !ok {
				return 0, 0, "", fmt.Errorf("unsupported key %q in hotkey %q", tok, spec)
			}
			vk = parsedVK
			keyName = canonKey
		}
	}

	if mods == 0 {
		return 0, 0, "", fmt.Errorf("hotkey %q must include at least one modifier (Ctrl, Alt, Shift, or Win)", spec)
	}
	if vk == 0 {
		return 0, 0, "", fmt.Errorf("hotkey %q must include a main key (e.g. P, Space, F9)", spec)
	}

	var out []string
	if mods&modControl != 0 {
		out = append(out, "Ctrl")
	}
	if mods&modShift != 0 {
		out = append(out, "Shift")
	}
	if mods&modAlt != 0 {
		out = append(out, "Alt")
	}
	if mods&modWin != 0 {
		out = append(out, "Win")
	}
	out = append(out, keyName)
	return mods, vk, strings.Join(out, "+"), nil
}

func parseVirtualKey(tok string) (uint32, string, bool) {
	if len(tok) == 1 {
		ch := strings.ToUpper(tok)[0]
		if ch >= 'A' && ch <= 'Z' {
			return uint32(ch), string(ch), true
		}
		if ch >= '0' && ch <= '9' {
			return uint32(ch), string(ch), true
		}
	}

	upper := strings.ToUpper(tok)
	if strings.HasPrefix(upper, "F") && len(upper) >= 2 && len(upper) <= 3 {
		if n, err := strconv.Atoi(upper[1:]); err == nil && n >= 1 && n <= 24 {
			return 0x70 + uint32(n-1), fmt.Sprintf("F%d", n), true
		}
	}

	switch upper {
	case "SPACE", " ":
		return 0x20, "Space", true
	case "TAB":
		return 0x09, "Tab", true
	case "ENTER", "RETURN":
		return 0x0D, "Enter", true
	case "BACK", "BACKSPACE":
		return 0x08, "Backspace", true
	case "INS", "INSERT":
		return 0x2D, "Insert", true
	case "DEL", "DELETE":
		return 0x2E, "Delete", true
	case "HOME":
		return 0x24, "Home", true
	case "END":
		return 0x23, "End", true
	case "PGUP", "PAGEUP":
		return 0x21, "PageUp", true
	case "PGDN", "PAGEDOWN":
		return 0x22, "PageDown", true
	case "UP", "ARROWUP":
		return 0x26, "Up", true
	case "DOWN", "ARROWDOWN":
		return 0x28, "Down", true
	case "LEFT", "ARROWLEFT":
		return 0x25, "Left", true
	case "RIGHT", "ARROWRIGHT":
		return 0x27, "Right", true
	case "`", "BACKQUOTE":
		return 0xC0, "`", true
	case "-", "MINUS":
		return 0xBD, "-", true
	case "=", "EQUAL":
		return 0xBB, "=", true
	case "[", "BRACKETLEFT":
		return 0xDB, "[", true
	case "]", "BRACKETRIGHT":
		return 0xDD, "]", true
	case `\`, "BACKSLASH":
		return 0xDC, `\`, true
	case ";", "SEMICOLON":
		return 0xBA, ";", true
	case "'", "QUOTE":
		return 0xDE, "'", true
	case ",", "COMMA":
		return 0xBC, ",", true
	case ".", "PERIOD":
		return 0xBE, ".", true
	case "/", "SLASH":
		return 0xBF, "/", true
	}
	return 0, "", false
}

type hotkeyReq struct {
	spec           string
	shortcutActive bool
	reply          chan HotkeyStatus
}

// HotkeyManager registers and listens for a single global Win32 hotkey on a dedicated OS thread.
type HotkeyManager struct {
	mu       sync.Mutex
	setMu    sync.Mutex
	tid      uint32
	closed   bool
	status   HotkeyStatus
	reqCh    chan hotkeyReq
	doneCh   chan struct{}
	onHotkey func()
}

// NewHotkeyManager starts a dedicated Win32 message-loop thread for global hotkeys.
func NewHotkeyManager(onHotkey func()) *HotkeyManager {
	m := &HotkeyManager{
		reqCh:    make(chan hotkeyReq),
		doneCh:   make(chan struct{}),
		onHotkey: onHotkey,
		status:   HotkeyStatus{Mode: "disabled"},
	}
	ready := make(chan uint32, 1)
	go m.loop(ready)
	m.tid = <-ready
	return m
}

func (m *HotkeyManager) loop(ready chan<- uint32) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(m.doneCh)

	tidPtr, _, _ := procGetCurrentThreadId.Call()
	tid := uint32(tidPtr)

	// Force message queue creation before signaling ready.
	var msg winMsg
	procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
	ready <- tid

	registered := false
	defer func() {
		if registered {
			procUnregisterHotKey.Call(0, profHotkeyID)
		}
	}()

	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			return
		}
		switch msg.Message {
		case wmHotkey:
			if msg.WParam == profHotkeyID && m.onHotkey != nil {
				go m.onHotkey()
			}
		case wmAppSet:
			req := <-m.reqCh
			if registered {
				procUnregisterHotKey.Call(0, profHotkeyID)
				registered = false
			}
			mods, vk, canon, err := ParseHotkey(req.spec)
			if err != nil {
				st := HotkeyStatus{Hotkey: req.spec, Active: false, Mode: "error", Error: err.Error()}
				m.setStatus(st)
				req.reply <- st
				continue
			}
			if mods == 0 || vk == 0 {
				st := HotkeyStatus{Hotkey: "", Active: false, Mode: "disabled"}
				m.setStatus(st)
				req.reply <- st
				continue
			}

			ok, _, regErr := procRegisterHotKey.Call(0, profHotkeyID, uintptr(mods|modNoRepeat), uintptr(vk))
			if ok != 0 {
				registered = true
				st := HotkeyStatus{Hotkey: canon, Active: true, Mode: "hotkey"}
				m.setStatus(st)
				req.reply <- st
				continue
			}

			// If Windows Explorer already owns this hotkey via Prof.lnk, SingleInstanceLock will still wake Prof.
			if req.shortcutActive {
				st := HotkeyStatus{Hotkey: canon, Active: true, Mode: "shortcut"}
				m.setStatus(st)
				req.reply <- st
				continue
			}

			errMsg := fmt.Sprintf("Could not register %s (already in use by another app or Windows)", canon)
			if regErr != nil && regErr != syscall.Errno(0) {
				errMsg = fmt.Sprintf("Could not register %s: %v", canon, regErr)
			}
			st := HotkeyStatus{Hotkey: canon, Active: false, Mode: "error", Error: errMsg}
			m.setStatus(st)
			req.reply <- st
		}
	}
}

func (m *HotkeyManager) setStatus(st HotkeyStatus) {
	m.mu.Lock()
	m.status = st
	m.mu.Unlock()
}

// Status returns the most recent hotkey registration status.
func (m *HotkeyManager) Status() HotkeyStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// Set updates the active global hotkey. Empty string disables it.
func (m *HotkeyManager) Set(spec string, shortcutActive bool) HotkeyStatus {
	m.setMu.Lock()
	defer m.setMu.Unlock()

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return HotkeyStatus{Hotkey: spec, Mode: "disabled"}
	}
	tid := m.tid
	m.mu.Unlock()

	reply := make(chan HotkeyStatus, 1)
	procPostThreadMessageW.Call(uintptr(tid), uintptr(wmAppSet), 0, 0)
	m.reqCh <- hotkeyReq{spec: spec, shortcutActive: shortcutActive, reply: reply}
	return <-reply
}

// Close unregisters any active hotkey and stops the Win32 message loop.
func (m *HotkeyManager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	tid := m.tid
	m.mu.Unlock()

	procPostThreadMessageW.Call(uintptr(tid), uintptr(wmQuit), 0, 0)
	<-m.doneCh
}

// SyncLaunchShortcut creates or updates %APPDATA%\Microsoft\Windows\Start Menu\Programs\Prof.lnk
// with the configured hotkey when running from prof.exe, enabling cold-launch via Windows Explorer.
// Returns true if the Start Menu shortcut was configured with the requested hotkey.
func SyncLaunchShortcut(spec string) (bool, error) {
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Base(exe), "prof.exe") {
		return false, nil
	}

	appData := os.Getenv("APPDATA")
	if appData == "" {
		return false, nil
	}
	lnkPath := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Prof.lnk")

	mods, vk, canon, err := ParseHotkey(spec)
	if err != nil {
		return false, err
	}

	// Windows .lnk shortcuts do not support the Win key.
	if mods != 0 && (mods&modWin) != 0 {
		return false, fmt.Errorf("cold-launch Start Menu shortcut cannot use the Win key (use Ctrl, Shift, or Alt)")
	}

	lnkHotkey := ""
	if mods != 0 && vk != 0 {
		lnkHotkey = canon
	}

	if lnkHotkey == "" {
		if _, statErr := os.Stat(lnkPath); os.IsNotExist(statErr) {
			return false, nil
		}
	}

	psScript := fmt.Sprintf(
		`$s = (New-Object -ComObject WScript.Shell).CreateShortcut('%s'); $s.TargetPath = '%s'; $s.WorkingDirectory = '%s'; $s.Hotkey = '%s'; $s.Save()`,
		escapePSSingle(lnkPath),
		escapePSSingle(exe),
		escapePSSingle(filepath.Dir(exe)),
		escapePSSingle(lnkHotkey),
	)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", psScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		return false, fmt.Errorf("sync shortcut: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return lnkHotkey != "", nil
}

func escapePSSingle(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}
