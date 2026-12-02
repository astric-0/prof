package protocol

import (
	"reflect"
	"testing"
)

func TestParseProtocolTable(t *testing.T) {
	tests := []struct {
		name            string
		raw             string
		wantTopic       string
		wantRelation    string
		wantProf        string
		wantCorrections []string
		wantHasLesson   bool
		wantReview      *ReviewScore
		wantBody        string
	}{
		{
			name:      "no meta",
			raw:       "## In one breath\nPlain answer.",
			wantBody:  "## In one breath\nPlain answer.",
		},
		{
			name:      "malformed meta JSON",
			raw:       "<!--prof {not valid json}-->\nBody stays.",
			wantBody:  "Body stays.",
		},
		{
			name:         "CRLF everywhere",
			raw:          "<!--prof {\"topic\":\"Git Diff\",\"relation\":\"side\",\"tags\":[\"git\"],\"prof\":\"dev\"}-->\r\n```correction\r\n~~a~~ -> b\r\n```\r\nHello\r\nworld",
			wantTopic:    "Git Diff",
			wantRelation: "side",
			wantProf:     "dev",
			wantCorrections: []string{"~~a~~ -> b"},
			wantBody:     "Hello\r\nworld",
		},
		{
			name:         "meta not on line 1",
			raw:          "\nSure, here is the answer:\n<!--prof {\"topic\":\"Stoicism\",\"relation\":\"same\",\"tags\":[\"ethics\"],\"prof\":\"phil\"}-->\nVirtue is the sole good.",
			wantTopic:    "Stoicism",
			wantRelation: "same",
			wantProf:     "phil",
			wantBody:     "Sure, here is the answer:\nVirtue is the sole good.",
		},
		{
			name:            "two correction blocks",
			raw:             "```correction\n~~one~~ -> 1\n```\nBody\n```correction\n~~two~~ -> 2\n```",
			wantCorrections: []string{"~~one~~ -> 1", "~~two~~ -> 2"},
			wantBody:        "Body",
		},
		{
			name:     "unterminated correction fence left untouched",
			raw:      "```correction\n~~oops~~ -> no closing fence",
			wantBody: "```correction\n~~oops~~ -> no closing fence",
		},
		{
			name:          "lesson without front matter",
			raw:           "Saved it.\n<<<LESSON\n# Quick Note\nBody of lesson\nLESSON>>>",
			wantHasLesson: true,
			wantBody:      "Saved it.",
		},
		{
			name:          "lesson plus review in one reply",
			raw:           "<<<LESSON\n---\ntitle: Test\n---\n# Test\nLESSON>>>\nGreat job!\n<!--prof-review {\"score\":2,\"of\":3}-->",
			wantHasLesson: true,
			wantReview:    &ReviewScore{Score: 2, Of: 3},
			wantBody:      "Great job!",
		},
		{
			name:          "empty body with only a lesson",
			raw:           "<!--prof {\"topic\":\"Only Lesson\",\"relation\":\"same\",\"tags\":[\"go\"]}-->\n<<<LESSON\n---\ntitle: Only Lesson\n---\n# Only Lesson\nLESSON>>>",
			wantTopic:     "Only Lesson",
			wantRelation:  "same",
			wantHasLesson: true,
			wantBody:      "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Parse(tc.raw)
			if tc.wantTopic != "" {
				if got.Meta == nil || got.Meta.Topic != tc.wantTopic || got.Meta.Relation != tc.wantRelation || got.Meta.Prof != tc.wantProf {
					t.Fatalf("meta mismatch: got %+v, want topic=%q relation=%q prof=%q", got.Meta, tc.wantTopic, tc.wantRelation, tc.wantProf)
				}
			} else if got.Meta != nil {
				t.Fatalf("expected nil meta, got %+v", got.Meta)
			}

			if !reflect.DeepEqual(got.Corrections, tc.wantCorrections) {
				t.Fatalf("corrections mismatch: got %+v, want %+v", got.Corrections, tc.wantCorrections)
			}
			if (got.LessonRaw != "") != tc.wantHasLesson {
				t.Fatalf("lesson presence mismatch: got %q, want %v", got.LessonRaw, tc.wantHasLesson)
			}
			if !reflect.DeepEqual(got.Review, tc.wantReview) {
				t.Fatalf("review mismatch: got %+v, want %+v", got.Review, tc.wantReview)
			}
			if got.Body != tc.wantBody {
				t.Fatalf("body mismatch:\ngot:  %q\nwant: %q", got.Body, tc.wantBody)
			}
		})
	}
}
