package ai

import (
	"context"
	"os"
	"path/filepath"
)

// EventKind identifies a streaming event emitted by an Engine.
type EventKind string

const (
	EvChunk   EventKind = "chunk"   // visible answer text
	EvThought EventKind = "thought" // reasoning stream
	EvTool    EventKind = "tool"    // tool call started/updated (+ guard verdict)
	EvUsage   EventKind = "usage"   // context used / size
)

// ToolCall represents an agent tool call and its guard verdict.
type ToolCall struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Status  string `json:"status"`
	Verdict string `json:"verdict,omitempty"`
}

// Event carries incremental turn output from an Engine.
type Event struct {
	Kind     EventKind
	ThreadID string
	Text     string
	Tool     *ToolCall
	Used     int
	Size     int
}

// ModelInfo describes an available AI model.
type ModelInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Engine abstracts the AI backend transport (ACP, streaming CLI, or one-shot CLI).
type Engine interface {
	Start(ctx context.Context) error
	IsLive(threadID string) bool
	NewThread(ctx context.Context, cwd string) (threadID string, models []ModelInfo, err error)
	LoadThread(ctx context.Context, threadID, cwd string) error
	Configure(ctx context.Context, threadID, model, effort string) error
	Prompt(ctx context.Context, threadID, text string) (stopReason string, err error)
	Cancel(threadID string)
	OnEvent(func(Event))
	Close() error
}

// ModelLister is optionally implemented by engines that expose selectable models.
type ModelLister interface {
	ListModels(ctx context.Context) []ModelInfo
}

// ThreadIDResolver is optionally implemented by engines whose backend assigns an external
// conversation ID after a turn completes (e.g. one-shot CLIs).
type ThreadIDResolver interface {
	LastConversationID(threadID string) string
}

// EnsurePlaygroundDir creates and returns the isolated scratch directory for agent commands.
func EnsurePlaygroundDir() string {
	dir := filepath.Join(os.TempDir(), "prof-playground")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}
