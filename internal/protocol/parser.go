package protocol

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Meta represents the <!--prof {...}--> header line.
type Meta struct {
	Topic    string   `json:"topic"`
	Relation string   `json:"relation"` // "same", "side", "new"
	Tags     []string `json:"tags"`
	Prof     string   `json:"prof,omitempty"`
}

// ReviewScore represents <!--prof-review {"score":2,"of":3}-->.
type ReviewScore struct {
	Score int `json:"score"`
	Of    int `json:"of"`
}

// ParsedResponse holds the structured parts extracted from an AI reply.
type ParsedResponse struct {
	Meta        *Meta        `json:"meta,omitempty"`
	Corrections []string     `json:"corrections,omitempty"`
	LessonRaw   string       `json:"lessonRaw,omitempty"`
	Review      *ReviewScore `json:"review,omitempty"`
	Body        string       `json:"body"`
}

var (
	metaRe       = regexp.MustCompile(`(?m)^\s*<!--\s*prof\s+(\{.*?\})\s*-->\s*\r?\n?`)
	reviewRe     = regexp.MustCompile(`<!--\s*prof-review\s+(\{.*?\})\s*-->`)
	correctionRe = regexp.MustCompile("(?s)```correction\\s*\\r?\\n(.*?)```\\s*\\r?\\n?")
	lessonRe     = regexp.MustCompile(`(?s)<<<LESSON\s*\r?\n(.*?)\r?\nLESSON>>>`)
)

// Parse extracts [prof-app] protocol markers from a raw AI response and returns the clean markdown body.
func Parse(raw string) ParsedResponse {
	res := ParsedResponse{Body: raw}

	if m := metaRe.FindStringSubmatch(res.Body); len(m) == 2 {
		var meta Meta
		if err := json.Unmarshal([]byte(m[1]), &meta); err == nil {
			res.Meta = &meta
		}
		res.Body = metaRe.ReplaceAllString(res.Body, "")
	}

	if m := correctionRe.FindAllStringSubmatch(res.Body, -1); len(m) > 0 {
		for _, match := range m {
			for _, line := range strings.Split(strings.TrimSpace(match[1]), "\n") {
				line = strings.TrimSpace(line)
				if line != "" {
					res.Corrections = append(res.Corrections, line)
				}
			}
		}
		res.Body = correctionRe.ReplaceAllString(res.Body, "")
	}

	if m := lessonRe.FindStringSubmatch(res.Body); len(m) == 2 {
		res.LessonRaw = strings.TrimSpace(m[1])
		res.Body = lessonRe.ReplaceAllString(res.Body, "")
	}

	if m := reviewRe.FindStringSubmatch(res.Body); len(m) == 2 {
		var rev ReviewScore
		if err := json.Unmarshal([]byte(m[1]), &rev); err == nil {
			res.Review = &rev
		}
		res.Body = reviewRe.ReplaceAllString(res.Body, "")
	}

	res.Body = strings.TrimSpace(res.Body)
	return res
}
