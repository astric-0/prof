package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Settings holds user-configurable app preferences persisted to ~/.prof-app/settings.json.
type Settings struct {
	Theme             string  `json:"theme"`             // "light" | "dark" | "black"
	GhostMode         bool    `json:"ghostMode"`         // fade window when cursor leaves
	GhostOpacity      float64 `json:"ghostOpacity"`      // target opacity when ghosted (0.05 - 1.00)
	ActiveOpacity     float64 `json:"activeOpacity"`     // opacity when cursor is on window (0.40 - 1.00)
	FadeDelayMs       int     `json:"fadeDelayMs"`       // ms to wait before fading after mouse leave
	ShowVisibilityBar bool    `json:"showVisibilityBar"` // show compact visibility control strip
	AlwaysOnTop       bool              `json:"alwaysOnTop"`       // pin above other windows
	Agent             string            `json:"agent"`             // active ACP agent ID (default "agy")
	Model             string            `json:"model"`             // active model override ("" = agent default)
	AgentModels       map[string]string `json:"agentModels,omitempty"` // remembered model per agent ID
	Effort            string            `json:"effort"`            // "" | "low" | "medium" | "high" | "xhigh"
	AutoFork          bool    `json:"autoFork"`          // auto-create new tab when subject shifts
	DefaultProfID     string  `json:"defaultProfId"`     // "auto" | "dev" | "phil"
	LessonsDir        string  `json:"lessonsDir"`        // lesson save path
	DockSide          string  `json:"dockSide"`          // "right" | "left"
	FontScale         float64 `json:"fontScale"`         // text size multiplier (0.85 / 1.0 / 1.15)
	ReplyLength       int     `json:"replyLength"`       // 1=Terse .. 5=Deep Dive
	Hotkey            string  `json:"hotkey"`            // instant in-app focus/un-fade hotkey (default "Shift+Alt+P")
	LaunchHotkey      string  `json:"launchHotkey"`      // Start Menu .lnk cold-launch hotkey (default "Ctrl+Alt+P")
}

func defaultLessonsDir() string {
	const legacyNotes = `C:\Notes\lessons`
	if info, err := os.Stat(legacyNotes); err == nil && info.IsDir() {
		return legacyNotes
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "Documents", "Prof", "lessons")
	}
	return legacyNotes
}

// DefaultSettings returns sensible defaults for a fresh install.
func DefaultSettings() Settings {
	return Settings{
		Theme:             "dark",
		GhostMode:         true,
		GhostOpacity:      0.22,
		ActiveOpacity:     1.0,
		FadeDelayMs:       500,
		ShowVisibilityBar: true,
		AlwaysOnTop:       true,
		Agent:             "agy",
		Model:             "",
		AgentModels:       map[string]string{},
		Effort:            "",
		AutoFork:          true,
		DefaultProfID:     "auto",
		LessonsDir:        defaultLessonsDir(),
		DockSide:          "right",
		FontScale:         1.0,
		ReplyLength:       3,
		Hotkey:            "Shift+Alt+P",
		LaunchHotkey:      "Ctrl+Alt+P",
	}
}

// SettingsStore manages reading/writing settings.json in the data directory.
type SettingsStore struct {
	mu      sync.Mutex
	path    string
	current Settings
}

