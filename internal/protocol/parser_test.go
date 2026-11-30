package protocol

import (
	"testing"
)

func TestParseProtocolMarkers(t *testing.T) {
	raw := `<!--prof {"topic":"Git Diff","relation":"side","tags":["git","cli"]}-->
` + "```correction\n~~lessions~~ -> lessons - one s\n```\n" + `
## In one breath
` + "`git diff`" + ` shows changes between snapshots.

<<<LESSON
---
title: Git Diff
tags: [git]
created: 2026-11-30
summary: Compare snapshots
---
# Git Diff
LESSON>>>

<!--prof-review {"score":3,"of":3}-->`

	parsed := Parse(raw)
	if parsed.Meta == nil || parsed.Meta.Topic != "Git Diff" || parsed.Meta.Relation != "side" {
		t.Fatalf("unexpected meta: %+v", parsed.Meta)
	}
	if len(parsed.Corrections) != 1 || parsed.Corrections[0] != "~~lessions~~ -> lessons - one s" {
		t.Fatalf("unexpected corrections: %+v", parsed.Corrections)
	}
	if parsed.LessonRaw == "" {
		t.Fatalf("expected lessonRaw to be extracted")
	}
	if parsed.Review == nil || parsed.Review.Score != 3 || parsed.Review.Of != 3 {
		t.Fatalf("unexpected review: %+v", parsed.Review)
	}
	if parsed.Body == "" {
		t.Fatalf("expected non-empty body")
	}
}
