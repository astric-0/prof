package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"prof/internal/logs"
)

// AgyResult represents the JSON payload returned by `agy --output-format json`.
type AgyResult struct {
	ConversationID  string  `json:"conversation_id"`
	Status          string  `json:"status"`
	Response        string  `json:"response"`
	DurationSeconds float64 `json:"duration_seconds"`
	Usage           struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
		TotalTokens  int `json:"total_tokens"`
	} `json:"usage"`
}

// AgyOneShot implements Engine by spawning `agy --output-format json --sandbox --mode plan` per turn.
type AgyOneShot struct {
	cwd    string
	logger *logs.Logger

	mu       sync.Mutex
	onEvent  func(Event)
	models   map[string]string // threadID -> model
	efforts  map[string]string // threadID -> effort
	lastConv map[string]string // threadID -> real backend conversation_id
	cancels  map[string]context.CancelFunc
}

// NewAgyOneShot creates a one-shot Engine running inside cwd.
func NewAgyOneShot(cwd string, logger *logs.Logger) *AgyOneShot {
	if cwd == "" {
		cwd = EnsurePlaygroundDir()
	}
	return &AgyOneShot{
		cwd:      cwd,
		logger:   logger,
		models:   make(map[string]string),
		efforts:  make(map[string]string),
		lastConv: make(map[string]string),
		cancels:  make(map[string]context.CancelFunc),
	}
}

func (a *AgyOneShot) Start(ctx context.Context) error { return nil }

// IsLive is always true for one-shot invocations because each turn resumes by --conversation ID.
func (a *AgyOneShot) IsLive(threadID string) bool { return true }

func (a *AgyOneShot) NewThread(ctx context.Context, cwd string) (string, []ModelInfo, error) {
	return fmt.Sprintf("oneshot-%d", time.Now().UnixNano()), ListModels(ctx), nil
}

func (a *AgyOneShot) LoadThread(ctx context.Context, threadID, cwd string) error {
	return nil
}

func (a *AgyOneShot) Configure(ctx context.Context, threadID, model, effort string) error {
	a.mu.Lock()
	a.models[threadID] = model
	a.efforts[threadID] = effort
	a.mu.Unlock()
	return nil
}

// LastConversationID returns the real agy conversation ID produced by the last Prompt on threadID.
func (a *AgyOneShot) LastConversationID(threadID string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastConv[threadID]
}

func (a *AgyOneShot) OnEvent(fn func(Event)) {
	a.mu.Lock()
	a.onEvent = fn
	a.mu.Unlock()
}

func (a *AgyOneShot) Cancel(threadID string) {
	a.mu.Lock()
	cancel := a.cancels[threadID]
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *AgyOneShot) Close() error {
	a.mu.Lock()
	for _, cancel := range a.cancels {
		if cancel != nil {
			cancel()
		}
	}
	a.mu.Unlock()
	return nil
}

func (a *AgyOneShot) Prompt(ctx context.Context, threadID, text string) (string, error) {
	a.mu.Lock()
	model := a.models[threadID]
	effort := a.efforts[threadID]
	cb := a.onEvent
	pCtx, cancel := context.WithCancel(ctx)
	a.cancels[threadID] = cancel
	a.mu.Unlock()

	defer func() {
		cancel()
		a.mu.Lock()
		delete(a.cancels, threadID)
		a.mu.Unlock()
	}()

	res, err := AskAgyInDir(pCtx, a.cwd, text, threadID, model, effort, a.logger)
	if err != nil {
		return "", err
	}

	a.mu.Lock()
	a.lastConv[threadID] = res.ConversationID
	a.mu.Unlock()

	if cb != nil {
		if res.Response != "" {
			cb(Event{Kind: EvChunk, ThreadID: threadID, Text: res.Response})
		}
		if res.Usage.TotalTokens > 0 {
			cb(Event{Kind: EvUsage, ThreadID: threadID, Used: res.Usage.TotalTokens})
		}
	}
	return res.Status, nil
}

// ParseAgyResultJSON extracts the AgyResult object from CLI stdout even when warnings precede it.
func ParseAgyResultJSON(raw string) (AgyResult, error) {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var res AgyResult
		if err := json.Unmarshal([]byte(line), &res); err == nil &&
			(res.Response != "" || res.ConversationID != "" || res.Status != "") {
			return res, nil
		}
	}

	for i := 0; i < len(raw); i++ {
		if raw[i] != '{' {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(raw[i:]))
		var res AgyResult
		if err := dec.Decode(&res); err == nil &&
			(res.Response != "" || res.ConversationID != "" || res.Status != "") {
			return res, nil
		} else if err == io.EOF {
			break
		}
	}

	return AgyResult{}, fmt.Errorf("unexpected agy output (no valid result JSON): %s", strings.TrimSpace(raw))
}

