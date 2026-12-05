package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"prof/internal/ai"
	"prof/internal/store"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type queuedTurn struct {
	req       AskRequest
	userID    string
	asstID    string
	forceSide bool
}

// StreamEventPayload is emitted to React via Wails event "prof:event".
type StreamEventPayload struct {
	SessionID   string       `json:"sessionId"`
	MessageID   string       `json:"messageId"`
	Kind        string       `json:"kind"` // "chunk" | "thought" | "tool" | "usage"
	Text        string       `json:"text,omitempty"`
	Tool        *ai.ToolCall `json:"tool,omitempty"`
	TokensUsed  int          `json:"tokensUsed,omitempty"`
	ContextSize int          `json:"contextSize,omitempty"`
}

// TurnDonePayload is emitted to React via Wails event "prof:done".
type TurnDonePayload struct {
	SessionID     string         `json:"sessionId"`
	Session       store.Session  `json:"session"`
	Forked        bool           `json:"forked"`
	ParentSession *store.Session `json:"parentSession,omitempty"`
	SavedLesson   *store.Lesson  `json:"savedLesson,omitempty"`
	TokensUsed    int            `json:"tokensUsed"`
	DurationSec   float64        `json:"durationSec"`
	EngineMode    string         `json:"engineMode,omitempty"` // "acp" | "one-shot"
	AgentID       string         `json:"agentId,omitempty"`
	AgentName     string         `json:"agentName,omitempty"`
	Warning       string         `json:"warning,omitempty"`
	Error         string         `json:"error,omitempty"`
	Stopped       bool           `json:"stopped,omitempty"`
}

// eventQueue is an unbounded per-turn FIFO with a coalescing 1-slot doorbell so
// the ACP read loop never blocks and chunks are never dropped.
type eventQueue struct {
	mu     sync.Mutex
	items  []ai.Event
	notify chan struct{}
}

func newEventQueue() *eventQueue {
	return &eventQueue{notify: make(chan struct{}, 1)}
}

func (q *eventQueue) push(ev ai.Event) {
	q.mu.Lock()
	q.items = append(q.items, ev)
	q.mu.Unlock()
	select {
	case q.notify <- struct{}{}:
	default: // doorbell already ringing; item is safely queued
	}
}

func (q *eventQueue) drain() []ai.Event {
	q.mu.Lock()
	if len(q.items) == 0 {
		q.mu.Unlock()
		return nil
	}
	out := q.items
	q.items = nil
	q.mu.Unlock()
	return out
}

type sessionRunner struct {
	app       *App
	sessionID string

	mu        sync.Mutex
	queue     []queuedTurn
	busy      bool
	cancel    context.CancelFunc
	activeQ   *eventQueue
	stoppedID bool
}

func newSessionRunner(app *App, sessionID string) *sessionRunner {
	return &sessionRunner{
		app:       app,
		sessionID: sessionID,
	}
}

func (r *sessionRunner) enqueue(t queuedTurn) {
	r.mu.Lock()
	r.queue = append(r.queue, t)
	shouldStart := !r.busy
	if shouldStart {
		r.busy = true
	}
	r.mu.Unlock()

	if shouldStart {
		go r.loop()
	}
}

func (r *sessionRunner) stop() {
	r.mu.Lock()
	r.queue = nil
	r.stoppedID = true
	cancel := r.cancel
	r.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (r *sessionRunner) pushEvent(ev ai.Event) {
	r.mu.Lock()
	q := r.activeQ
	r.mu.Unlock()
	if q != nil {
		q.push(ev)
	}
}

func (r *sessionRunner) loop() {
	for {
		r.mu.Lock()
		if len(r.queue) == 0 {
			r.busy = false
			r.cancel = nil
			r.activeQ = nil
			r.mu.Unlock()
			return
		}
		t := r.queue[0]
		r.queue = r.queue[1:]
		r.stoppedID = false
		ctx, cancel := context.WithCancel(r.app.rootCtx())
		q := newEventQueue()
		r.cancel = cancel
		r.activeQ = q
		r.mu.Unlock()

		r.app.executeTurn(ctx, r, t, q)

		cancel()
		r.mu.Lock()
		r.cancel = nil
		r.activeQ = nil
		r.mu.Unlock()
	}
}

func (r *sessionRunner) wasStopped() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stoppedID
}

