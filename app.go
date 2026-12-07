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
	"unicode/utf8"

	"prof/internal/ai"
	"prof/internal/logs"
	"prof/internal/protocol"
	"prof/internal/store"
	"prof/internal/window"
	"prof/skills"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App exposes backend methods to the Wails React frontend.
type App struct {
	ctx      context.Context
	dataDir  string
	cwd      string
	logger   *logs.Logger
	profs    *store.ProfStore
	agents   *store.AgentStore
	sessions *store.SessionStore
	lessons  *store.LessonStore
	settings *store.SettingsStore

	engineMu     sync.Mutex
	activeEngine *managedEngine
	fallback     ai.Engine

	hwndOnce sync.Mutex
	hwnd     uintptr

	hotkeyMgr *window.HotkeyManager

	runnersMu sync.Mutex
	runners   map[string]*sessionRunner

	threadMu      sync.Mutex
	threadSession map[string]string // backend threadID -> sessionID
}

type managedEngine struct {
	agentID   string
	agentName string
	engine    ai.Engine
	inFlight  int
	retired   bool
}

// AgentInfo describes an ACP agent preset/custom entry for the frontend UI.
type AgentInfo struct {
	ID             string             `json:"id"`
	Name           string             `json:"name"`
	Description    string             `json:"description,omitempty"`
	Command        string             `json:"command"`
	Args           []string           `json:"args"`
	Available      bool               `json:"available"`
	ResolvedPath   string             `json:"resolvedPath,omitempty"`
	SupportsEffort bool               `json:"supportsEffort"`
	Presets        []store.AgentModel `json:"presets,omitempty"`
}

// AskRequest is sent from the frontend when the user submits a message.
type AskRequest struct {
	SessionID   string `json:"sessionId"`
	Prompt      string `json:"prompt"`
	Mode        string `json:"mode"`   // optional: ELI5, Deeper, Diagram it, Example, Cheat sheet, Lab, Thought Exp., Reflect, Quiz, save, review
	ProfID      string `json:"profId"` // "auto" or specific prof ID ("dev", "phil", "ric")
	Model       string `json:"model"`
	ReplyLength int    `json:"replyLength,omitempty"` // 1..5 live override from slider
}

// AskAck is returned immediately by Ask while results stream asynchronously via Wails events.
type AskAck struct {
	SessionID   string `json:"sessionId"`
	UserID      string `json:"userId"`
	AssistantID string `json:"assistantId"`
	Session     store.Session `json:"session"`
}

// UndoForkResult returns the restored parent and archived fork sessions.
type UndoForkResult struct {
	ParentSession store.Session `json:"parentSession"`
	ForkSession   store.Session `json:"forkSession"`
}

// NewApp creates a new App instance and initializes local stores loudly.
func NewApp() (*App, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil, fmt.Errorf("resolve home directory: %w", err)
	}
	dataDir := filepath.Join(home, ".prof-app")
	cwd := ai.EnsurePlaygroundDir()
	logger := logs.New()

	settings, err := store.NewSettingsStore(dataDir)
	if err != nil {
		return nil, fmt.Errorf("settings store: %w", err)
	}
	cur := settings.Get()

	profs, err := store.NewProfStore(dataDir)
	if err != nil {
		return nil, fmt.Errorf("prof store: %w", err)
	}
	agents, err := store.NewAgentStore(dataDir)
	if err != nil {
		return nil, fmt.Errorf("agent store: %w", err)
	}
	sessions, err := store.NewSessionStore(dataDir)
	if err != nil {
		return nil, fmt.Errorf("session store: %w", err)
	}
	lessons, err := store.NewLessonStore(cur.LessonsDir, dataDir)
	if err != nil {
		return nil, fmt.Errorf("lesson store: %w", err)
	}

	activeAgent, ok := agents.Get(cur.Agent)
	if !ok {
		activeAgent = agents.First()
	}
	fallback := ai.NewAgyOneShot(cwd, logger)

	app := &App{
		dataDir:       dataDir,
		cwd:           cwd,
		logger:        logger,
		profs:         profs,
		agents:        agents,
		sessions:      sessions,
		lessons:       lessons,
		settings:      settings,
		fallback:      fallback,
		runners:       make(map[string]*sessionRunner),
		threadSession: make(map[string]string),
	}

	app.swapEngine(activeAgent)
	fallback.OnEvent(app.onEngineEvent)
	return app, nil
}

func (a *App) rootCtx() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	cur := a.settings.Get()
	a.DockWindow(cur.DockSide)
	runtime.WindowSetAlwaysOnTop(ctx, cur.AlwaysOnTop)
	if cur.ActiveOpacity < 0.995 {
		a.SetWindowOpacity(cur.ActiveOpacity)
	}
	a.hotkeyMgr = window.NewHotkeyManager(a.ShowAndFocus)
	go a.applyHotkeys(cur.Hotkey, cur.LaunchHotkey)
	a.logger.Logf("app startup cwd=%s lessonsDir=%s", a.cwd, cur.LessonsDir)

	// Start the long-lived ACP engine asynchronously so window opens instantly.
	go func() {
		sctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if eng := a.currentEngine(); eng != nil {
			if err := eng.Start(sctx); err != nil {
				a.logger.Logf("acp startup deferred/failed (agent=%s): %v", a.currentAgentID(), err)
			}
		}
	}()
}

func (a *App) shutdown(ctx context.Context) {
	a.logger.Logf("app shutdown")
	if a.hotkeyMgr != nil {
		a.hotkeyMgr.Close()
	}
	a.runnersMu.Lock()
	for _, r := range a.runners {
		r.stop()
	}
	a.runnersMu.Unlock()

	a.engineMu.Lock()
	var activeToClose ai.Engine
	if a.activeEngine != nil {
		a.activeEngine.retired = true
		activeToClose = a.activeEngine.engine
		a.activeEngine.engine = nil
	}
	a.engineMu.Unlock()
	if activeToClose != nil {
		_ = activeToClose.Close()
	}
	if a.fallback != nil {
		_ = a.fallback.Close()
	}
}

