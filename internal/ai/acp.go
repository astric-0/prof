package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"prof/internal/logs"
)

type rpcMsg struct {
	JSONRPC string          `json:"jsonrpc,omitempty"`
	ID      *int64          `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type startAttempt struct {
	done chan struct{}
	err  error // written before close(done); read after <-done (happens-before)
}

var mcpPolicyNoiseRe = regexp.MustCompile(`(?i)\b\d+\s+mcp\s+servers?\s+blocked\s+by\s+policy\b[^\n]*\n?`)

// ACPConfig parameterizes an ACP CLI backend (binary, flags, env, model discovery, effort option).
type ACPConfig struct {
	AgentID        string
	AgentName      string
	Command        string
	Args           []string
	Env            map[string]string
	ModelsCommand  string
	ModelsArgs     []string
	EffortConfigID string
	Presets        []ModelInfo
}

// DefaultAgyACPConfig returns the default ACP configuration for the `agy` CLI.
func DefaultAgyACPConfig() ACPConfig {
	return ACPConfig{
		AgentID:        "agy",
		AgentName:      "Antigravity",
		Command:        "agy",
		Args:           []string{"acp", "--sandbox", "--disable-telemetry"},
		ModelsCommand:  "agy",
		ModelsArgs:     []string{"models"},
		EffortConfigID: "reasoning_effort",
		Presets:        DefaultAgyPresets(),
	}
}

// ResolveAgentCommand locates the executable for an agent on PATH, handling known aliases.
func ResolveAgentCommand(agentID, command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	if p, err := exec.LookPath(command); err == nil {
		return p
	}
	if strings.EqualFold(agentID, "claude") {
		for _, alt := range []string{"claude-agent-acp", "claude-code-acp"} {
			if alt != command {
				if p, err := exec.LookPath(alt); err == nil {
					return p
				}
			}
		}
	}
	return ""
}

// ACP implements Engine over a long-lived ACP stdio JSON-RPC 2.0 process.
type ACP struct {
	cwd        string
	cfg        ACPConfig
	logger     *logs.Logger
	cmdFactory func() *exec.Cmd

	startMu sync.Mutex
	attempt *startAttempt

	mu        sync.Mutex
	gen       uint64
	cmd       *exec.Cmd
	in        io.WriteCloser
	job       *jobObject
	models    []ModelInfo
	spareID   string
	live      map[string]bool
	threadCfg map[string][2]string

	wmu     sync.Mutex
	nextID  atomic.Int64
	pmu     sync.Mutex
	pending map[int64]chan rpcMsg

	supMu    sync.Mutex
	suppress map[string]bool

	rawMu     sync.Mutex
	rawInputs map[string]json.RawMessage

	onEventMu sync.RWMutex
	onEvent   func(Event)
}

// NewACP creates a long-lived ACP Engine targeting `agy acp --sandbox --disable-telemetry`.
func NewACP(cwd string, logger *logs.Logger) *ACP {
	return NewACPWithConfig(cwd, DefaultAgyACPConfig(), logger)
}

// NewACPWithConfig creates a long-lived ACP Engine configured for any ACP-compliant CLI.
func NewACPWithConfig(cwd string, cfg ACPConfig, logger *logs.Logger) *ACP {
	if cwd == "" {
		cwd = EnsurePlaygroundDir()
	}
	if strings.TrimSpace(cfg.Command) == "" {
		cfg = DefaultAgyACPConfig()
	}
	return &ACP{
		cwd:       cwd,
		cfg:       cfg,
		logger:    logger,
		live:      make(map[string]bool),
		threadCfg: make(map[string][2]string),
		pending:   make(map[int64]chan rpcMsg),
		suppress:  make(map[string]bool),
		rawInputs: make(map[string]json.RawMessage),
		cmdFactory: func() *exec.Cmd {
			bin := ResolveAgentCommand(cfg.AgentID, cfg.Command)
			if bin == "" {
				bin = cfg.Command
			}
			cmd := exec.Command(bin, cfg.Args...)
			cmd.Dir = cwd
			cmd.WaitDelay = 3 * time.Second
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			if len(cfg.Env) > 0 {
				env := os.Environ()
				for k, v := range cfg.Env {
					env = append(env, k+"="+v)
				}
				cmd.Env = env
			}
			return cmd
		},
	}
}

func (c *ACP) OnEvent(fn func(Event)) {
	c.onEventMu.Lock()
	c.onEvent = fn
	c.onEventMu.Unlock()
}

func (c *ACP) emit(ev Event) {
	c.onEventMu.RLock()
	cb := c.onEvent
	c.onEventMu.RUnlock()
	if cb != nil {
		cb(ev)
	}
}

// IsLive reports whether threadID was created or loaded in the currently running backend process.
func (c *ACP) IsLive(threadID string) bool {
	if threadID == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.live[threadID]
}

// Start launches `agy acp` once across concurrent callers using an independent boot context.
func (c *ACP) Start(ctx context.Context) error {
	c.startMu.Lock()
	if c.attempt == nil {
		a := &startAttempt{done: make(chan struct{})}
		c.attempt = a
		go c.boot(a)
	}
	a := c.attempt
	c.startMu.Unlock()

	select {
	case <-a.done:
		return a.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *ACP) boot(a *startAttempt) {
	ictx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	a.err = c.spawnAndInitialize(ictx)
	if a.err != nil {
		c.startMu.Lock()
		if c.attempt == a {
			c.attempt = nil
		}
		c.startMu.Unlock()
		close(a.done)
		return
	}
	close(a.done)

	// Warm one spare thread in the background once initialize has succeeded.
	go c.warmSpareThread()
}

func (c *ACP) warmSpareThread() {
	c.mu.Lock()
	gen := c.gen
	active := c.cmd != nil
	c.mu.Unlock()
	if !active {
		return
	}

	wctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if tid, models, err := c.newThreadDirectForGen(wctx, c.cwd, gen); err == nil {
		c.mu.Lock()
		if c.gen == gen && c.cmd != nil {
			if len(models) > 0 {
				c.models = models
			}
			if c.spareID == "" {
				c.spareID = tid
			}
		}
		c.mu.Unlock()
	}
}

func (c *ACP) spawnAndInitialize(ctx context.Context) error {
	cmd := c.cmdFactory()
	if cmd.Dir == "" {
		cmd.Dir = c.cwd
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}

	job, _ := newKillOnCloseJob()
	if err := cmd.Start(); err != nil {
		job.close()
		if c.logger != nil {
			c.logger.Logf("acp (%s) start failed: %v", c.cfg.Command, err)
		}
		return fmt.Errorf("start %s acp: %w", c.cfg.Command, err)
	}
	if job != nil && cmd.Process != nil {
		_ = job.assignPID(cmd.Process.Pid)
	}

	c.mu.Lock()
	c.gen++
	c.cmd = cmd
	c.in = stdin
	c.job = job
	c.live = make(map[string]bool)
	c.threadCfg = make(map[string][2]string)
	c.spareID = ""
	c.mu.Unlock()

	if c.logger != nil {
		c.logger.Logf("acp started pid=%d cwd=%s", cmd.Process.Pid, cmd.Dir)
	}

	stderrTail := make(chan string, 1)
	go c.readStderr(stderr, stderrTail)
	go c.readLoop(stdout, cmd, stderrTail)

	initParams := map[string]any{
		"protocolVersion": 1,
		"clientCapabilities": map[string]any{
			"fs": map[string]bool{
				"readTextFile":  false,
				"writeTextFile": false,
			},
			"terminal": false,
		},
	}
	if _, err := c.call(ctx, "initialize", initParams); err != nil {
		_ = c.Close()
		return fmt.Errorf("acp initialize: %w", err)
	}
	return nil
}

func (c *ACP) readStderr(r io.Reader, tailCh chan<- string) {
	sc := bufio.NewScanner(r)
	var tail []string
	for sc.Scan() {
		line := sc.Text()
		if c.logger != nil {
			c.logger.Logf("acp stderr: %s", line)
		}
		tail = append(tail, line)
		if len(tail) > 10 {
			tail = tail[1:]
		}
	}
	tailCh <- strings.Join(tail, " | ")
	close(tailCh)
}

func (c *ACP) readLoop(r io.Reader, ownerCmd *exec.Cmd, stderrTail <-chan string) {
	br := bufio.NewReaderSize(r, 1<<20)
	for {
		line, err := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var m rpcMsg
			if json.Unmarshal(line, &m) == nil {
				switch {
				case m.Method != "" && m.ID != nil:
					go c.handleRequest(m)
				case m.Method == "session/update":
					c.dispatchUpdate(m.Params)
				case m.ID != nil:
					c.pmu.Lock()
					ch := c.pending[*m.ID]
					delete(c.pending, *m.ID)
					c.pmu.Unlock()
					if ch != nil {
						ch <- m
					}
				}
			}
		}
		if err != nil {
			c.failAllPending("backend process exited")
			waitErr := ownerCmd.Wait()
			tail := <-stderrTail

			c.startMu.Lock()
			c.mu.Lock()
			if c.cmd == ownerCmd {
				c.attempt = nil
				c.gen++
				c.cmd = nil
				c.in = nil
				c.spareID = ""
				c.live = make(map[string]bool)
			}
			c.mu.Unlock()
			c.startMu.Unlock()

			if c.logger != nil {
				c.logger.Logf("acp readLoop ended readErr=%v waitErr=%v stderr=%q", err, waitErr, tail)
			}
			return
		}
	}
}

func (c *ACP) failAllPending(reason string) {
	c.pmu.Lock()
	defer c.pmu.Unlock()
	for id, ch := range c.pending {
		ch <- rpcMsg{Error: &rpcError{Code: -32000, Message: reason}}
		delete(c.pending, id)
	}
}

func (c *ACP) writeJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	c.wmu.Lock()
	defer c.wmu.Unlock()
	c.mu.Lock()
	in := c.in
	c.mu.Unlock()
	if in == nil {
		return errors.New("acp stdin closed")
	}
	_, err = in.Write(b)
	return err
}

func (c *ACP) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := c.nextID.Add(1)
	rawParams, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	ch := make(chan rpcMsg, 1)
	c.pmu.Lock()
	c.pending[id] = ch
	c.pmu.Unlock()

	msg := rpcMsg{
		JSONRPC: "2.0",
		ID:      &id,
		Method:  method,
		Params:  rawParams,
	}
	if err := c.writeJSON(msg); err != nil {
		c.pmu.Lock()
		delete(c.pending, id)
		c.pmu.Unlock()
		return nil, err
	}

	select {
	case <-ctx.Done():
		c.pmu.Lock()
		delete(c.pending, id)
		c.pmu.Unlock()
		return nil, ctx.Err()
	case resp := <-ch:
		if resp.Error != nil {
			return nil, fmt.Errorf("rpc %s (%d): %s", method, resp.Error.Code, resp.Error.Message)
		}
		return resp.Result, nil
	}
}

func (c *ACP) notify(method string, params any) error {
	rawParams, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.writeJSON(rpcMsg{
		JSONRPC: "2.0",
		Method:  method,
		Params:  rawParams,
	})
}

func isTransientACPError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "econnreset") ||
		strings.Contains(msg, "socket hang up")
}

func (c *ACP) retryCall(ctx context.Context, method string, params any) (json.RawMessage, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := c.Start(ctx); err != nil {
			return nil, err
		}
		res, err := c.call(ctx, method, params)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if !isTransientACPError(err) || ctx.Err() != nil {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 400 * time.Millisecond):
		}
	}
	return nil, lastErr
}

func (c *ACP) newThreadDirect(ctx context.Context, cwd string) (string, []ModelInfo, error) {
	c.mu.Lock()
	gen := c.gen
	c.mu.Unlock()
	return c.newThreadDirectForGen(ctx, cwd, gen)
}

func (c *ACP) newThreadDirectForGen(ctx context.Context, cwd string, gen uint64) (string, []ModelInfo, error) {
	if cwd == "" {
		cwd = c.cwd
	}
	res, err := c.retryCall(ctx, "session/new", map[string]any{
		"cwd":        cwd,
		"mcpServers": []any{},
	})
	if err != nil {
		return "", nil, err
	}
	var out struct {
		SessionID string `json:"sessionId"`
		Models    *struct {
			AvailableModels []struct {
				ModelID string `json:"modelId"`
				Name    string `json:"name"`
			} `json:"availableModels"`
		} `json:"models"`
	}
	if err := json.Unmarshal(res, &out); err != nil {
		return "", nil, err
	}
	models := make([]ModelInfo, 0)
	if out.Models != nil {
		for _, m := range out.Models.AvailableModels {
			models = append(models, ModelInfo{ID: m.ModelID, Name: m.Name})
		}
	}
	if out.SessionID != "" {
		c.mu.Lock()
		if c.gen == gen && c.cmd != nil {
			c.live[out.SessionID] = true
			if len(models) > 0 {
				c.models = append([]ModelInfo(nil), models...)
			}
		}
		c.mu.Unlock()
	}
	return out.SessionID, models, nil
}

// NewThread hands out the warm spare thread if available and refills one in the background.
func (c *ACP) NewThread(ctx context.Context, cwd string) (string, []ModelInfo, error) {
	if err := c.Start(ctx); err != nil {
		return "", nil, err
	}
	c.mu.Lock()
	spare := c.spareID
	models := append([]ModelInfo(nil), c.models...)
	c.spareID = ""
	if spare != "" {
		c.live[spare] = true
	}
	c.mu.Unlock()

	if spare != "" {
		go c.warmSpareThread()
		return spare, models, nil
	}
	return c.newThreadDirect(ctx, cwd)
}

// ListModels returns available models from the configured CLI command, live ACP session
// handshake, or fallback presets.
func (c *ACP) ListModels(ctx context.Context) []ModelInfo {
	if c.cfg.ModelsCommand != "" {
		if models := ListModelsFromCommand(ctx, c.cfg.ModelsCommand, c.cfg.ModelsArgs); len(models) > 0 {
			return models
		}
	}

	c.mu.Lock()
	cached := append([]ModelInfo(nil), c.models...)
	c.mu.Unlock()
	if len(cached) > 0 {
		return cached
	}

	if err := c.Start(ctx); err == nil {
		c.mu.Lock()
		cached = append([]ModelInfo(nil), c.models...)
		c.mu.Unlock()
		if len(cached) > 0 {
			return cached
		}

		if tid, models, err := c.newThreadDirect(ctx, c.cwd); err == nil {
			c.mu.Lock()
			if tid != "" && c.spareID == "" && c.cmd != nil {
				c.spareID = tid
			}
			c.mu.Unlock()
			if len(models) > 0 {
				return models
			}
		}
	}

	if len(c.cfg.Presets) > 0 {
		return append([]ModelInfo(nil), c.cfg.Presets...)
	}
	return nil
}

// LoadThread resumes a thread while suppressing replayed session/update events.
func (c *ACP) LoadThread(ctx context.Context, threadID, cwd string) error {
	if err := c.Start(ctx); err != nil {
		return err
	}
	c.mu.Lock()
	gen := c.gen
	c.mu.Unlock()

	if cwd == "" {
		cwd = c.cwd
	}
	c.supMu.Lock()
	c.suppress[threadID] = true
	c.supMu.Unlock()
	defer func() {
		c.supMu.Lock()
		delete(c.suppress, threadID)
		c.supMu.Unlock()
	}()

	_, err := c.retryCall(ctx, "session/load", map[string]any{
		"sessionId":  threadID,
		"cwd":        cwd,
		"mcpServers": []any{},
	})
	if err == nil {
		c.mu.Lock()
		if c.gen == gen && c.cmd != nil {
			c.live[threadID] = true
		}
		c.mu.Unlock()
	}
	return err
}

func (c *ACP) Configure(ctx context.Context, threadID, model, effort string) error {
	c.mu.Lock()
	prev := c.threadCfg[threadID]
	c.mu.Unlock()

	if model != "" && model != prev[0] {
		if _, err := c.call(ctx, "session/set_model", map[string]any{
			"sessionId": threadID,
			"modelId":   model,
		}); err != nil {
			return err
		}
	}
	if effort != "" && effort != prev[1] && c.cfg.EffortConfigID != "" {
		if _, err := c.call(ctx, "session/set_config_option", map[string]any{
			"sessionId": threadID,
			"configId":  c.cfg.EffortConfigID,
			"value":     effort,
		}); err != nil {
			if c.logger != nil {
				c.logger.Logf("acp set_config_option %s=%q ignored: %v", c.cfg.EffortConfigID, effort, err)
			}
		}
	}

	c.mu.Lock()
	c.threadCfg[threadID] = [2]string{model, effort}
	c.mu.Unlock()
	return nil
}

func (c *ACP) Prompt(ctx context.Context, threadID, text string) (string, error) {
	if err := c.Start(ctx); err != nil {
		return "", err
	}
	res, err := c.call(ctx, "session/prompt", map[string]any{
		"sessionId": threadID,
		"prompt": []map[string]string{
			{"type": "text", "text": text},
		},
	})
	if err != nil {
		if errors.Is(err, context.Canceled) {
			c.Cancel(threadID)
		}
		return "", err
	}
	var out struct {
		StopReason string `json:"stopReason"`
	}
	_ = json.Unmarshal(res, &out)
	return out.StopReason, nil
}

func (c *ACP) Cancel(threadID string) {
	if threadID == "" {
		return
	}
	_ = c.notify("session/cancel", map[string]any{"sessionId": threadID})
}

func (c *ACP) Close() error {
	c.startMu.Lock()
	c.attempt = nil
	c.mu.Lock()
	in := c.in
	cmd := c.cmd
	job := c.job
	c.gen++
	c.in = nil
	c.cmd = nil
	c.job = nil
	c.spareID = ""
	c.models = nil
	c.live = make(map[string]bool)
	c.mu.Unlock()
	c.startMu.Unlock()

	if in != nil {
		_ = in.Close()
	}
	if job != nil {
		job.close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	c.failAllPending("acp closed")
	return nil
}

func (c *ACP) cacheRawInput(toolCallID string, raw json.RawMessage) {
	if toolCallID == "" || len(raw) == 0 || string(raw) == "null" {
		return
	}
	c.rawMu.Lock()
	c.rawInputs[toolCallID] = append(json.RawMessage(nil), raw...)
	c.rawMu.Unlock()
}

func (c *ACP) lookupRawInput(toolCallID string) json.RawMessage {
	if toolCallID == "" {
		return nil
	}
	c.rawMu.Lock()
	defer c.rawMu.Unlock()
	return c.rawInputs[toolCallID]
}

func (c *ACP) deleteRawInput(toolCallID string) {
	if toolCallID == "" {
		return
	}
	c.rawMu.Lock()
	delete(c.rawInputs, toolCallID)
	c.rawMu.Unlock()
}

func (c *ACP) handleRequest(m rpcMsg) {
	if m.Method == "session/request_permission" {
		var p struct {
			SessionID string `json:"sessionId"`
			ToolCall  struct {
				ToolCallID string          `json:"toolCallId"`
				Title      string          `json:"title"`
				Kind       string          `json:"kind"`
				RawInput   json.RawMessage `json:"rawInput"`
			} `json:"toolCall"`
			Options []PermOption `json:"options"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			if c.logger != nil {
				c.logger.Logf("perm unmarshal failed: %v params=%s", err, string(m.Params))
			}
			_ = c.writeJSON(rpcMsg{
				JSONRPC: "2.0",
				ID:      m.ID,
				Result:  mustMarshal(map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}),
			})
			return
		}

		ri := p.ToolCall.RawInput
		if len(ri) == 0 || string(ri) == "null" {
			ri = c.lookupRawInput(p.ToolCall.ToolCallID)
		}
		allow, verdict := EvaluatePermission(p.ToolCall.Kind, ri, p.ToolCall.Title)
		optID := PickPermissionOption(p.Options, allow)
		if c.logger != nil {
			c.logger.Logf("perm thread=%s kind=%s title=%q allow=%v verdict=%q opt=%s",
				p.SessionID, p.ToolCall.Kind, p.ToolCall.Title, allow, verdict, optID)
		}
		c.emit(Event{
			Kind:     EvTool,
			ThreadID: p.SessionID,
			Tool: &ToolCall{
				ID:      p.ToolCall.ToolCallID,
				Title:   p.ToolCall.Title,
				Kind:    p.ToolCall.Kind,
				Status:  verdict,
				Verdict: verdict,
			},
		})
		outcome := map[string]any{"outcome": "cancelled"}
		if optID != "" {
			outcome = map[string]any{"outcome": "selected", "optionId": optID}
		}
		_ = c.writeJSON(rpcMsg{
			JSONRPC: "2.0",
			ID:      m.ID,
			Result:  mustMarshal(map[string]any{"outcome": outcome}),
		})
		return
	}

	_ = c.writeJSON(rpcMsg{
		JSONRPC: "2.0",
		ID:      m.ID,
		Error:   &rpcError{Code: -32601, Message: "unsupported client method"},
	})
}

