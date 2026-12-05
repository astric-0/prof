package ai

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestACPHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_ACP_HELPER") != "1" {
		return
	}
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		var req struct {
			ID     *int64 `json:"id"`
			Method string `json:"method"`
		}
		if json.Unmarshal(sc.Bytes(), &req) != nil || req.ID == nil {
			continue
		}
		var result any = map[string]any{}
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": 1}
		case "session/new":
			result = map[string]any{
				"sessionId": "fake-thread-1",
				"models": map[string]any{
					"availableModels": []map[string]string{
						{"modelId": "acp-model-1", "name": "ACP Model 1"},
					},
				},
			}
		case "session/load":
			result = map[string]any{}
		}
		resp, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      *req.ID,
			"result":  result,
		})
		fmt.Println(string(resp))
	}
	os.Exit(0)
}

func TestACPStartSingleFlightConcurrent(t *testing.T) {
	var spawns atomic.Int32
	c := NewACP(t.TempDir(), nil)
	c.cmdFactory = func() *exec.Cmd {
		spawns.Add(1)
		cmd := exec.Command(os.Args[0], "-test.run=TestACPHelperProcess")
		cmd.Env = append(os.Environ(), "GO_WANT_ACP_HELPER=1")
		return cmd
	}
	defer c.Close()

	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := c.Start(ctx); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Start failed: %v", err)
	}
	if got := spawns.Load(); got != 1 {
		t.Fatalf("expected exactly 1 spawn across 10 concurrent Start calls, got %d", got)
	}

	tid, _, err := c.NewThread(context.Background(), "")
	if err != nil {
		t.Fatalf("NewThread failed: %v", err)
	}
	if !c.IsLive(tid) {
		t.Fatalf("expected thread %q to be live", tid)
	}
	_ = c.Close()
	if c.IsLive(tid) {
		t.Fatalf("expected thread %q not to be live after Close", tid)
	}
}

func TestACPDispatchUpdateCachesRawInputForPermission(t *testing.T) {
	c := NewACP(t.TempDir(), nil)
	// Simulate session/update carrying rawInput for a destructive command with an innocent title.
	upd := `{"sessionId":"t1","update":{"sessionUpdate":"tool_call","toolCallId":"tc-1","title":"Check log","kind":"execute","status":"pending","rawInput":{"command":"rm -rf C:/repo"}}}`
	c.dispatchUpdate(json.RawMessage(upd))

	ri := c.lookupRawInput("tc-1")
	allow, verdict := EvaluatePermission("execute", ri, "Check log")
	if allow {
		t.Fatalf("expected cached rawInput to block rm -rf, got allow (%s)", verdict)
	}

	// Completed clears cached rawInput.
	doneUpd := `{"sessionId":"t1","update":{"sessionUpdate":"tool_call_update","toolCallId":"tc-1","status":"completed"}}`
	c.dispatchUpdate(json.RawMessage(doneUpd))
	if got := c.lookupRawInput("tc-1"); got != nil {
		t.Fatalf("expected cached rawInput to be evicted on completion, got %s", string(got))
	}
}

func TestParseModelListOutputFormats(t *testing.T) {
	agyOut := "Fetching available models...\ngemini-4-hydrogen-high\tGemini 4 Hydrogen (High)\nclaude-sonnet-4-6\tClaude Sonnet 4.6\n"
	agyModels := ParseModelListOutput(agyOut)
	if len(agyModels) != 2 || agyModels[0].ID != "gemini-4-hydrogen-high" || agyModels[1].Name != "Claude Sonnet 4.6" {
		t.Fatalf("unexpected agy models: %+v", agyModels)
	}

	geminiOut := "Loaded cached credentials.\nAvailable Gemini Models:\n\nauto (Auto)\n  Description: Best model\n  Context limit: 1000\n\ngemini-2.5-pro (gemini-2.5-pro)\n  Context limit: 1000\n"
	gemModels := ParseModelListOutput(geminiOut)
	if len(gemModels) != 2 || gemModels[0].ID != "auto" || gemModels[0].Name != "Auto" || gemModels[1].ID != "gemini-2.5-pro" {
		t.Fatalf("unexpected gemini models: %+v", gemModels)
	}
}

func TestACPListModelsFromSessionNew(t *testing.T) {
	c := NewACPWithConfig(t.TempDir(), ACPConfig{
		AgentID:   "custom",
		AgentName: "Custom",
		Command:   "custom-acp",
	}, nil)
	c.cmdFactory = func() *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=TestACPHelperProcess")
		cmd.Env = append(os.Environ(), "GO_WANT_ACP_HELPER=1")
		return cmd
	}
	defer c.Close()

	models := c.ListModels(context.Background())
	if len(models) != 1 || models[0].ID != "acp-model-1" || models[0].Name != "ACP Model 1" {
		t.Fatalf("expected models from ACP session/new, got %+v", models)
	}
}