// ShowAndFocus brings the window forward (used by SingleInstanceLock and global hotkey).
func (a *App) ShowAndFocus() {
	if a.ctx != nil {
		runtime.WindowUnminimise(a.ctx)
		runtime.WindowShow(a.ctx)
		runtime.EventsEmit(a.ctx, "prof:focus")
	}
	if a.settings != nil {
		a.SetWindowOpacity(a.settings.Get().ActiveOpacity)
	}
	window.FocusWindow(a.resolveHWND())
}

func (a *App) applyHotkeys(focusSpec, launchSpec string) window.HotkeyStatus {
	if _, err := window.SyncLaunchShortcut(launchSpec); err != nil && a.logger != nil {
		a.logger.Logf("cold-launch shortcut sync warning: %v", err)
	}
	if a.hotkeyMgr == nil {
		return window.HotkeyStatus{Hotkey: focusSpec, Mode: "disabled"}
	}
	st := a.hotkeyMgr.Set(focusSpec, false)
	if a.logger != nil {
		a.logger.Logf("hotkey status focus=%q launch=%q active=%v mode=%s err=%q", st.Hotkey, launchSpec, st.Active, st.Mode, st.Error)
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "prof:hotkey-status", st)
	}
	return st
}

// GetHotkeyStatus returns the current global hotkey registration status.
func (a *App) GetHotkeyStatus() window.HotkeyStatus {
	if a.hotkeyMgr == nil {
		return window.HotkeyStatus{Mode: "disabled"}
	}
	return a.hotkeyMgr.Status()
}

func buildACPConfig(ag store.Agent) ai.ACPConfig {
	presets := make([]ai.ModelInfo, 0, len(ag.Presets))
	for _, p := range ag.Presets {
		presets = append(presets, ai.ModelInfo{ID: p.ID, Name: p.Name})
	}
	return ai.ACPConfig{
		AgentID:        ag.ID,
		AgentName:      ag.Name,
		Command:        ag.Command,
		Args:           ag.Args,
		Env:            ag.Env,
		ModelsCommand:  ag.ModelsCommand,
		ModelsArgs:     ag.ModelsArgs,
		EffortConfigID: ag.EffortConfigID,
		Presets:        presets,
	}
}

func (a *App) swapEngine(ag store.Agent) ai.Engine {
	nextEng := ai.NewACPWithConfig(a.cwd, buildACPConfig(ag), a.logger)
	nextEng.OnEvent(a.onEngineEvent)
	nextManaged := &managedEngine{
		agentID:   ag.ID,
		agentName: ag.Name,
		engine:    nextEng,
	}

	var oldToClose ai.Engine
	a.engineMu.Lock()
	old := a.activeEngine
	a.activeEngine = nextManaged
	if old != nil {
		old.retired = true
		if old.inFlight <= 0 && old.engine != nil {
			oldToClose = old.engine
			old.engine = nil
		}
	}
	a.engineMu.Unlock()

	if oldToClose != nil {
		_ = oldToClose.Close()
	}
	if a.logger != nil {
		a.logger.Logf("engine active agent=%s (%s)", ag.ID, ag.Command)
	}
	return nextEng
}

func (a *App) currentEngine() ai.Engine {
	a.engineMu.Lock()
	defer a.engineMu.Unlock()
	if a.activeEngine == nil {
		return nil
	}
	return a.activeEngine.engine
}

func (a *App) currentAgentID() string {
	a.engineMu.Lock()
	defer a.engineMu.Unlock()
	if a.activeEngine == nil {
		return ""
	}
	return a.activeEngine.agentID
}

func (a *App) acquireEngine() *managedEngine {
	a.engineMu.Lock()
	defer a.engineMu.Unlock()
	if a.activeEngine == nil {
		return nil
	}
	a.activeEngine.inFlight++
	return a.activeEngine
}

func (a *App) releaseEngine(me *managedEngine) {
	if me == nil {
		return
	}
	var toClose ai.Engine
	a.engineMu.Lock()
	me.inFlight--
	if me.retired && me.inFlight <= 0 && me.engine != nil {
		toClose = me.engine
		me.engine = nil
	}
	a.engineMu.Unlock()
	if toClose != nil {
		_ = toClose.Close()
	}
}

func (a *App) runnerFor(sessionID string) *sessionRunner {
	a.runnersMu.Lock()
	defer a.runnersMu.Unlock()
	r, ok := a.runners[sessionID]
	if !ok {
		r = newSessionRunner(a, sessionID)
		a.runners[sessionID] = r
	}
	return r
}

func (a *App) registerThread(threadID, sessionID string) {
	if threadID == "" {
		return
	}
	a.threadMu.Lock()
	a.threadSession[threadID] = sessionID
	a.threadMu.Unlock()
}

func (a *App) unregisterThread(threadID string) {
	if threadID == "" {
		return
	}
	a.threadMu.Lock()
	delete(a.threadSession, threadID)
	a.threadMu.Unlock()
}

