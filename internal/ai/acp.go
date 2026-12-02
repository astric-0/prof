package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

var mcpPolicyNoiseRe = regexp.MustCompile(`(?i)\b\d+\s+mcp\s+servers?\s+blocked\s+by\s+policy\b[^\n]*\n?`)

// ACP implements Engine over a long-lived `agy acp` stdio JSON-RPC 2.0 process.
type ACP struct {
	cwd    string
	logger *logs.Logger

	mu      sync.Mutex
	cmd     *exec.Cmd
	in      io.WriteCloser
	job     *jobObject
	started bool
	models  []ModelInfo
	spareID string

	wmu     sync.Mutex
	nextID  atomic.Int64
	pmu     sync.Mutex
	pending map[int64]chan rpcMsg

	supMu      sync.Mutex
	suppress   map[string]bool // threadID -> suppress UI replay during session/load
	threadCfg  map[string][2]string
	onEventMu  sync.RWMutex
	onEvent    func(Event)
}

// NewACP creates a long-lived ACP Engine targeting `agy acp --sandbox --disable-telemetry`.
func NewACP(cwd string, logger *logs.Logger) *ACP {
	if cwd == "" {
		cwd = EnsurePlaygroundDir()
	}
	return &ACP{
		cwd:       cwd,
		logger:    logger,
		pending:   make(map[int64]chan rpcMsg),
		suppress:  make(map[string]bool),
		threadCfg: make(map[string][2]string),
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

// Start launches `agy acp`, completes `initialize`, and warms one spare thread.
func (c *ACP) Start(ctx context.Context) error {
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	cmd := exec.Command("agy", "acp", "--sandbox", "--disable-telemetry")
	cmd.Dir = c.cwd
	cmd.WaitDelay = 3 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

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
		return fmt.Errorf("start agy acp: %w", err)
	}
	if job != nil && cmd.Process != nil {
		_ = job.assignPID(cmd.Process.Pid)
	}

	c.mu.Lock()
	c.cmd = cmd
	c.in = stdin
	c.job = job
	c.started = true
	c.mu.Unlock()

	if c.logger != nil {
		c.logger.Logf("acp started pid=%d cwd=%s", cmd.Process.Pid, c.cwd)
	}

	go c.readLoop(stdout)
	go c.readStderr(stderr)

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

	// Warm one spare thread asynchronously so the first new tab feels instant.
	go func() {
		wctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if tid, models, err := c.newThreadDirect(wctx, c.cwd); err == nil {
			c.mu.Lock()
			if len(models) > 0 {
				c.models = models
			}
			if c.spareID == "" {
				c.spareID = tid
			}
			c.mu.Unlock()
		}
	}()

	return nil
}

func (c *ACP) readStderr(r io.Reader) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		if c.logger != nil {
			c.logger.Logf("acp stderr: %s", sc.Text())
		}
	}
}

func (c *ACP) readLoop(r io.Reader) {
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
			c.mu.Lock()
			c.started = false
			c.mu.Unlock()
			if c.logger != nil {
				c.logger.Logf("acp readLoop ended: %v", err)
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
	c.mu.Unlock()

	if spare != "" {
		go func() {
			wctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if tid, m, err := c.newThreadDirect(wctx, c.cwd); err == nil {
				c.mu.Lock()
				if len(m) > 0 {
					c.models = m
				}
				if c.spareID == "" {
					c.spareID = tid
				}
				c.mu.Unlock()
			}
		}()
		return spare, models, nil
	}
	return c.newThreadDirect(ctx, cwd)
}

// LoadThread resumes a thread while suppressing replayed session/update events.
func (c *ACP) LoadThread(ctx context.Context, threadID, cwd string) error {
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
	if effort != "" && effort != prev[1] {
		if _, err := c.call(ctx, "session/set_config_option", map[string]any{
			"sessionId": threadID,
			"configId":  "reasoning_effort",
			"value":     effort,
		}); err != nil {
			if c.logger != nil {
				c.logger.Logf("acp set_config_option effort=%q ignored: %v", effort, err)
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
	c.mu.Lock()
	in := c.in
	cmd := c.cmd
	job := c.job
	c.in = nil
	c.cmd = nil
	c.job = nil
	c.started = false
	c.spareID = ""
	c.mu.Unlock()

	if in != nil {
		_ = in.Close()
	}
	if job != nil {
		job.close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
	c.failAllPending("acp closed")
	return nil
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
		if json.Unmarshal(m.Params, &p) == nil {
			allow, verdict := EvaluatePermission(p.ToolCall.Kind, p.ToolCall.RawInput, p.ToolCall.Title)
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
			ToolCallID string `json:"toolCallId"`
			Title      string `json:"title"`
			Kind       string `json:"kind"`
			Status     string `json:"status"`
			Used       int    `json:"used"`
			Size       int    `json:"size"`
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
