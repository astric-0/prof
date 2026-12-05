package store

import (
	"testing"
)

func TestSettingsStoreRoundTripAndClamp(t *testing.T) {
	dir := t.TempDir()
	st, err := NewSettingsStore(dir)
	if err != nil {
		t.Fatalf("NewSettingsStore failed: %v", err)
	}
	def := st.Get()
	if def.Theme != "dark" || !def.GhostMode || def.DockSide != "right" || def.ReplyLength != 3 {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	next := def
	next.Theme = "black"
	next.GhostOpacity = 1.0 // allowed up to 100%
	next.ActiveOpacity = 1.5 // should clamp to 1.0
	next.ReplyLength = 9     // should clamp to 5
	next.Model = "claude-sonnet-4-6"
	if err := st.Save(next); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := NewSettingsStore(dir)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	got := reloaded.Get()
	if got.Theme != "black" || got.GhostOpacity != 1.0 || got.ActiveOpacity != 1.0 || got.ReplyLength != 5 || got.Model != "claude-sonnet-4-6" {
		t.Fatalf("unexpected reloaded settings: %+v", got)
	}
	if got.Agent != "agy" || got.AgentModels["agy"] != "claude-sonnet-4-6" {
		t.Fatalf("expected agent=agy and AgentModels[agy]=claude-sonnet-4-6, got agent=%q map=%+v", got.Agent, got.AgentModels)
	}

	// Switch agent to gemini and verify agy's model stays remembered.
	got.Agent = "gemini"
	got.Model = "gemini-2.5-pro"
	if err := st.Save(got); err != nil {
		t.Fatalf("Save gemini failed: %v", err)
	}
	reloaded2, err := NewSettingsStore(dir)
	if err != nil {
		t.Fatalf("reload2 failed: %v", err)
	}
	got2 := reloaded2.Get()
	if got2.Agent != "gemini" || got2.AgentModels["gemini"] != "gemini-2.5-pro" || got2.AgentModels["agy"] != "claude-sonnet-4-6" {
		t.Fatalf("unexpected per-agent models: %+v", got2.AgentModels)
	}
}

func TestAgentStoreSeedsAndReloadsCustomACP(t *testing.T) {
	dir := t.TempDir()
	as, err := NewAgentStore(dir)
	if err != nil {
		t.Fatalf("NewAgentStore failed: %v", err)
	}
	for _, id := range []string{"agy", "claude", "copilot", "gemini"} {
		if _, ok := as.Get(id); !ok {
			t.Fatalf("expected seeded agent %q", id)
		}
	}

	// Append a custom ACP agent to agents.json and verify Reload picks it up.
	custom := append(as.List(), Agent{
		ID:      "custom-acp",
		Name:    "Custom ACP",
		Command: "my-acp-cli",
		Args:    []string{"--acp"},
	})
	as.agents = custom
	if err := as.saveLocked(); err != nil {
		t.Fatalf("saveLocked failed: %v", err)
	}
	if err := as.Reload(); err != nil {
		t.Fatalf("Reload failed: %v", err)
	}
	got, ok := as.Get("custom-acp")
	if !ok || got.Command != "my-acp-cli" {
		t.Fatalf("expected reloaded custom agent, got ok=%v agent=%+v", ok, got)
	}
}