func (a *App) onEngineEvent(ev ai.Event) {
	a.threadMu.Lock()
	sid := a.threadSession[ev.ThreadID]
	a.threadMu.Unlock()
	if sid == "" {
		return
	}
	a.runnersMu.Lock()
	r := a.runners[sid]
	a.runnersMu.Unlock()
	if r != nil {
		r.pushEvent(ev)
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

// SaveSettings persists user preferences (ignoring raw LessonsDir changes from JS; use PickLessonsDir).
func (a *App) SaveSettings(s store.Settings) error {
	prev := a.settings.Get()
	// Defense in depth: only PickLessonsDir (native OS dialog) may change LessonsDir.
	s.LessonsDir = prev.LessonsDir
	if _, _, canon, err := window.ParseHotkey(s.Hotkey); err != nil {
		return err
	} else {
		s.Hotkey = canon
	}
	if _, _, canonLaunch, err := window.ParseHotkey(s.LaunchHotkey); err != nil {
		return err
	} else {
		if strings.Contains(strings.ToLower(canonLaunch), "win+") {
			return fmt.Errorf("cold-launch hotkey cannot use the Win key (use Ctrl, Shift, or Alt)")
		}
		s.LaunchHotkey = canonLaunch
	}
	if s.Hotkey != "" && strings.EqualFold(s.Hotkey, s.LaunchHotkey) {
		return fmt.Errorf("focus hotkey and cold-launch hotkey must be different")
	}
	if a.agents != nil {
		_ = a.agents.Reload()
		if s.Agent == "" {
			s.Agent = prev.Agent
		}
		if _, ok := a.agents.Get(s.Agent); !ok {
			s.Agent = a.agents.First().ID
		}
	}
	if err := a.settings.Save(s); err != nil {
		return err
	}
	runtime.WindowSetAlwaysOnTop(a.ctx, s.AlwaysOnTop)
	if prev.DockSide != s.DockSide {
		a.DockWindow(s.DockSide)
	}
	if !s.GhostMode {
		a.SetWindowOpacity(s.ActiveOpacity)
	}
	if prev.Hotkey != s.Hotkey || prev.LaunchHotkey != s.LaunchHotkey {
		a.applyHotkeys(s.Hotkey, s.LaunchHotkey)
	}
	if a.agents != nil && !strings.EqualFold(prev.Agent, s.Agent) {
		if ag, ok := a.agents.Get(s.Agent); ok {
			nextEng := a.swapEngine(ag)
			go func() {
				sctx, cancel := context.WithTimeout(a.rootCtx(), 15*time.Second)
				defer cancel()
				if err := nextEng.Start(sctx); err != nil {
					a.logger.Logf("hot-swap agent=%s startup deferred/failed: %v", ag.ID, err)
				}
			}()
		}
	}
	return nil
}

// PickLessonsDir opens a native folder picker and updates LessonsDir securely.
func (a *App) PickLessonsDir() (string, error) {
	cur := a.settings.Get()
	chosen, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Select Lessons Folder",
		DefaultDirectory: cur.LessonsDir,
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(chosen) == "" {
		return cur.LessonsDir, nil
	}
	cur.LessonsDir = chosen
	if err := a.settings.Save(cur); err != nil {
		return "", err
	}
	a.lessons.SetRoot(chosen)
	return chosen, nil
}

// RestartBackend reloads agents.json and restarts the active AI backend.
func (a *App) RestartBackend() error {
	a.logger.Logf("RestartBackend requested")
	if a.agents != nil {
		if err := a.agents.Reload(); err != nil {
			return err
		}
		cur := a.settings.Get()
		ag, ok := a.agents.Get(cur.Agent)
		if !ok {
			ag = a.agents.First()
		}
		nextEng := a.swapEngine(ag)
		ctx, cancel := context.WithTimeout(a.rootCtx(), 15*time.Second)
		defer cancel()
		return nextEng.Start(ctx)
	}
	eng := a.currentEngine()
	if eng != nil {
		_ = eng.Close()
		ctx, cancel := context.WithTimeout(a.rootCtx(), 15*time.Second)
		defer cancel()
		return eng.Start(ctx)
	}
	return nil
}

// ListAgents reloads ~/.prof-app/agents.json and returns all configured ACP agents with PATH status.
func (a *App) ListAgents() ([]AgentInfo, error) {
	if a.agents == nil {
		return nil, nil
	}
	if err := a.agents.Reload(); err != nil {
		return nil, err
	}
	list := a.agents.List()
	out := make([]AgentInfo, 0, len(list))
	for _, ag := range list {
		resolved := ai.ResolveAgentCommand(ag.ID, ag.Command)
		out = append(out, AgentInfo{
			ID:             ag.ID,
			Name:           ag.Name,
			Description:    ag.Description,
			Command:        ag.Command,
			Args:           ag.Args,
			Available:      resolved != "",
			ResolvedPath:   resolved,
			SupportsEffort: ag.EffortConfigID != "",
			Presets:        ag.Presets,
		})
	}
	return out, nil
}

// OpenAgentsFile opens ~/.prof-app/agents.json so the user can configure or add custom ACP CLIs.
func (a *App) OpenAgentsFile() error {
	if a.agents == nil {
		return fmt.Errorf("agent store not initialized")
	}
	cmd := exec.Command("cmd", "/c", "start", "", a.agents.Path())
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

// ListModels returns available AI models for the currently selected agent.
func (a *App) ListModels() []ai.ModelInfo {
	if a.settings == nil {
		ctx, cancel := context.WithTimeout(a.rootCtx(), 12*time.Second)
		defer cancel()
		return ai.ListModels(ctx)
	}
	return a.ListModelsForAgent(a.settings.Get().Agent)
}

// ListModelsForAgent returns available AI models for the specified agent ID.
func (a *App) ListModelsForAgent(agentID string) []ai.ModelInfo {
	ctx, cancel := context.WithTimeout(a.rootCtx(), 12*time.Second)
	defer cancel()

	if a.agents == nil {
		return ai.ListModels(ctx)
	}
	_ = a.agents.Reload()
	ag, ok := a.agents.Get(agentID)
	if !ok {
		ag = a.agents.First()
	}

	if me := a.acquireEngine(); me != nil {
		matches := strings.EqualFold(me.agentID, ag.ID)
		eng := me.engine
		if matches {
			if ml, ok := eng.(ai.ModelLister); ok {
				models := ml.ListModels(ctx)
				a.releaseEngine(me)
				if len(models) > 0 {
					return models
				}
			} else {
				a.releaseEngine(me)
			}
		} else {
			a.releaseEngine(me)
		}
	}

	if ag.ModelsCommand != "" {
		if models := ai.ListModelsFromCommand(ctx, ag.ModelsCommand, ag.ModelsArgs); len(models) > 0 {
			return models
		}
	}
	if len(ag.Presets) > 0 {
		out := make([]ai.ModelInfo, 0, len(ag.Presets))
		for _, p := range ag.Presets {
			out = append(out, ai.ModelInfo{ID: p.ID, Name: p.Name})
		}
		return out
	}
	return nil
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

// ListLessons returns saved lesson notes with spaced-repetition due state.
func (a *App) ListLessons() ([]store.Lesson, error) {
	return a.lessons.List()
}

// ReadLesson reads a lesson file by slug.
func (a *App) ReadLesson(slug string) (string, error) {
	return a.lessons.Read(slug)
}

// GradeLesson applies an idempotent spaced-repetition review grade ("again" | "good" | "easy") for sessionID.
func (a *App) GradeLesson(slug, quality string, score, of int, sessionID string) (store.Review, error) {
	return a.lessons.Grade(slug, quality, score, of, sessionID)
}

// ReviewLesson opens a new session seeded with the lesson note (hidden from user bubble) and starts a review quiz.
func (a *App) ReviewLesson(slug string) (AskAck, error) {
	raw, err := a.lessons.Read(slug)
	if err != nil {
		return AskAck{}, err
	}
	title := slug
	for _, ls := range a.mustListLessons() {
		if ls.Slug == slug {
			title = ls.Title
			break
		}
	}
	sess, err := a.sessions.Create("Review: "+title, "dev", nil)
	if err != nil {
		return AskAck{}, err
	}
	sess.LessonSlug = slug
	sess.Seed = "The student clicked Review on this saved lesson note. Quiz them on it (SKILL.md Step 6, 3 questions one at a time, ending with <!--prof-review {\"score\":<n>,\"of\":3}-->):\n\n" + truncateText(raw, 10000)
	if err := a.sessions.Upsert(sess); err != nil {
		return AskAck{}, err
	}
	cur := a.settings.Get()
	return a.Ask(AskRequest{
		SessionID:   sess.ID,
		Prompt:      "Quiz me on this lesson.",
		Mode:        "review",
		ProfID:      "auto",
		Model:       cur.Model,
		ReplyLength: cur.ReplyLength,
	})
}

// ResumeLesson opens a new session seeded with a saved lesson note to continue learning.
func (a *App) ResumeLesson(slug string) (AskAck, error) {
	raw, err := a.lessons.Read(slug)
	if err != nil {
		return AskAck{}, err
	}
	title := slug
	for _, ls := range a.mustListLessons() {
		if ls.Slug == slug {
			title = ls.Title
			break
		}
	}
	sess, err := a.sessions.Create(title, "dev", nil)
	if err != nil {
		return AskAck{}, err
	}
	sess.LessonSlug = slug
	sess.Seed = "The student is resuming this saved lesson note. Greet back in one line, recap the core in two, and ask what to dig into:\n\n" + truncateText(raw, 10000)
	if err := a.sessions.Upsert(sess); err != nil {
		return AskAck{}, err
	}
	cur := a.settings.Get()
	return a.Ask(AskRequest{
		SessionID:   sess.ID,
		Prompt:      "Let's resume this lesson.",
		Mode:        "",
		ProfID:      "auto",
		Model:       cur.Model,
		ReplyLength: cur.ReplyLength,
	})
}

func (a *App) mustListLessons() []store.Lesson {
	ls, _ := a.lessons.List()
	return ls
}

// OpenLessonsFolder opens the lessons directory in Windows Explorer.
func (a *App) OpenLessonsFolder() error {
	root := a.lessons.Root()
	_ = os.MkdirAll(root, 0o755)
	cmd := exec.Command("explorer.exe", root)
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

// ReadClipboardExplain reads the Windows clipboard text (capped at ~6 KB) for quick explanation.
func (a *App) ReadClipboardExplain() string {
	return window.ReadClipboardText(6000)
}

// Ask persists the user turn immediately, enqueues execution on the session's runner, and returns AskAck.
func (a *App) Ask(req AskRequest) (AskAck, error) {
	return a.enqueueAsk(req, false)
}

// Side creates a fresh forked tab from sessionID with carried context and runs prompt there.
func (a *App) Side(sessionID, prompt string) (AskAck, error) {
	parent, ok := a.sessions.Get(sessionID)
	if !ok {
		return AskAck{}, fmt.Errorf("session %q not found", sessionID)
	}
	forked, err := a.sessions.Create("Aside: "+truncateText(strings.TrimSpace(prompt), 36), parent.ProfID, parent.Tags)
	if err != nil {
		return AskAck{}, err
	}
	forked.RouteFrom = parent.ID
	forked.Seed = buildDigestSeed(parent, "side")
	if err := a.sessions.Upsert(forked); err != nil {
		return AskAck{}, err
	}
	cur := a.settings.Get()
	return a.enqueueAsk(AskRequest{
		SessionID:   forked.ID,
		Prompt:      prompt,
		ProfID:      parent.ProfID,
		Model:       cur.Model,
		ReplyLength: cur.ReplyLength,
	}, true)
}

// RetryLastTurn re-enqueues the last user prompt in the session.
func (a *App) RetryLastTurn(sessionID string) (AskAck, error) {
	sess, ok := a.sessions.Get(sessionID)
	if !ok {
		return AskAck{}, fmt.Errorf("session %q not found", sessionID)
	}
	var lastPrompt string
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		if sess.Messages[i].Role == "user" {
			lastPrompt = sess.Messages[i].Content
			break
		}
	}
	if strings.TrimSpace(lastPrompt) == "" {
		return AskAck{}, fmt.Errorf("no previous prompt to retry")
	}
	cur := a.settings.Get()
	return a.Ask(AskRequest{
		SessionID:   sessionID,
		Prompt:      lastPrompt,
		ProfID:      sess.ProfID,
		Model:       cur.Model,
		ReplyLength: cur.ReplyLength,
	})
}

func (a *App) enqueueAsk(req AskRequest, forceSide bool) (AskAck, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" && req.Mode == "" {
		return AskAck{}, fmt.Errorf("prompt cannot be empty")
	}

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
			return AskAck{}, err
		}
	} else if len(sess.Messages) == 0 && (req.ProfID == "" || req.ProfID == "auto") {
		sess.ProfID = a.profs.Detect(prompt).ID
	} else if req.ProfID != "" && req.ProfID != "auto" {
		sess.ProfID = req.ProfID
	}

	displayPrompt := prompt
	if req.Mode != "" && displayPrompt == "" {
		displayPrompt = req.Mode
	}
	now := time.Now().UTC().Format(time.RFC3339)
	userMsg := store.Message{
		ID:        fmt.Sprintf("u-%d", time.Now().UnixNano()),
		Role:      "user",
		Content:   displayPrompt,
		Timestamp: now,
	}
	asstMsg := store.Message{
		ID:        fmt.Sprintf("a-%d", time.Now().UnixNano()+1),
		Role:      "assistant",
		Content:   "",
		Timestamp: now,
	}

	updated, err := a.sessions.Mutate(sess.ID, func(s *store.Session) error {
		s.ProfID = sess.ProfID
		s.Messages = append(s.Messages, userMsg, asstMsg)
		return nil
	})
	if err != nil {
		return AskAck{}, err
	}

	r := a.runnerFor(updated.ID)
	r.enqueue(queuedTurn{
		req:       req,
		userID:    userMsg.ID,
		asstID:    asstMsg.ID,
		forceSide: forceSide,
	})

	return AskAck{
		SessionID:   updated.ID,
		UserID:      userMsg.ID,
		AssistantID: asstMsg.ID,
		Session:     updated,
	}, nil
}

// StopAsk cancels and clears the queue only for the given sessionID.
func (a *App) StopAsk(sessionID string) {
	if sessionID == "" {
		return
	}
	a.runnerFor(sessionID).stop()
}

// UndoFork moves a forked exchange back into its parent session and archives the fork.
func (a *App) UndoFork(forkID string) (UndoForkResult, error) {
	fork, ok := a.sessions.Get(forkID)
	if !ok {
		return UndoForkResult{}, fmt.Errorf("fork session %q not found", forkID)
	}
	if fork.RouteFrom == "" {
		return UndoForkResult{}, fmt.Errorf("session %q is not a fork", forkID)
	}

	parent, err := a.sessions.Mutate(fork.RouteFrom, func(p *store.Session) error {
		// Remove the "moved to its own tab" note referencing forkID.
		cleaned := make([]store.Message, 0, len(p.Messages)+len(fork.Messages))
		for _, m := range p.Messages {
			if m.Role == "note" && m.ForkID == forkID {
				continue
			}
			cleaned = append(cleaned, m)
		}
		cleaned = append(cleaned, fork.Messages...)
		p.Messages = cleaned
		return nil
	})
	if err != nil {
		return UndoForkResult{}, err
	}

	archivedFork, err := a.sessions.Mutate(forkID, func(f *store.Session) error {
		f.Archived = true
		return nil
	})
	if err != nil {
		return UndoForkResult{}, err
	}
	return UndoForkResult{ParentSession: parent, ForkSession: archivedFork}, nil
}

// ensureThread prepares a live backend thread for sess, loading existing history or
// degrading to a new thread with a digest seed if the backend cannot resume it.
func (a *App) ensureThread(ctx context.Context, sess *store.Session, primary ai.Engine) (eng ai.Engine, threadID string, useOneShot bool) {
	eng, threadID, useOneShot, _ = a.ensureThreadForAgent(ctx, sess, primary, a.currentAgentID())
	return eng, threadID, useOneShot
}

func (a *App) ensureThreadForAgent(ctx context.Context, sess *store.Session, primary ai.Engine, activeAgentID string) (eng ai.Engine, threadID string, useOneShot bool, err error) {
	// If this session belonged to a different agent, start fresh on the active agent with carried digest context.
	if sess.ConversationID != "" && activeAgentID != "" {
		sessAgent := sess.AgentID
		if sessAgent == "" {
			sessAgent = "agy"
		}
		if !strings.EqualFold(sessAgent, activeAgentID) {
			a.logger.Logf("session %s switching agent %s -> %s, seeding fresh thread", sess.ID, sessAgent, activeAgentID)
			if sess.Seed == "" && len(sess.Messages) > 0 {
				sess.Seed = buildDigestSeed(*sess, "agent-switched")
			}
			sess.ConversationID = ""
			sess.Primed = false
		}
	}

	threadID = sess.ConversationID
	eng = primary
	canFallbackOneShot := (activeAgentID == "" || strings.EqualFold(activeAgentID, "agy")) && a.fallback != nil

	var primaryErr error
	if eng == nil {
		if canFallbackOneShot {
			useOneShot = true
		} else {
			return nil, "", false, fmt.Errorf("agent %q engine unavailable", activeAgentID)
		}
	} else if serr := eng.Start(ctx); serr != nil {
		primaryErr = serr
		if canFallbackOneShot {
			a.logger.Logf("acp unavailable, falling back to AgyOneShot: %v", serr)
			useOneShot = true
		} else {
			return nil, "", false, serr
		}
	}

	if !useOneShot {
		if threadID == "" {
			tid, _, nerr := eng.NewThread(ctx, a.cwd)
			if nerr != nil {
				primaryErr = nerr
				if canFallbackOneShot {
					a.logger.Logf("acp NewThread failed, falling back to AgyOneShot: %v", nerr)
					useOneShot = true
				} else {
					return nil, "", false, nerr
				}
			} else {
				threadID = tid
				sess.ConversationID = tid
				sess.Primed = false
			}
		} else if !eng.IsLive(threadID) {
			if lerr := eng.LoadThread(ctx, threadID, a.cwd); lerr != nil {
				a.logger.Logf("acp LoadThread(%s) failed (%v), creating new thread with digest seed", threadID, lerr)
				tid, _, nerr := eng.NewThread(ctx, a.cwd)
				if nerr != nil {
					primaryErr = nerr
					if canFallbackOneShot {
						a.logger.Logf("acp NewThread fallback failed, using AgyOneShot: %v", nerr)
						useOneShot = true
					} else {
						return nil, "", false, nerr
					}
				} else {
					threadID = tid
					sess.ConversationID = tid
					sess.Primed = false
					if sess.Seed == "" {
						sess.Seed = buildDigestSeed(*sess, "resumed")
					}
				}
			}
		}
	}

	if useOneShot {
		if a.fallback == nil {
			if primaryErr != nil {
				return nil, "", false, primaryErr
			}
			return nil, "", false, fmt.Errorf("no engine available")
		}
		eng = a.fallback
		if threadID == "" {
			tid, _, _ := a.fallback.NewThread(ctx, a.cwd)
			threadID = tid
		}
	}
	return eng, threadID, useOneShot, nil
}

func (a *App) executeTurn(ctx context.Context, r *sessionRunner, t queuedTurn, q *eventQueue) {
	start := time.Now()
	sess, ok := a.sessions.Get(r.sessionID)
	if !ok {
		return
	}

	curSettings := a.settings.Get()
	model := strings.TrimSpace(t.req.Model)
	if model == "" {
		model = curSettings.Model
	}
	replyLen := t.req.ReplyLength
	if replyLen < 1 || replyLen > 5 {
		replyLen = curSettings.ReplyLength
	}
	if replyLen < 1 || replyLen > 5 {
		replyLen = 3
	}

	me := a.acquireEngine()
	defer a.releaseEngine(me)
	var primary ai.Engine
	var agentID, agentName string
	if me != nil {
		primary = me.engine
		agentID = me.agentID
		agentName = me.agentName
	}

	eng, threadID, useOneShot, ensureErr := a.ensureThreadForAgent(ctx, &sess, primary, agentID)
	engineMode := "acp"
	if useOneShot {
		engineMode = "one-shot"
	}
	if ensureErr != nil {
		errText := ensureErr.Error()
		updated, _ := a.sessions.Mutate(sess.ID, func(s *store.Session) error {
			for i := range s.Messages {
				if s.Messages[i].ID == t.asstID {
					s.Messages[i].Error = errText
					break
				}
			}
			return nil
		})
		a.emitDone(TurnDonePayload{
			SessionID:   sess.ID,
			Session:     updated,
			DurationSec: time.Since(start).Seconds(),
			EngineMode:  engineMode,
			AgentID:     agentID,
			AgentName:   agentName,
			Error:       errText,
		})
		return
	}

	var configWarning string
	if err := eng.Configure(ctx, threadID, model, curSettings.Effort); err != nil {
		a.logger.Logf("configure thread=%s model=%q effort=%q failed: %v", threadID, model, curSettings.Effort, err)
		configWarning = fmt.Sprintf("model %q unavailable (%v)", model, err)
	}

	isFirstTurn := !sess.Primed || useOneShot
	isFirstAnswer := countCompletedTurns(sess.Messages) == 0
	prof := a.profs.Get(sess.ProfID)
	if isFirstAnswer && (t.req.ProfID == "" || t.req.ProfID == "auto") {
		if detected, score := a.profs.DetectWithScore(t.req.Prompt); score > 0 {
			prof = detected
		} else {
			// Ambiguous first turn under Auto: avoid biasing turn-1 priming toward Dev.
			prof = store.Prof{}
		}
	}
	existingLesson := ""
	if strings.EqualFold(t.req.Mode, "save") && sess.LessonSlug != "" {
		if oldMD, err := a.lessons.Read(sess.LessonSlug); err == nil {
			existingLesson = oldMD
		}
	}

	promptText := a.buildPrompt(sess, prof, t.req.Prompt, t.req.Mode, replyLen, isFirstTurn, existingLesson)

	a.registerThread(threadID, sess.ID)
	defer a.unregisterThread(threadID)

	promptDone := make(chan struct{})
	var stopReason string
	var promptErr error
	go func() {
		defer close(promptDone)
		stopReason, promptErr = eng.Prompt(ctx, threadID, promptText)
	}()

	rawBody, thought, tools, tokensUsed := a.collectStreamEvents(ctx, sess.ID, t.asstID, q, promptDone)
	<-promptDone

	elapsed := time.Since(start).Seconds()
	a.logger.Logf("turn session=%s thread=%s stop=%q err=%v elapsed=%.2fs mode=%s",
		sess.ID, threadID, stopReason, promptErr, elapsed, engineMode)

	if promptErr != nil {
		stopped := r.wasStopped() || errors.Is(promptErr, context.Canceled)
		errText := promptErr.Error()
		if stopped {
			errText = "stopped by user"
		}
		updated, _ := a.sessions.Mutate(sess.ID, func(s *store.Session) error {
			for i := range s.Messages {
				if s.Messages[i].ID == t.asstID {
					if rawBody != "" {
						s.Messages[i].Content = rawBody
					}
					s.Messages[i].Thought = thought
					s.Messages[i].Tools = tools
					s.Messages[i].Error = errText
					break
				}
			}
			return nil
		})
		a.emitDone(TurnDonePayload{
			SessionID:   sess.ID,
			Session:     updated,
			TokensUsed:  tokensUsed,
			DurationSec: elapsed,
			EngineMode:  engineMode,
			AgentID:     agentID,
			AgentName:   agentName,
			Warning:     configWarning,
			Error:       errText,
			Stopped:     stopped,
		})
		return
	}

	// Resolve external conversation ID when running via a one-shot CLI.
	finalConvID := threadID
	if resolver, ok := eng.(ai.ThreadIDResolver); ok {
		if convID := resolver.LastConversationID(threadID); convID != "" {
			finalConvID = convID
		}
	}

	parsed := protocol.Parse(rawBody)

	// Authoritative lesson save on stopReason.
	var savedLesson *store.Lesson
	if parsed.LessonRaw != "" {
		if ls, err := a.lessons.SaveForSession(parsed.LessonRaw, sess.LessonSlug); err == nil {
			savedLesson = &ls
			sess.LessonSlug = ls.Slug
		}
	}

	finalBody := parsed.Body
	if finalBody == "" && savedLesson != nil {
		finalBody = fmt.Sprintf("Saved lesson **%s** to `%s`.", savedLesson.Title, savedLesson.FilePath)
	}
	if finalBody == "" {
		finalBody = strings.TrimSpace(rawBody)
	}

	var reviewRes *store.ReviewResult
	if parsed.Review != nil {
		quality := store.AutoQuality(parsed.Review.Score, parsed.Review.Of)
		// Auto-grade only during dedicated review sessions, idempotently keyed by sess.ID.
		if strings.EqualFold(t.req.Mode, "review") && sess.LessonSlug != "" {
			_, _ = a.lessons.Grade(sess.LessonSlug, quality, parsed.Review.Score, parsed.Review.Of, sess.ID)
		}
		reviewRes = &store.ReviewResult{
			Score:   parsed.Review.Score,
			Of:      parsed.Review.Of,
			Quality: quality,
		}
	}

	// Model-driven persona selection on the first turn (or relation == "new"), with word-boundary keyword fallback.
	chosenProfID := sess.ProfID
	if isFirstAnswer && (t.req.ProfID == "" || t.req.ProfID == "auto") {
		if parsed.Meta != nil && parsed.Meta.Prof != "" && a.profs.Has(parsed.Meta.Prof) {
			chosenProfID = strings.ToLower(parsed.Meta.Prof)
		} else {
			chosenProfID = a.profs.Detect(t.req.Prompt).ID
		}
	}

	// Decide auto-fork (never fork on quiz/review or when there was no prior turn).
	isQuizOrReview := strings.EqualFold(t.req.Mode, "Quiz") || strings.EqualFold(t.req.Mode, "review")
	hasPriorTurns := countMessagesBefore(sess.Messages, t.userID) > 0
	shouldFork := !t.forceSide &&
		curSettings.AutoFork &&
		!isQuizOrReview &&
		hasPriorTurns &&
		parsed.Meta != nil &&
		(parsed.Meta.Relation == "side" || parsed.Meta.Relation == "new")

	if shouldFork {
		newProfID := chosenProfID
		if parsed.Meta.Relation == "new" {
			if parsed.Meta.Prof != "" && a.profs.Has(parsed.Meta.Prof) {
				newProfID = strings.ToLower(parsed.Meta.Prof)
			} else {
				newProfID = a.profs.Detect(t.req.Prompt).ID
			}
		}
		newTitle := parsed.Meta.Topic
		if newTitle == "" {
			newTitle = "New Topic"
		}

		// Extract the user message and populate the assistant message for the forked tab.
		var userMsg, asstMsg store.Message
		for _, m := range sess.Messages {
			if m.ID == t.userID {
				userMsg = m
			} else if m.ID == t.asstID {
				asstMsg = m
			}
		}
		asstMsg.Content = finalBody
		asstMsg.Thought = thought
		asstMsg.Corrections = parsed.Corrections
		asstMsg.Tools = tools
		asstMsg.Review = reviewRes
		asstMsg.Timestamp = time.Now().UTC().Format(time.RFC3339)

		forkedSess, err := a.sessions.Create(newTitle, newProfID, parsed.Meta.Tags)
		if err == nil {
			// Fresh backend thread for the fork + carried context seed (§2.1).
			forkedSess.ConversationID = ""
			forkedSess.Primed = false
			forkedSess.RouteFrom = sess.ID
			forkedSess.Seed = fmt.Sprintf(
				"The student was studying %q in another session and asked a %s question. Your answer is below; continue from here.\n\nStudent: %s\n\nProf: %s",
				sess.Title, parsed.Meta.Relation, userMsg.Content, truncateText(asstMsg.Content, 8000),
			)
			forkedSess.Messages = []store.Message{userMsg, asstMsg}
			if savedLesson != nil {
				forkedSess.LessonSlug = savedLesson.Slug
			}
			_ = a.sessions.Upsert(forkedSess)

			// Remove the forked turn from parent and leave a small undoable note.
			parentUpdated, _ := a.sessions.Mutate(sess.ID, func(p *store.Session) error {
				kept := make([]store.Message, 0, len(p.Messages))
				for _, m := range p.Messages {
					if m.ID == t.userID || m.ID == t.asstID {
						continue
					}
					kept = append(kept, m)
				}
				kept = append(kept, store.Message{
					ID:        fmt.Sprintf("n-%d", time.Now().UnixNano()),
					Role:      "note",
					Content:   fmt.Sprintf("↳ moved to its own tab: %s", newTitle),
					ForkID:    forkedSess.ID,
					Timestamp: time.Now().UTC().Format(time.RFC3339),
				})
				p.AgentID = agentID
				p.ConversationID = finalConvID
				p.Primed = !useOneShot
				p.Messages = kept
				return nil
			})

			a.emitDone(TurnDonePayload{
				SessionID:     forkedSess.ID,
				Session:       forkedSess,
				Forked:        true,
				ParentSession: &parentUpdated,
				SavedLesson:   savedLesson,
				TokensUsed:    tokensUsed,
				DurationSec:   elapsed,
				EngineMode:    engineMode,
				AgentID:       agentID,
				AgentName:     agentName,
				Warning:       configWarning,
			})
			return
		}
	}

	// Normal same-session update.
	updated, _ := a.sessions.Mutate(sess.ID, func(s *store.Session) error {
		s.AgentID = agentID
		s.ConversationID = finalConvID
		s.Primed = !useOneShot
		s.Seed = "" // consumed on this turn
		s.ProfID = chosenProfID
		if savedLesson != nil {
			s.LessonSlug = savedLesson.Slug
		}
		if parsed.Meta != nil {
			if parsed.Meta.Topic != "" && (s.Title == "New Session" || s.Title == "" || strings.HasPrefix(s.Title, "Aside: ")) {
				s.Title = parsed.Meta.Topic
			}
			if len(parsed.Meta.Tags) > 0 {
				s.Tags = parsed.Meta.Tags
			}
		}
		for i := range s.Messages {
			if s.Messages[i].ID == t.asstID {
				s.Messages[i].Content = finalBody
				s.Messages[i].Thought = thought
				s.Messages[i].Corrections = parsed.Corrections
				s.Messages[i].Tools = tools
				s.Messages[i].Review = reviewRes
				s.Messages[i].Error = ""
				s.Messages[i].Timestamp = time.Now().UTC().Format(time.RFC3339)
				break
			}
		}
		return nil
	})

	a.emitDone(TurnDonePayload{
		SessionID:   updated.ID,
		Session:     updated,
		Forked:      false,
		SavedLesson: savedLesson,
		TokensUsed:  tokensUsed,
		DurationSec: elapsed,
		EngineMode:  engineMode,
		AgentID:     agentID,
		AgentName:   agentName,
		Warning:     configWarning,
	})
}

func (a *App) emitDone(p TurnDonePayload) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "prof:done", p)
	}
}

