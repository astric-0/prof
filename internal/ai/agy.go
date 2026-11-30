package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

// AgyResult represents the JSON payload returned by `agy --output-format json`.
type AgyResult struct {
	ConversationID  string  `json:"conversation_id"`
	Status          string  `json:"status"`
	Response        string  `json:"response"`
	DurationSeconds float64 `json:"duration_seconds"`
	Usage           struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
		TotalTokens  int `json:"total_tokens"`
	} `json:"usage"`
}

// ModelInfo describes an available model returned by `agy models`.
type ModelInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AskAgy invokes the local `agy` CLI with the prompt supplied over stdin and parses its JSON output.
func AskAgy(ctx context.Context, prompt string, conversationID string, model string, effort string) (AgyResult, error) {
	args := []string{"--output-format", "json"}
	if conversationID != "" {
		args = append(args, "--conversation", conversationID)
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}

	cmd := exec.CommandContext(ctx, "agy", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = strings.NewReader(prompt)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.Canceled {
			return AgyResult{}, context.Canceled
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		return AgyResult{}, fmt.Errorf("agy failed: %w (%s)", err, msg)
	}

	raw := stdout.String()
	idx := strings.Index(raw, "{")
	if idx < 0 {
		return AgyResult{}, fmt.Errorf("unexpected agy output (no JSON object): %s", strings.TrimSpace(raw))
	}

	var res AgyResult
	if err := json.Unmarshal([]byte(raw[idx:]), &res); err != nil {
		return AgyResult{}, fmt.Errorf("failed to parse agy JSON: %w", err)
	}
	return res, nil
}

// ListModels queries `agy models` and falls back to built-in presets if unavailable.
func ListModels(ctx context.Context) []ModelInfo {
	cmd := exec.CommandContext(ctx, "agy", "models")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	var stdout bytes.Buffer
	cmd.Stdout = &stdout

	if err := cmd.Run(); err == nil {
		var models []ModelInfo
		for _, line := range strings.Split(stdout.String(), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "Fetching") {
				continue
			}
			parts := strings.SplitN(line, "\t", 2)
			if len(parts) == 2 {
				models = append(models, ModelInfo{
					ID:   strings.TrimSpace(parts[0]),
					Name: strings.TrimSpace(parts[1]),
				})
			}
		}
		if len(models) > 0 {
			return models
		}
	}

	return []ModelInfo{
		{ID: "gemini-4-hydrogen-high", Name: "Gemini 4 Hydrogen (High)"},
		{ID: "gemini-4-hydrogen-medium", Name: "Gemini 4 Hydrogen (Medium)"},
		{ID: "gemini-3.8-flash-high", Name: "Gemini 3.8 Flash (High)"},
		{ID: "claude-sonnet-4-6", Name: "Claude Sonnet 4.6 (Thinking)"},
		{ID: "claude-opus-4-6-thinking", Name: "Claude Opus 4.6 (Thinking)"},
	}
}
