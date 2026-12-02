package ai

import (
	"encoding/json"
	"testing"
)

func TestEvaluatePermission(t *testing.T) {
	tests := []struct {
		name      string
		kind      string
		rawInput  string
		title     string
		wantAllow bool
	}{
		{"read allowed", "read", `{"path":"README.md"}`, "Read file", true},
		{"search allowed", "search", `{"query":"git"}`, "Search", true},
		{"delete blocked", "delete", `{"path":"foo.txt"}`, "Delete", false},
		{"edit blocked", "edit", `{"path":"foo.txt"}`, "Edit", false},
		{"write blocked", "write", `{"path":"foo.txt"}`, "Write", false},
		{"execute read-only git log", "execute", `{"command":"git log -n 5"}`, "Run git log", true},
		{"execute read-only help", "execute", `{"command":"git diff -h"}`, "Run help", true},
		{"execute destructive rm", "execute", `{"command":"rm -rf ./tmp"}`, "Clean up", false},
		{"execute destructive Remove-Item", "execute", `{"command":"Remove-Item $lab -Recurse"}`, "Clean up lab", false},
		{"execute destructive git reset hard", "execute", `{"command":"git reset --hard HEAD"}`, "Reset", false},
		{"execute mutating mkdir", "execute", `{"command":"mkdir demo"}`, "Make dir", false},
		{"execute mutating git init", "execute", `{"command":"git init"}`, "Git init", false},
		{"execute mutating redirect", "execute", `{"command":"echo hi > a.txt"}`, "Write file", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			allow, verdict := EvaluatePermission(tc.kind, json.RawMessage(tc.rawInput), tc.title)
			if allow != tc.wantAllow {
				t.Fatalf("EvaluatePermission(%q, %s) = (%v, %q), want allow=%v",
					tc.kind, tc.rawInput, allow, verdict, tc.wantAllow)
			}
		})
	}
}

func TestPickPermissionOption(t *testing.T) {
	opts := []PermOption{
		{OptionID: "opt-allow-always", Kind: "allow_always"},
		{OptionID: "opt-allow-once", Kind: "allow_once"},
		{OptionID: "opt-reject-once", Kind: "reject_once"},
	}
	if got := PickPermissionOption(opts, true); got != "opt-allow-once" {
		t.Fatalf("expected opt-allow-once, got %q", got)
	}
	if got := PickPermissionOption(opts, false); got != "opt-reject-once" {
		t.Fatalf("expected opt-reject-once, got %q", got)
	}
}

func TestParseAgyResultJSONWithLeadingBraceWarning(t *testing.T) {
	raw := "Warning: {config} ignored in sandbox\n" +
		`{"conversation_id":"conv-123","status":"success","response":"Hello!","duration_seconds":1.2,"usage":{"total_tokens":42}}`
	res, err := ParseAgyResultJSON(raw)
	if err != nil {
		t.Fatalf("ParseAgyResultJSON failed: %v", err)
	}
	if res.ConversationID != "conv-123" || res.Response != "Hello!" || res.Usage.TotalTokens != 42 {
		t.Fatalf("unexpected AgyResult: %+v", res)
	}
}
