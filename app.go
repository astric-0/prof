package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"prof/internal/ai"
	"prof/internal/protocol"
	"prof/internal/store"
	"prof/internal/window"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App struct exposes backend methods to the Wails React frontend.
type App struct {
	ctx      context.Context
	dataDir  string
	profs    *store.ProfStore
	sessions *store.SessionStore
	lessons  *store.LessonStore
	settings *store.SettingsStore

	hwndOnce  sync.Mutex
	hwnd      uintptr
	askMu     sync.Mutex
	askCancel context.CancelFunc
}

// AskRequest is sent from the frontend when the user submits a message.
type AskRequest struct {
	SessionID   string `json:"sessionId"`
	Prompt      string `json:"prompt"`
	Mode        string `json:"mode"`   // optional: ELI5, Deeper, Diagram it, Example, Cheat sheet, Lab, save, review
	ProfID      string `json:"profId"` // "auto" or specific prof ID ("dev", "phil")
	Model       string `json:"model"`
	ReplyLength int    `json:"replyLength,omitempty"` // 1..5 live override from slider
}

// AskResponse is returned to the frontend after a turn completes.
type AskResponse struct {
	Session       store.Session `json:"session"`
	Forked        bool          `json:"forked"`
	ParentSession store.Session `json:"parentSession,omitempty"`
	SavedLesson   *store.Lesson `json:"savedLesson,omitempty"`
	TokensUsed    int           `json:"tokensUsed"`
	DurationSec   float64       `json:"durationSec"`
}