func (c *ACP) dispatchUpdate(raw json.RawMessage) {
	var msg struct {
		SessionID string `json:"sessionId"`
		Update    struct {
			SessionUpdate string `json:"sessionUpdate"`
			Content       *struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			ToolCallID string          `json:"toolCallId"`
			Title      string          `json:"title"`
			Kind       string          `json:"kind"`
			Status     string          `json:"status"`
			RawInput   json.RawMessage `json:"rawInput"`
			Used       int             `json:"used"`
			Size       int             `json:"size"`
		} `json:"update"`
	}
	if json.Unmarshal(raw, &msg) != nil {
		return
	}

	c.supMu.Lock()
	suppressed := c.suppress[msg.SessionID]
	c.supMu.Unlock()
	if suppressed {
		return
	}

	u := msg.Update
	switch u.SessionUpdate {
	case "agent_message_chunk":
		if u.Content != nil && u.Content.Text != "" {
			clean := mcpPolicyNoiseRe.ReplaceAllString(u.Content.Text, "")
			if clean != "" {
				c.emit(Event{Kind: EvChunk, ThreadID: msg.SessionID, Text: clean})
			}
		}
	case "agent_thought_chunk":
		if u.Content != nil && u.Content.Text != "" {
			c.emit(Event{Kind: EvThought, ThreadID: msg.SessionID, Text: u.Content.Text})
		}
	case "tool_call", "tool_call_update":
		if len(u.RawInput) > 0 && string(u.RawInput) != "null" {
			c.cacheRawInput(u.ToolCallID, u.RawInput)
		}
		if u.Status == "completed" || u.Status == "failed" {
			c.deleteRawInput(u.ToolCallID)
		}
		c.emit(Event{
			Kind:     EvTool,
			ThreadID: msg.SessionID,
			Tool: &ToolCall{
				ID:     u.ToolCallID,
				Title:  u.Title,
				Kind:   u.Kind,
				Status: u.Status,
			},
		})
	case "usage_update":
		c.emit(Event{
			Kind:     EvUsage,
			ThreadID: msg.SessionID,
			Used:     u.Used,
			Size:     u.Size,
		})
	}
}

func mustMarshal(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
