package logs

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Logger writes daily diagnostic logs under %LOCALAPPDATA%\prof\logs.
type Logger struct {
	mu  sync.Mutex
	dir string
}

// New creates a daily Logger rooted at %LOCALAPPDATA%\prof\logs.
func New() *Logger {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if h, err := os.UserHomeDir(); err == nil {
			base = filepath.Join(h, "AppData", "Local")
		} else {
			base = os.TempDir()
		}
	}
	return &Logger{dir: filepath.Join(base, "prof", "logs")}
}

// NewInDir creates a Logger writing into a specific directory (useful in tests).
func NewInDir(dir string) *Logger {
	return &Logger{dir: dir}
}

// Logf appends a timestamped formatted line to today's log file.
func (l *Logger) Logf(format string, args ...any) {
	if l == nil {
		return
	}
	now := time.Now()
	line := fmt.Sprintf("%s %s\n", now.Format("15:04:05.000"), fmt.Sprintf(format, args...))
	file := filepath.Join(l.dir, fmt.Sprintf("prof-%s.log", now.Format("2006-01-02")))

	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}