// AskAgy invokes the local `agy` CLI in an isolated scratch dir and parses its JSON output.
func AskAgy(ctx context.Context, prompt string, conversationID string, model string, effort string) (AgyResult, error) {
	return AskAgyInDir(ctx, EnsurePlaygroundDir(), prompt, conversationID, model, effort, nil)
}

// AskAgyInDir invokes `agy` inside cwd with --sandbox --mode plan and a kill-on-close Job Object.
func AskAgyInDir(ctx context.Context, cwd string, prompt string, conversationID string, model string, effort string, logger *logs.Logger) (AgyResult, error) {
	args := []string{"--output-format", "json", "--sandbox", "--mode", "plan"}
	if conversationID != "" && !strings.HasPrefix(conversationID, "oneshot-") {
		args = append(args, "--conversation", conversationID)
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}

	cmd := exec.CommandContext(ctx, "agy", args...)
	cmd.Dir = cwd
	cmd.WaitDelay = 3 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = strings.NewReader(prompt)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	job, _ := newKillOnCloseJob()
	defer job.close()

	start := time.Now()
	if err := cmd.Start(); err != nil {
		return AgyResult{}, fmt.Errorf("agy start failed: %w", err)
	}
	if job != nil && cmd.Process != nil {
		_ = job.assignPID(cmd.Process.Pid)
	}

	err := cmd.Wait()
	if logger != nil {
		logger.Logf("agy-oneshot exit err=%v elapsed=%s conv=%q", err, time.Since(start).Round(time.Millisecond), conversationID)
		if se := strings.TrimSpace(stderr.String()); se != "" {
			logger.Logf("agy-oneshot stderr: %s", se)
		}
	}

	if err != nil {
		if ctx.Err() == context.Canceled {
			job.close()
			return AgyResult{}, context.Canceled
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		return AgyResult{}, fmt.Errorf("agy failed: %w (%s)", err, msg)
	}

	return ParseAgyResultJSON(stdout.String())
}

// DefaultAgyPresets returns built-in fallback models for the agy CLI.
func DefaultAgyPresets() []ModelInfo {
	return []ModelInfo{
		{ID: "gemini-4-hydrogen-high", Name: "Gemini 4 Hydrogen (High)"},
		{ID: "gemini-4-hydrogen-medium", Name: "Gemini 4 Hydrogen (Medium)"},
		{ID: "gemini-3.8-flash-high", Name: "Gemini 3.8 Flash (High)"},
		{ID: "claude-sonnet-4-6", Name: "Claude Sonnet 4.6 (Thinking)"},
		{ID: "claude-opus-4-6-thinking", Name: "Claude Opus 4.6 (Thinking)"},
	}
}

// ParseModelListOutput extracts ModelInfo entries from tab-separated (`agy models`)
// or unindented `id (Name)` (`gemini --list-models`) CLI stdout.
func ParseModelListOutput(raw string) []ModelInfo {
	var models []ModelInfo
	seen := make(map[string]bool)
	for _, rawLine := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if rawLine == "" || rawLine[0] == ' ' || rawLine[0] == '\t' {
			continue
		}
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "Fetching") || strings.HasPrefix(line, "Loaded ") || strings.HasSuffix(line, ":") {
			continue
		}
		var id, name string
		if parts := strings.SplitN(line, "\t", 2); len(parts) == 2 {
			id = strings.TrimSpace(parts[0])
			name = strings.TrimSpace(parts[1])
		} else if idx := strings.Index(line, " ("); idx > 0 && strings.HasSuffix(line, ")") {
			candID := strings.TrimSpace(line[:idx])
			if !strings.ContainsAny(candID, " \t") {
				id = candID
				name = strings.TrimSpace(line[idx+2 : len(line)-1])
			}
		}
		if id != "" && !seen[id] {
			seen[id] = true
			if name == "" {
				name = id
			}
			models = append(models, ModelInfo{ID: id, Name: name})
		}
	}
	return models
}

// ListModelsFromCommand queries an agent's model-listing CLI subcommand.
func ListModelsFromCommand(ctx context.Context, command string, args []string) []ModelInfo {
	command = strings.TrimSpace(command)
	if command == "" {
		return nil
	}
	bin := ResolveAgentCommand("", command)
	if bin == "" {
		bin = command
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = EnsurePlaygroundDir()
	cmd.WaitDelay = 2 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return nil
	}
	return ParseModelListOutput(stdout.String())
}

// ListModels queries `agy models` and falls back to built-in presets if unavailable.
func ListModels(ctx context.Context) []ModelInfo {
	if models := ListModelsFromCommand(ctx, "agy", []string{"models"}); len(models) > 0 {
		return models
	}
	return DefaultAgyPresets()
}