// collectStreamEvents batches chunk/thought deltas every ~60ms for smooth WebView updates
// while accumulating the complete raw response losslessly for authoritative Go parsing.
func (a *App) collectStreamEvents(
	ctx context.Context,
	sessionID, asstID string,
	q *eventQueue,
	promptDone <-chan struct{},
) (rawBody string, thought string, tools []store.ToolChip, tokensUsed int) {
	var bodyBuf, thoughtBuf strings.Builder
	var pendingBody, pendingThought strings.Builder
	toolMap := make(map[string]int)

	emit := func(payload StreamEventPayload) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "prof:event", payload)
		}
	}

	flush := func() {
		if pendingBody.Len() > 0 {
			emit(StreamEventPayload{
				SessionID: sessionID,
				MessageID: asstID,
				Kind:      string(ai.EvChunk),
				Text:      pendingBody.String(),
			})
			pendingBody.Reset()
		}
		if pendingThought.Len() > 0 {
			emit(StreamEventPayload{
				SessionID: sessionID,
				MessageID: asstID,
				Kind:      string(ai.EvThought),
				Text:      pendingThought.String(),
			})
			pendingThought.Reset()
		}
	}

	handle := func(ev ai.Event) {
		switch ev.Kind {
		case ai.EvChunk:
			bodyBuf.WriteString(ev.Text)
			pendingBody.WriteString(ev.Text)
		case ai.EvThought:
			thoughtBuf.WriteString(ev.Text)
			pendingThought.WriteString(ev.Text)
		case ai.EvTool:
			flush()
			if ev.Tool == nil {
				return
			}
			chip := store.ToolChip{
				ID:      ev.Tool.ID,
				Title:   ev.Tool.Title,
				Kind:    ev.Tool.Kind,
				Status:  ev.Tool.Status,
				Verdict: ev.Tool.Verdict,
			}
			if idx, ok := toolMap[chip.ID]; ok && chip.ID != "" {
				if chip.Title == "" {
					chip.Title = tools[idx].Title
				}
				if chip.Kind == "" {
					chip.Kind = tools[idx].Kind
				}
				if chip.Verdict == "" {
					chip.Verdict = tools[idx].Verdict
				}
				tools[idx] = chip
			} else {
				if chip.ID != "" {
					toolMap[chip.ID] = len(tools)
				}
				tools = append(tools, chip)
			}
			emit(StreamEventPayload{
				SessionID: sessionID,
				MessageID: asstID,
				Kind:      string(ai.EvTool),
				Tool:      ev.Tool,
			})
		case ai.EvUsage:
			if ev.Used > 0 {
				tokensUsed = ev.Used
			}
			emit(StreamEventPayload{
				SessionID:   sessionID,
				MessageID:   asstID,
				Kind:        string(ai.EvUsage),
				TokensUsed:  ev.Used,
				ContextSize: ev.Size,
			})
		}
	}

	ticker := time.NewTicker(60 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-q.notify:
			for _, ev := range q.drain() {
				handle(ev)
			}
		case <-ticker.C:
			flush()
		case <-promptDone:
			// Complete-drain invariant: the backend writes every session/update for a turn
			// before the session/prompt response on the same stdout, and readLoop pushes to q
			// synchronously in line order—so every turn event is already in q when promptDone closes.
			for _, ev := range q.drain() {
				handle(ev)
			}
			flush()
			return bodyBuf.String(), thoughtBuf.String(), tools, tokensUsed
		case <-ctx.Done():
			for _, ev := range q.drain() {
				handle(ev)
			}
			flush()
			return bodyBuf.String(), thoughtBuf.String(), tools, tokensUsed
		}
	}
}
