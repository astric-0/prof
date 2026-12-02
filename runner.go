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
	Error         string         `json:"error,omitempty"`
	Stopped       bool           `json:"stopped,omitempty"`
}

type sessionRunner struct {
	app       *App
	sessionID string

	mu        sync.Mutex
	queue     []queuedTurn
	busy      bool
	cancel    context.CancelFunc
	activeCh  chan ai.Event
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
	ch := r.activeCh
	r.mu.Unlock()
	if ch != nil {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (r *sessionRunner) loop() {
	for {
		r.mu.Lock()
		if len(r.queue) == 0 {
			r.busy = false
			r.cancel = nil
			r.activeCh = nil
			r.mu.Unlock()
			return
		}
		t := r.queue[0]
		r.queue = r.queue[1:]
		r.stoppedID = false
		ctx, cancel := context.WithCancel(r.app.rootCtx())
		evCh := make(chan ai.Event, 256)
		r.cancel = cancel
		r.activeCh = evCh
		r.mu.Unlock()

		r.app.executeTurn(ctx, r, t, evCh)

		cancel()
		r.mu.Lock()
		r.cancel = nil
		r.activeCh = nil
		r.mu.Unlock()
		close(evCh)
	}
}

func (r *sessionRunner) wasStopped() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stoppedID
}

// streamAggregator batches chunk/thought deltas every ~60ms for smooth WebView updates
// while accumulating the complete raw response for authoritative Go parsing on completion.
func (a *App) collectStreamEvents(
	ctx context.Context,
	sessionID, asstID string,
	evCh <-chan ai.Event,
	done <-chan struct{},
) (rawBody string, thought string, tools []store.ToolChip, tokensUsed int) {
	var bodyBuf, thoughtBuf strings.Builder
	var pendingBody, pendingThought strings.Builder
	toolMap := make(map[string]int)

	flush := func() {
		if pendingBody.Len() > 0 && a.ctx != nil {
			runtime.EventsEmit(a.ctx, "prof:event", StreamEventPayload{
				SessionID: sessionID,
				MessageID: asstID,
				Kind:      string(ai.EvChunk),
				Text:      pendingBody.String(),
			})
			pendingBody.Reset()
		}
		if pendingThought.Len() > 0 && a.ctx != nil {
			runtime.EventsEmit(a.ctx, "prof:event", StreamEventPayload{
				SessionID: sessionID,
				MessageID: asstID,
				Kind:      string(ai.EvThought),
				Text:      pendingThought.String(),
			})
			pendingThought.Reset()
		}
	}

	ticker := time.NewTicker(60 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case ev, ok := <-evCh:
			if !ok {
				flush()
				return bodyBuf.String(), thoughtBuf.String(), tools, tokensUsed
			}
			switch ev.Kind {
			case ai.EvChunk:
				bodyBuf.WriteString(ev.Text)
				pendingBody.WriteString(ev.Text)
			case ai.EvThought:
				thoughtBuf.WriteString(ev.Text)
				pendingThought.WriteString(ev.Text)
			case ai.EvTool:
				flush()
				if ev.Tool != nil {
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
						toolMap[chip.ID] = len(tools)
						tools = append(tools, chip)
					}
					if a.ctx != nil {
						runtime.EventsEmit(a.ctx, "prof:event", StreamEventPayload{
							SessionID: sessionID,
							MessageID: asstID,
							Kind:      string(ai.EvTool),
							Tool:      ev.Tool,
						})
					}
				}
			case ai.EvUsage:
				if ev.Used > 0 {
					tokensUsed = ev.Used
				}
				if a.ctx != nil {
					runtime.EventsEmit(a.ctx, "prof:event", StreamEventPayload{
						SessionID:   sessionID,
						MessageID:   asstID,
						Kind:        string(ai.EvUsage),
						TokensUsed:  ev.Used,
						ContextSize: ev.Size,
					})
				}
			}
		case <-ticker.C:
			flush()
		case <-done:
			// Drain remaining buffered events before returning.
			for {
				select {
				case ev, ok := <-evCh:
					if !ok {
						flush()
						return bodyBuf.String(), thoughtBuf.String(), tools, tokensUsed
					}
					switch ev.Kind {
					case ai.EvChunk:
						bodyBuf.WriteString(ev.Text)
						pendingBody.WriteString(ev.Text)
					case ai.EvThought:
						thoughtBuf.WriteString(ev.Text)
						pendingThought.WriteString(ev.Text)
					case ai.EvTool:
						if ev.Tool != nil {
							tools = append(tools, store.ToolChip{
								ID:      ev.Tool.ID,
								Title:   ev.Tool.Title,
								Kind:    ev.Tool.Kind,
								Status:  ev.Tool.Status,
								Verdict: ev.Tool.Verdict,
							})
						}
					case ai.EvUsage:
						if ev.Used > 0 {
							tokensUsed = ev.Used
						}
					}
				default:
					flush()
					return bodyBuf.String(), thoughtBuf.String(), tools, tokensUsed
				}
			}
		case <-ctx.Done():
			flush()
			return bodyBuf.String(), thoughtBuf.String(), tools, tokensUsed
		}
	}
}
