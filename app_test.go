package main

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"prof/internal/ai"
	"prof/internal/store"
)

type fakeEngine struct {
	live          map[string]bool
	loadCalls     int
	newCalls      int
	loadedThreads []string
	closed        bool
}

func newFakeEngine() *fakeEngine {
	return &fakeEngine{live: make(map[string]bool)}
}

func (f *fakeEngine) Start(ctx context.Context) error { return nil }
func (f *fakeEngine) IsLive(threadID string) bool     { return f.live[threadID] }
func (f *fakeEngine) NewThread(ctx context.Context, cwd string) (string, []ai.ModelInfo, error) {
	f.newCalls++
	id := "new-thread"
	f.live[id] = true
	return id, nil, nil
}
func (f *fakeEngine) LoadThread(ctx context.Context, threadID, cwd string) error {
	f.loadCalls++
	f.loadedThreads = append(f.loadedThreads, threadID)
	f.live[threadID] = true
	return nil
}
func (f *fakeEngine) Configure(ctx context.Context, threadID, model, effort string) error { return nil }
func (f *fakeEngine) Prompt(ctx context.Context, threadID, text string) (string, error)   { return "end_turn", nil }
func (f *fakeEngine) Cancel(threadID string)                                              {}
func (f *fakeEngine) OnEvent(func(ai.Event))                                              {}
func (f *fakeEngine) Close() error {
	f.closed = true
	return nil
}

func TestEnsureThreadResumesPrimedSessionAfterRestart(t *testing.T) {
	dataDir := t.TempDir()
	profs, err := store.NewProfStore(dataDir)
	if err != nil {
		t.Fatalf("NewProfStore failed: %v", err)
	}
	app := &App{profs: profs, cwd: t.TempDir()}

	sess := store.Session{
		ID:             "s1",
		Title:          "Git Diff",
		ProfID:         "dev",
		ConversationID: "thread-persisted",
		Primed:         true, // already sent skill text in previous process
	}

	// Simulate app restart or backend crash: fresh fakeEngine has empty live map.
	fake := newFakeEngine()
	eng, tid, useOneShot := app.ensureThread(context.Background(), &sess, fake)
	if useOneShot || eng != fake {
		t.Fatalf("expected primary fakeEngine, got useOneShot=%v", useOneShot)
	}
	if tid != "thread-persisted" {
		t.Fatalf("expected persisted thread-persisted, got %q", tid)
	}
	if fake.loadCalls != 1 || fake.newCalls != 0 {
		t.Fatalf("expected LoadThread once and NewThread zero times, got load=%d new=%d", fake.loadCalls, fake.newCalls)
	}

	// Prompt must NOT re-send the full skill header because sess.Primed is still true.
	prompt := app.buildPrompt(sess, profs.Get("dev"), "continue", "", 3, !sess.Primed, "")
	if strings.Contains(prompt, "<prof_instructions>") {
		t.Fatalf("resumed primed thread should not re-send <prof_instructions>")
	}
}

func TestEventQueueLossless20kChunks(t *testing.T) {
	app := &App{}
	q := newEventQueue()
	promptDone := make(chan struct{})

	const totalChunks = 20000
	go func() {
		for i := 0; i < totalChunks; i++ {
			q.push(ai.Event{Kind: ai.EvChunk, ThreadID: "t1", Text: "x"})
		}
		q.push(ai.Event{
			Kind:     ai.EvTool,
			ThreadID: "t1",
			Tool:     &ai.ToolCall{ID: "tc1", Title: "git log", Kind: "execute", Status: "pending"},
		})
		q.push(ai.Event{
			Kind:     ai.EvTool,
			ThreadID: "t1",
			Tool:     &ai.ToolCall{ID: "tc1", Status: "completed", Verdict: "allowed"},
		})
		close(promptDone)
	}()

	body, _, tools, _ := app.collectStreamEvents(context.Background(), "s1", "a1", q, promptDone)
	if len(body) != totalChunks {
		t.Fatalf("expected %d streamed bytes, got %d", totalChunks, len(body))
	}
	if len(tools) != 1 || tools[0].Status != "completed" || tools[0].Verdict != "allowed" {
		t.Fatalf("expected 1 deduplicated tool chip, got %+v", tools)
	}
}