func (a *App) buildPrompt(
	sess store.Session,
	prof store.Prof,
	prompt, mode string,
	replyLength int,
	prime bool,
	existingLesson string,
) string {
	var sb strings.Builder
	if prime {
		sb.WriteString("<prof_instructions>\n")
		sb.WriteString(skills.ProfSkill)
		sb.WriteString("\n\n")
		sb.WriteString(skills.ProfAppProtocol)
		if prof.ID == "" {
			sb.WriteString("\n\nAuto-select: choose the best matching persona below, adopt its style, and put its id in <!--prof {\"prof\":\"<id>\",...}-->:\n")
			for _, p := range a.profs.List() {
				sb.WriteString(fmt.Sprintf("- %s: %s\n  %s\n", p.ID, p.Description, p.SystemHint))
			}
		} else {
			sb.WriteString("\n\nAvailable personas (put the best matching id in <!--prof {\"prof\":\"<id>\",...}-->):\n")
			for _, p := range a.profs.List() {
				sb.WriteString(fmt.Sprintf("- %s: %s\n", p.ID, p.Description))
			}
			sb.WriteString(prof.SystemHint + "\n")
		}
		sb.WriteString("</prof_instructions>\n\n")
		if sess.Seed != "" {
			sb.WriteString("<carried_context>\n")
			sb.WriteString(sess.Seed)
			sb.WriteString("\n</carried_context>\n\n")
		}
	}

	title := strings.ReplaceAll(sess.Title, `"`, "")
	today := time.Now().Format("2006-01-02")
	headerProfID := prof.ID
	if headerProfID == "" {
		headerProfID = "auto"
	}
	sb.WriteString("[prof-app] ")
	if mode == "review" {
		sb.WriteString("review ")
	}
	sb.WriteString(fmt.Sprintf("topic: %q | prof: %s | len: %d/5 (%s) | today: %s\n",
		title, headerProfID, replyLength, replyLengthDirective(replyLength), today))

	if strings.EqualFold(mode, "Quiz") || strings.EqualFold(mode, "review") {
		sb.WriteString("Mode: Quiz — Test the student's understanding with a 3-question interactive quiz, ONE question at a time. Ask Question 1 first and wait; after grading Question 3, end with <!--prof-review {\"score\":<n>,\"of\":3}-->. Keep relation as \"same\".\n")
	} else if strings.EqualFold(mode, "save") && existingLesson != "" {
		sb.WriteString("Mode: Save (merge: keep what is still true in the existing note below, add the new material from this session, and return the full merged note inside <<<LESSON ... LESSON>>>).\n")
		sb.WriteString("<existing_lesson>\n" + truncateText(existingLesson, 8000) + "\n</existing_lesson>\n")
	} else if strings.EqualFold(mode, "Reflect") {
		sb.WriteString("Mode: Reflect — Explore the listener's personal connection to the song or motif gently and collaboratively. Treat the narrator and user as distinct, never psychoanalyze, reflect their own words back alongside specific lyrics, ask 1-2 grounded questions at a time, and keep relation as \"same\".\n")
	} else if mode != "" {
		sb.WriteString(fmt.Sprintf("Mode: %s\n", mode))
	}

	sb.WriteString("\nStudent: ")
	if strings.TrimSpace(prompt) == "" && strings.EqualFold(mode, "Quiz") {
		sb.WriteString("Quiz me on what we have discussed in this session so far.")
	} else {
		sb.WriteString(prompt)
	}
	return sb.String()
}

