package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDetectWordBoundaries(t *testing.T) {
	st, err := NewProfStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewProfStore failed: %v", err)
	}

	// "good" must NOT match keyword "go" -> should not misroute moral question to Dev when Phil matches.
	if p := st.Detect("Is it good to lie in Kant's ethics?"); p.ID != "phil" {
		t.Fatalf("expected phil for ethics question containing 'good', got %q", p.ID)
	}
	if p := st.Detect("Let's learn Go interfaces and goroutines"); p.ID != "dev" {
		t.Fatalf("expected dev for Go question, got %q", p.ID)
	}
	if p := st.Detect("Break down these song lyrics line by line and explain the metaphor"); p.ID != "ric" {
		t.Fatalf("expected ric for lyrics question, got %q", p.ID)
	}
	if _, score := st.DetectWithScore("Hello there, just thinking out loud"); score != 0 {
		t.Fatalf("expected score 0 for unmatched prompt, got %d", score)
	}
	// Purely non-matching phrase containing "ago" / "Google" / "category" should match 0 for Dev (default fallback is first prof).
	if p := st.Detect("Long ago, Google had a moral dilemma about virtue"); p.ID != "phil" {
		t.Fatalf("expected phil (dilemma/moral/virtue), got %q", p.ID)
	}
}

func TestProfStoreMergesMissingDefaultsWithoutOverwritingCustom(t *testing.T) {
	dir := t.TempDir()
	legacy := `[
  {
    "id": "dev",
    "name": "Dev",
    "title": "Custom Dev Title",
    "accent": "#111111",
    "description": "Custom desc",
    "keywords": ["git"],
    "systemHint": "Custom hint"
  }
]`
	if err := os.WriteFile(filepath.Join(dir, "profs.json"), []byte(legacy), 0o600); err != nil {
		t.Fatalf("seed legacy profs.json failed: %v", err)
	}

	st, err := NewProfStore(dir)
	if err != nil {
		t.Fatalf("NewProfStore failed: %v", err)
	}
	if !st.Has("dev") || !st.Has("phil") || !st.Has("ric") {
		t.Fatalf("expected dev, phil, and ric after merge, got %+v", st.List())
	}
	if got := st.Get("dev"); got.Title != "Custom Dev Title" || got.Accent != "#111111" {
		t.Fatalf("expected custom dev entry preserved, got %+v", got)
	}
}

func TestWriteAtomicAndSplitSessions(t *testing.T) {
	dir := t.TempDir()
	st, err := NewSessionStore(dir)
	if err != nil {
		t.Fatalf("NewSessionStore failed: %v", err)
	}

	s1, err := st.Create("Git Diff", "dev", []string{"git"})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	s1.Messages = append(s1.Messages, Message{ID: "u1", Role: "user", Content: "hi"})
	if err := st.Upsert(s1); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}

	// Verify split files exist.
	if _, err := os.Stat(filepath.Join(dir, "sessions", "index.json")); err != nil {
		t.Fatalf("missing sessions/index.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sessions", s1.ID+".json")); err != nil {
		t.Fatalf("missing session file: %v", err)
	}

	// Verify Get returns a deep copy.
	got, ok := st.Get(s1.ID)
	if !ok {
		t.Fatalf("Get failed")
	}
	got.Messages[0].Content = "mutated"
	got2, _ := st.Get(s1.ID)
	if got2.Messages[0].Content != "hi" {
		t.Fatalf("Get did not return isolated copy: %+v", got2.Messages)
	}

	// Reload from disk.
	st2, err := NewSessionStore(dir)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	reloaded, ok := st2.Get(s1.ID)
	if !ok || len(reloaded.Messages) != 1 || reloaded.Messages[0].Content != "hi" {
		t.Fatalf("unexpected reloaded session: %+v", reloaded)
	}
}

func TestLessonSlugGuardAndReviewLadder(t *testing.T) {
	lessonsDir := filepath.Join(t.TempDir(), "lessons")
	dataDir := filepath.Join(t.TempDir(), "data")
	ls, err := NewLessonStore(lessonsDir, dataDir)
	if err != nil {
		t.Fatalf("NewLessonStore failed: %v", err)
	}
	fixedNow := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ls.nowFn = func() time.Time { return fixedNow }

	// Slug traversal guard.
	for _, bad := range []string{"", ".", "..", `..\secret`, "../secret", `a\b`, "a/b"} {
		if _, err := ls.Read(bad); err == nil {
			t.Fatalf("expected error for invalid slug %q", bad)
		}
	}

	// Save two separate lessons with the same title -> must NOT overwrite.
	note1 := "---\ntitle: Git Diff\ntags: [git]\ncreated: 2026-12-01\nsummary: First note\n---\n# Git Diff\nFirst"
	note2 := "---\ntitle: Git Diff\ntags: [git]\ncreated: 2026-12-01\nsummary: Second note\n---\n# Git Diff\nSecond"

	l1, err := ls.SaveForSession(note1, "")
	if err != nil {
		t.Fatalf("SaveForSession 1 failed: %v", err)
	}
	if l1.Slug != "git-diff" || l1.NextReview != "2026-12-02" {
		t.Fatalf("unexpected l1: %+v", l1)
	}

	l2, err := ls.SaveForSession(note2, "")
	if err != nil {
		t.Fatalf("SaveForSession 2 failed: %v", err)
	}
	if l2.Slug != "git-diff-2" {
		t.Fatalf("expected unique slug git-diff-2, got %q", l2.Slug)
	}

	// Owned session re-save updates the same file.
	note1Updated := strings.ReplaceAll(note1, "First", "Updated")
	l1b, err := ls.SaveForSession(note1Updated, l1.Slug)
	if err != nil || l1b.Slug != l1.Slug {
		t.Fatalf("owned re-save failed: %+v %v", l1b, err)
	}
	content1, err := ls.Read(l1.Slug)
	if err != nil || !strings.Contains(content1, "Updated") {
		t.Fatalf("expected updated content, got %q (%v)", content1, err)
	}

	// Review ladder: easy jumps +2 -> ladder[2] = 7 days.
	rev, err := ls.Grade(l1.Slug, "easy", 3, 3, "rev-1")
	if err != nil {
		t.Fatalf("Grade easy failed: %v", err)
	}
	if rev.Step != 2 || rev.Next != "2026-12-08" {
		t.Fatalf("unexpected easy review: %+v", rev)
	}

	// Override from the same review session replaces instead of stacking (+1 from step 0, not +1 from step 2).
	rev, err = ls.Grade(l1.Slug, "good", 3, 3, "rev-1")
	if err != nil {
		t.Fatalf("Grade override failed: %v", err)
	}
	if rev.Step != 1 || rev.Next != "2026-12-04" || len(rev.History) != 1 {
		t.Fatalf("expected idempotent override to step 1 with 1 history entry, got: %+v", rev)
	}

	// Again from a different review session resets to step 0 -> +1 day.
	rev, err = ls.Grade(l1.Slug, "again", 0, 3, "rev-2")
	if err != nil {
		t.Fatalf("Grade again failed: %v", err)
	}
	if rev.Step != 0 || rev.Next != "2026-12-02" {
		t.Fatalf("unexpected again review: %+v", rev)
	}

	// Verify INDEX.md carries Next review dates.
	idxBytes, err := os.ReadFile(filepath.Join(lessonsDir, "INDEX.md"))
	if err != nil {
		t.Fatalf("read INDEX.md failed: %v", err)
	}
	if !strings.Contains(string(idxBytes), "2026-12-02") {
		t.Fatalf("expected Next review date in INDEX.md, got:\n%s", string(idxBytes))
	}
}