func TestTruncateTextPreservesValidUTF8(t *testing.T) {
	s := "hello →→→ world"
	for max := 1; max < len(s); max++ {
		out := truncateText(s, max)
		if !utf8.ValidString(out) {
			t.Fatalf("invalid UTF-8 at max=%d: %q", max, out)
		}
	}
}

func TestBuildPromptAutoSelectIncludesAllPersonasAndReflectMode(t *testing.T) {
	dataDir := t.TempDir()
	profs, err := store.NewProfStore(dataDir)
	if err != nil {
		t.Fatalf("NewProfStore failed: %v", err)
	}
	app := &App{profs: profs, cwd: t.TempDir()}
	sess := store.Session{ID: "s1", Title: "New Session"}

	autoPrompt := app.buildPrompt(sess, store.Prof{}, "Why did I replay this verse?", "Reflect", 3, true, "")
	if !strings.Contains(autoPrompt, "prof: auto") {
		t.Fatalf("expected prof: auto in header, got:\n%s", autoPrompt)
	}
	if !strings.Contains(autoPrompt, "Persona: Ric") || !strings.Contains(autoPrompt, "Persona: Phil") || !strings.Contains(autoPrompt, "Persona: Dev") {
		t.Fatalf("expected all persona system hints in auto-select priming prompt, got:\n%s", autoPrompt)
	}
	if !strings.Contains(autoPrompt, "Mode: Reflect") {
		t.Fatalf("expected Reflect mode directive, got:\n%s", autoPrompt)
	}
}

func TestEnsureThreadResetsOnAgentSwitchWithDigestSeed(t *testing.T) {
	dataDir := t.TempDir()
	profs, err := store.NewProfStore(dataDir)
	if err != nil {
		t.Fatalf("NewProfStore failed: %v", err)
	}
	app := &App{profs: profs, cwd: t.TempDir()}

	sess := store.Session{
		ID:             "s-switch",
		Title:          "Go Interfaces",
		ProfID:         "dev",
		AgentID:        "agy",
		ConversationID: "agy-thread-99",
		Primed:         true,
		Messages: []store.Message{
			{ID: "u1", Role: "user", Content: "How do interfaces work in Go?"},
			{ID: "a1", Role: "assistant", Content: "Implicit satisfaction."},
		},
	}

	fake := newFakeEngine()
	eng, tid, useOneShot, err := app.ensureThreadForAgent(context.Background(), &sess, fake, "claude")
	if err != nil || useOneShot || eng != fake {
		t.Fatalf("unexpected ensureThreadForAgent result: eng=%v useOneShot=%v err=%v", eng, useOneShot, err)
	}
	if fake.loadCalls != 0 || fake.newCalls != 1 {
		t.Fatalf("expected NewThread on agent switch without LoadThread, got load=%d new=%d", fake.loadCalls, fake.newCalls)
	}
	if tid != "new-thread" || sess.Primed {
		t.Fatalf("expected new unprimed thread, got tid=%q primed=%v", tid, sess.Primed)
	}
	if !strings.Contains(sess.Seed, "agent-switched") || !strings.Contains(sess.Seed, "Implicit satisfaction") {
		t.Fatalf("expected carried digest seed on agent switch, got %q", sess.Seed)
	}
}

func TestHotSwapDefersCloseUntilInFlightTurnFinishes(t *testing.T) {
	app := &App{}
	oldFake := newFakeEngine()
	app.activeEngine = &managedEngine{
		agentID:   "agy",
		agentName: "Antigravity",
		engine:    oldFake,
	}

	me := app.acquireEngine()
	app.swapEngine(store.Agent{ID: "gemini", Name: "Gemini CLI", Command: "gemini", Args: []string{"--acp"}})
	if oldFake.closed {
		t.Fatalf("expected old engine NOT to close while turn is in flight")
	}

	app.releaseEngine(me)
	if !oldFake.closed {
		t.Fatalf("expected old engine to close once in-flight turn finishes")
	}
	_ = app.currentEngine().Close()
}