func replyLengthDirective(level int) string {
	switch level {
	case 1:
		return "Terse — 2-4 crisp lines only, override earlier turns"
	case 2:
		return "Brief — core explanation + one quick example/gotcha under ~120 words, override earlier turns"
	case 4:
		return "Detailed — examples, Quick Uses table, Mermaid diagram where helpful, Gotchas, override earlier turns"
	case 5:
		return "Deep Dive — exhaustive breakdown, Mermaid diagram, and persona-appropriate deep sections (Quick Uses/Gotchas/Lab, Thought Experiment, or Line-by-Line/Abstract Themes/Personal Mirror), Study next, override earlier turns"
	default:
		return "Balanced — standard structured Prof format, concise scannable sections, override earlier turns"
	}
}

func countCompletedTurns(msgs []store.Message) int {
	n := 0
	for _, m := range msgs {
		if m.Role == "assistant" && m.Content != "" && m.Error == "" {
			n++
		}
	}
	return n
}

func countMessagesBefore(msgs []store.Message, targetID string) int {
	n := 0
	for _, m := range msgs {
		if m.ID == targetID {
			break
		}
		if m.Role == "user" || m.Role == "assistant" {
			n++
		}
	}
	return n
}

func capitalizeRole(role string) string {
	if role == "" {
		return ""
	}
	return strings.ToUpper(role[:1]) + role[1:]
}

func buildDigestSeed(sess store.Session, reason string) string {
	var msgs []store.Message
	for _, m := range sess.Messages {
		if m.Role == "user" || (m.Role == "assistant" && m.Content != "") {
			msgs = append(msgs, m)
		}
	}
	if len(msgs) > 12 {
		msgs = msgs[len(msgs)-12:]
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Context digest (%s) from session %q:\n", reason, sess.Title))
	for _, m := range msgs {
		sb.WriteString(fmt.Sprintf("%s: %s\n\n", capitalizeRole(m.Role), truncateText(m.Content, 800)))
	}
	return sb.String()
}

func truncateText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "\n...[truncated]"
}
