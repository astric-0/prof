package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Settings holds user-configurable app preferences persisted to ~/.prof-app/settings.json.
type Settings struct {
	Theme             string  `json:"theme"`             // "light" | "dark" | "black"
	GhostMode         bool    `json:"ghostMode"`         // fade window when cursor leaves
	GhostOpacity      float64 `json:"ghostOpacity"`      // target opacity when ghosted (0.05 - 0.85)
	ActiveOpacity     float64 `json:"activeOpacity"`     // opacity when cursor is on window (0.50 - 1.00)
	FadeDelayMs       int     `json:"fadeDelayMs"`       // ms to wait before fading after mouse leave
	ShowVisibilityBar bool    `json:"showVisibilityBar"` // show compact visibility control strip
	AlwaysOnTop       bool    `json:"alwaysOnTop"`       // pin above other windows
	Model             string  `json:"model"`             // agy model override ("" = default)
	Effort            string  `json:"effort"`            // "" | "low" | "medium" | "high"
	AutoFork          bool    `json:"autoFork"`          // auto-create new tab when subject shifts
	DefaultProfID     string  `json:"defaultProfId"`     // "auto" | "dev" | "phil"
	LessonsDir        string  `json:"lessonsDir"`        // lesson save path
	DockSide          string  `json:"dockSide"`          // "right" | "left"
	FontScale         float64 `json:"fontScale"`         // text size multiplier (0.85 / 1.0 / 1.15)
	ReplyLength       int     `json:"replyLength"`       // 1=Terse .. 5=Deep Dive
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
		Model:             "",
		Effort:            "",
		AutoFork:          true,
		DefaultProfID:     "auto",
		LessonsDir:        `C:\Notes\lessons`,
		DockSide:          "right",
		FontScale:         1.0,
		ReplyLength:       3,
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
		_ = json.Unmarshal(data, &s.current)
	} else {
		// Persist initial defaults on first launch.
		_ = s.Save(s.current)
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
	if s.current.ReplyLength < 1 || s.current.ReplyLength > 5 {
		s.current.ReplyLength = d.ReplyLength
	}

	return s, nil
}

// Get returns the current settings snapshot.
func (s *SettingsStore) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

// Save persists settings to disk and updates the in-memory copy.
func (s *SettingsStore) Save(settings Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if settings.GhostOpacity < 0.05 {
		settings.GhostOpacity = 0.05
	} else if settings.GhostOpacity > 1.0 {
		settings.GhostOpacity = 1.0
	}
	if settings.ActiveOpacity < 0.30 {
		settings.ActiveOpacity = 0.30
	} else if settings.ActiveOpacity > 1.0 {
		settings.ActiveOpacity = 1.0
	}
	if settings.ReplyLength < 1 {
		settings.ReplyLength = 1
	} else if settings.ReplyLength > 5 {
		settings.ReplyLength = 5
	}
	s.current = settings
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	_ = os.MkdirAll(filepath.Dir(s.path), 0o755)
	return os.WriteFile(s.path, data, 0o644)
}