// NewSettingsStore loads settings from disk or creates defaults.
func NewSettingsStore(dataDir string) (*SettingsStore, error) {
	p := filepath.Join(dataDir, "settings.json")
	s := &SettingsStore{path: p, current: DefaultSettings()}

	data, err := os.ReadFile(p)
	if err == nil {
		if err := json.Unmarshal(data, &s.current); err != nil {
			return nil, fmt.Errorf("corrupt %s: %w", p, err)
		}
	} else if os.IsNotExist(err) {
		if err := s.Save(s.current); err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("read %s: %w", p, err)
	}

	// Back-fill zero-value fields with defaults.
	d := DefaultSettings()
	if s.current.Theme == "" {
		s.current.Theme = d.Theme
	}
	if s.current.GhostOpacity <= 0 {
		s.current.GhostOpacity = d.GhostOpacity
	}
	if s.current.ActiveOpacity <= 0 {
		s.current.ActiveOpacity = d.ActiveOpacity
	}
	if s.current.FadeDelayMs < 0 {
		s.current.FadeDelayMs = d.FadeDelayMs
	}
	if s.current.FontScale <= 0 {
		s.current.FontScale = d.FontScale
	}
	if s.current.LessonsDir == "" {
		s.current.LessonsDir = d.LessonsDir
	}
	if s.current.DockSide == "" {
		s.current.DockSide = d.DockSide
	}
	if s.current.DefaultProfID == "" {
		s.current.DefaultProfID = d.DefaultProfID
	}
	if s.current.Agent == "" {
		s.current.Agent = d.Agent
	}
	if s.current.AgentModels == nil {
		s.current.AgentModels = make(map[string]string)
	}
	if s.current.Model != "" && s.current.AgentModels[s.current.Agent] == "" {
		s.current.AgentModels[s.current.Agent] = s.current.Model
	}
	if s.current.ReplyLength < 1 || s.current.ReplyLength > 5 {
		s.current.ReplyLength = d.ReplyLength
	}
	if s.current.Hotkey == "" || s.current.LaunchHotkey == "" {
		// Preserve explicit "" only if user cleared it; on fresh/legacy config, back-fill defaults.
		var raw map[string]json.RawMessage
		if len(data) == 0 || json.Unmarshal(data, &raw) == nil {
			if s.current.Hotkey == "" && (len(data) == 0 || raw["hotkey"] == nil) {
				s.current.Hotkey = d.Hotkey
			}
			if s.current.LaunchHotkey == "" && (len(data) == 0 || raw["launchHotkey"] == nil) {
				s.current.LaunchHotkey = d.LaunchHotkey
			}
		}
	}

	return s, nil
}

// Get returns a copy of the active settings.
func (s *SettingsStore) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := s.current
	if s.current.AgentModels != nil {
		cp.AgentModels = make(map[string]string, len(s.current.AgentModels))
		for k, v := range s.current.AgentModels {
			cp.AgentModels[k] = v
		}
	}
	return cp
}

// Save clamps and persists settings to disk atomically.
func (s *SettingsStore) Save(next Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if next.GhostOpacity < 0.05 {
		next.GhostOpacity = 0.05
	}
	if next.GhostOpacity > 1.0 {
		next.GhostOpacity = 1.0
	}
	if next.ActiveOpacity < 0.40 {
		next.ActiveOpacity = 0.40
	}
	if next.ActiveOpacity > 1.0 {
		next.ActiveOpacity = 1.0
	}
	if next.FadeDelayMs < 0 {
		next.FadeDelayMs = 0
	}
	if next.FadeDelayMs > 3000 {
		next.FadeDelayMs = 3000
	}
	if next.LessonsDir == "" {
		next.LessonsDir = s.current.LessonsDir
		if next.LessonsDir == "" {
			next.LessonsDir = defaultLessonsDir()
		}
	}
	if next.DockSide != "left" && next.DockSide != "right" {
		next.DockSide = "right"
	}
	if next.FontScale < 0.75 || next.FontScale > 1.35 {
		next.FontScale = 1.0
	}
	if next.ReplyLength < 1 {
		next.ReplyLength = 1
	}
	if next.ReplyLength > 5 {
		next.ReplyLength = 5
	}
	if next.Agent == "" {
		next.Agent = s.current.Agent
		if next.Agent == "" {
			next.Agent = "agy"
		}
	}
	mergedModels := make(map[string]string, len(s.current.AgentModels)+len(next.AgentModels)+1)
	for k, v := range s.current.AgentModels {
		mergedModels[k] = v
	}
	for k, v := range next.AgentModels {
		mergedModels[k] = v
	}
	mergedModels[next.Agent] = next.Model
	next.AgentModels = mergedModels

	s.current = next
	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.path, b)
}