// NewApp creates a new App instance and initializes local stores.
func NewApp() *App {
	home, _ := os.UserHomeDir()
	dataDir := filepath.Join(home, ".prof-app")

	settings, _ := store.NewSettingsStore(dataDir)
	cur := settings.Get()

	profs, _ := store.NewProfStore(dataDir)
	sessions, _ := store.NewSessionStore(dataDir)
	lessons := store.NewLessonStore(cur.LessonsDir)

	return &App{
		dataDir:  dataDir,
		profs:    profs,
		sessions: sessions,
		lessons:  lessons,
		settings: settings,
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	cur := a.settings.Get()
	a.DockWindow(cur.DockSide)
	runtime.WindowSetAlwaysOnTop(ctx, cur.AlwaysOnTop)
	if cur.ActiveOpacity < 0.995 {
		a.SetWindowOpacity(cur.ActiveOpacity)
	}
}

func (a *App) resolveHWND() uintptr {
	a.hwndOnce.Lock()
	defer a.hwndOnce.Unlock()
	if a.hwnd != 0 {
		return a.hwnd
	}
	h := window.FindCurrentProcessWindow()
	if h == 0 {
		h = window.FindByTitle("Prof")
	}
	a.hwnd = h
	return h
}

// DockWindow positions the compact vertical window along the right or left edge of the active screen.
func (a *App) DockWindow(side string) {
	if a.ctx == nil {
		return
	}
	screens, err := runtime.ScreenGetAll(a.ctx)
	if err != nil {
		return
	}
	for _, sc := range screens {
		if sc.IsCurrent || sc.IsPrimary {
			w, h := runtime.WindowGetSize(a.ctx)
			if h > sc.Size.Height-64 {
				h = sc.Size.Height - 64
				runtime.WindowSetSize(a.ctx, w, h)
			}
			x := sc.Size.Width - w - 16
			if strings.EqualFold(side, "left") {
				x = 16
			}
			if x < 0 {
				x = 0
			}
			runtime.WindowSetPosition(a.ctx, x, 32)
			break
		}
	}
}

// SetWindowOpacity adjusts the native Win32 window transparency (0.05 to 1.0).
func (a *App) SetWindowOpacity(alpha float64) {
	window.SetOpacity(a.resolveHWND(), alpha)
}

// ToggleAlwaysOnTop pins or unpins the window above other apps.
func (a *App) ToggleAlwaysOnTop(pinned bool) {
	runtime.WindowSetAlwaysOnTop(a.ctx, pinned)
}

// MinimizeWindow minimizes the app window.
func (a *App) MinimizeWindow() {
	runtime.WindowMinimise(a.ctx)
}

// ToggleMaximizeWindow toggles maximized/restored window state.
func (a *App) ToggleMaximizeWindow() {
	runtime.WindowToggleMaximise(a.ctx)
}

// CloseWindow quits the application cleanly.
func (a *App) CloseWindow() {
	runtime.Quit(a.ctx)
}

// GetSettings returns the current persisted user preferences.
func (a *App) GetSettings() store.Settings {
	return a.settings.Get()
}

// SaveSettings persists user preferences and applies runtime window effects immediately.
func (a *App) SaveSettings(s store.Settings) error {
	prev := a.settings.Get()
	if err := a.settings.Save(s); err != nil {
		return err
	}
	a.lessons.SetRoot(s.LessonsDir)
	runtime.WindowSetAlwaysOnTop(a.ctx, s.AlwaysOnTop)
	if prev.DockSide != s.DockSide {
		a.DockWindow(s.DockSide)
	}
	if !s.GhostMode {
		a.SetWindowOpacity(s.ActiveOpacity)
	}
	return nil
}

// ListModels returns available AI models from `agy models`.
func (a *App) ListModels() []ai.ModelInfo {
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	return ai.ListModels(ctx)
}

// ListProfs returns all configured prof personas.
func (a *App) ListProfs() []store.Prof {
	return a.profs.List()
}

// OpenProfsFile opens ~/.prof-app/profs.json so the user can customize or add Prof personas.
func (a *App) OpenProfsFile() error {
	p := filepath.Join(a.dataDir, "profs.json")
	cmd := exec.Command("cmd", "/c", "start", "", p)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

// ListSessions returns persisted warm sessions.
func (a *App) ListSessions() []store.Session {
	return a.sessions.List()
}

// CreateSession creates a new empty session tab.
func (a *App) CreateSession(title string, profID string) (store.Session, error) {
	if profID == "" || profID == "auto" {
		profID = "dev"
	}
	return a.sessions.Create(title, profID, nil)
}

// ArchiveSession marks a session as archived or active.
func (a *App) ArchiveSession(id string, archived bool) error {
	return a.sessions.SetArchived(id, archived)
}

// ListLessons returns saved lesson notes from the configured lessons folder.
func (a *App) ListLessons() ([]store.Lesson, error) {
	return a.lessons.List()
}

// ReadLesson reads a lesson file by slug.
func (a *App) ReadLesson(slug string) (string, error) {
	return a.lessons.Read(slug)
}

// OpenLessonsFolder opens the lessons directory in Windows Explorer.
func (a *App) OpenLessonsFolder() error {
	_ = os.MkdirAll(a.lessons.Root(), 0o755)
	cmd := exec.Command("explorer.exe", a.lessons.Root())
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

// OpenIndexFile opens INDEX.md with the default editor.
func (a *App) OpenIndexFile() error {
	_ = a.lessons.RebuildIndex()
	indexPath := filepath.Join(a.lessons.Root(), "INDEX.md")
	cmd := exec.Command("cmd", "/c", "start", "", indexPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

// Ask sends a prompt to `agy` using the [prof-app] protocol, handles auto-tab forking, and persists state.
func (a *App) Ask(req AskRequest) (AskResponse, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" && req.Mode == "" {
		return AskResponse{}, fmt.Errorf("prompt cannot be empty")
	}

	curSettings := a.settings.Get()

	var sess store.Session
	var ok bool
	if req.SessionID != "" {
		sess, ok = a.sessions.Get(req.SessionID)
	}
	if !ok {
		detected := a.profs.Detect(prompt)
		if req.ProfID != "" && req.ProfID != "auto" {
			detected = a.profs.Get(req.ProfID)
		}
		var err error
		sess, err = a.sessions.Create("New Session", detected.ID, nil)
		if err != nil {
			return AskResponse{}, err
		}
	} else if len(sess.Messages) == 0 && (req.ProfID == "" || req.ProfID == "auto") {
		sess.ProfID = a.profs.Detect(prompt).ID
	} else if req.ProfID != "" && req.ProfID != "auto" {
		sess.ProfID = req.ProfID
	}

	prof := a.profs.Get(sess.ProfID)
	now := time.Now().UTC().Format(time.RFC3339)

	displayPrompt := prompt
	if req.Mode != "" && displayPrompt == "" {
		displayPrompt = req.Mode
	}
	userMsg := store.Message{
		ID:        fmt.Sprintf("u-%d", time.Now().UnixNano()),
		Role:      "user",
		Content:   displayPrompt,
		Timestamp: now,
	}

	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = curSettings.Model
	}
	replyLen := req.ReplyLength
	if replyLen < 1 || replyLen > 5 {
		replyLen = curSettings.ReplyLength
	}

	fullPrompt := buildProfPrompt(sess, prof, prompt, req.Mode, replyLen)

	askCtx, cancel := context.WithCancel(a.ctx)
	a.askMu.Lock()
	if a.askCancel != nil {
		a.askCancel()
	}
	a.askCancel = cancel
	a.askMu.Unlock()
	defer func() {
		cancel()
		a.askMu.Lock()
		a.askCancel = nil
		a.askMu.Unlock()
	}()

	agyRes, err := ai.AskAgy(askCtx, fullPrompt, sess.ConversationID, model, curSettings.Effort)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return AskResponse{}, fmt.Errorf("stopped by user")
		}
		return AskResponse{}, err
	}

	parsed := protocol.Parse(agyRes.Response)
	assistantMsg := store.Message{
		ID:          fmt.Sprintf("a-%d", time.Now().UnixNano()),
		Role:        "assistant",
		Content:     parsed.Body,
		Corrections: parsed.Corrections,
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
	}
	if parsed.Review != nil {
		assistantMsg.Review = &store.ReviewResult{
			Score: parsed.Review.Score,
			Of:    parsed.Review.Of,
		}
	}

	var savedLesson *store.Lesson
	if parsed.LessonRaw != "" {
		if ls, err := a.lessons.Save(parsed.LessonRaw); err == nil {
			savedLesson = &ls
			if assistantMsg.Content == "" {
				assistantMsg.Content = fmt.Sprintf("Saved lesson **%s** to `%s`.", ls.Title, ls.FilePath)
			}
		}
	}

	if assistantMsg.Content == "" {
		if rawTrim := strings.TrimSpace(agyRes.Response); rawTrim != "" {
			assistantMsg.Content = rawTrim
		} else {
			return AskResponse{}, fmt.Errorf("agy returned an empty response (status: %s)", agyRes.Status)
		}
	}

	// Fork a new session tab automatically when relation is "side" or "new" and current session already has turns.
	isQuizOrReview := strings.EqualFold(req.Mode, "Quiz") || strings.EqualFold(req.Mode, "review")
	shouldFork := curSettings.AutoFork &&
		!isQuizOrReview &&
		parsed.Meta != nil &&
		(parsed.Meta.Relation == "side" || parsed.Meta.Relation == "new") &&
		len(sess.Messages) > 0

	if shouldFork {
		newProfID := sess.ProfID
		if parsed.Meta.Relation == "new" {
			newProfID = a.profs.Detect(prompt).ID
		}
		newTitle := parsed.Meta.Topic
		if newTitle == "" {
			newTitle = "New Topic"
		}
		forkedSess, err := a.sessions.Create(newTitle, newProfID, parsed.Meta.Tags)
		if err != nil {
			return AskResponse{}, err
		}
		forkedSess.ConversationID = agyRes.ConversationID
		forkedSess.Messages = []store.Message{userMsg, assistantMsg}
		if err := a.sessions.Upsert(forkedSess); err != nil {
			return AskResponse{}, err
		}
		return AskResponse{
			Session:       forkedSess,
			Forked:        true,
			ParentSession: sess,
			SavedLesson:   savedLesson,
			TokensUsed:    agyRes.Usage.TotalTokens,
			DurationSec:   agyRes.DurationSeconds,
		}, nil
	}

	// Same session turn
	if sess.ConversationID == "" {
		sess.ConversationID = agyRes.ConversationID
	}
	if parsed.Meta != nil {
		if parsed.Meta.Topic != "" && (sess.Title == "New Session" || sess.Title == "") {
			sess.Title = parsed.Meta.Topic
		}
		if len(parsed.Meta.Tags) > 0 {
			sess.Tags = parsed.Meta.Tags
		}
	}
	sess.Messages = append(sess.Messages, userMsg, assistantMsg)
	if err := a.sessions.Upsert(sess); err != nil {
		return AskResponse{}, err
	}

	return AskResponse{
		Session:     sess,
		Forked:      false,
		SavedLesson: savedLesson,
		TokensUsed:  agyRes.Usage.TotalTokens,
		DurationSec: agyRes.DurationSeconds,
	}, nil
}

// StopAsk cancels the active AI generation process if one is running.
func (a *App) StopAsk() {
	a.askMu.Lock()
	cancel := a.askCancel
	a.askMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func replyLengthDirective(level int) string {
	switch level {
	case 1:
		return "Reply length: 1/5 (Terse) — Answer in 2–4 crisp lines only (In one breath + key command/takeaway). Skip tables, diagrams, labs, and extra sections unless explicitly asked. Override any previous turn's length."
	case 2:
		return "Reply length: 2/5 (Brief) — Keep it compact: a short core explanation and one quick example or gotcha (under ~120 words). Skip full tables/labs unless asked. Override any previous turn's length."
	case 4:
		return "Reply length: 4/5 (Detailed) — Give a thorough explanation with concrete examples, Quick Uses table, Mermaid diagram where helpful, and Gotchas. Override any previous turn's length."
	case 5:
		return "Reply length: 5/5 (Deep Dive) — Give an exhaustive deep dive covering underlying mechanics, edge cases, Mermaid diagram, Quick Uses, Gotchas, Try-it-yourself/Thought Experiment, and Study next. Override any previous turn's length."
	default:
		return "Reply length: 3/5 (Balanced) — Use the standard structured Prof format with concise, scannable sections. Override any previous turn's length."
	}
}

func buildProfPrompt(sess store.Session, prof store.Prof, prompt, mode string, replyLength int) string {
	var sb strings.Builder
	sb.WriteString("Run skill prof.\n")
	sb.WriteString("[prof-app] ")
	if mode == "review" {
		sb.WriteString("review ")
	}
	title := strings.ReplaceAll(sess.Title, `"`, "")
	sb.WriteString(fmt.Sprintf("session topic: %s | active prof: %s\n", title, prof.Name))
	sb.WriteString(prof.SystemHint + "\n")
	sb.WriteString(replyLengthDirective(replyLength) + "\n")
	sb.WriteString("Follow app-protocol.md strictly (<!--prof {\"topic\":...,\"relation\":\"same|side|new\",\"tags\":[...]}--> on line 1, ```correction block if needed, ```mermaid for diagrams).\n")
	if strings.EqualFold(mode, "Quiz") {
		sb.WriteString("Requested mode: Quiz — Test the student's understanding of what we covered in this session with a 3-question interactive quiz, ONE question at a time. Ask Question 1 first and wait for their reply; after grading Question 3, end with <!--prof-review {\"score\":<n>,\"of\":3}-->. Keep relation as \"same\".\n")
	} else if mode != "" && mode != "review" {
		sb.WriteString(fmt.Sprintf("Requested mode: %s\n", mode))
	}
	sb.WriteString("\nStudent: ")
	if strings.TrimSpace(prompt) == "" && strings.EqualFold(mode, "Quiz") {
		sb.WriteString("Quiz me on what we have discussed in this session so far.")
	} else {
		sb.WriteString(prompt)
	}
	return sb.String()
}
