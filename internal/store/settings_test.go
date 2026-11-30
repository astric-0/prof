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
}
