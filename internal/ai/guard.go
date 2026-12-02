package ai

import (
	"encoding/json"
	"regexp"
	"strings"
)

// PermOption mirrors an ACP permission option returned in session/request_permission.
type PermOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name,omitempty"`
	Kind     string `json:"kind"` // "allow_once" | "allow_always" | "reject_once" | "reject_always"
}

var (
	destructivePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(rm|del|erase|rmdir|rd|remove-item|format|diskpart)\b`),
		regexp.MustCompile(`(?i)\bgit\s+(push|clean)\b`),
		regexp.MustCompile(`(?i)\bgit\s+reset\s+--hard\b`),
		regexp.MustCompile(`(?i)(--force\b|\s-rf\b|\s-fr\b)`),
		regexp.MustCompile(`(?i)\b(drop|truncate)\s+(table|database|schema)\b`),
		regexp.MustCompile(`(?i)\bdelete\s+from\b`),
		regexp.MustCompile(`(?i)\breg\s+delete\b`),
	}

	mutatingPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(mkdir|md|new-item|set-content|add-content|out-file|touch|copy-item|move-item|rename-item|cp|mv)\b`),
		regexp.MustCompile(`(?i)\bgit\s+(init|commit|checkout|switch|add|merge|rebase|cherry-pick|tag|branch\s+-[dDmM])\b`),
		regexp.MustCompile(`(?i)\b(npm\s+(i|install|uninstall)|pnpm\s+(add|install|remove)|pip\s+install|go\s+install)\b`),
		regexp.MustCompile(`(^|[^>])>{1,2}[^>]*`),
	}
)

// extractCommandText pulls any command or path fields from rawInput JSON for inspection.
func extractCommandText(rawInput json.RawMessage, title string) string {
	var fields map[string]any
	parts := []string{title}
	if len(rawInput) > 0 && json.Unmarshal(rawInput, &fields) == nil {
		for _, k := range []string{"command", "cmd", "script", "input", "args"} {
			if v, ok := fields[k]; ok {
				switch val := v.(type) {
				case string:
					parts = append(parts, val)
				case []any:
					for _, item := range val {
						if s, ok := item.(string); ok {
							parts = append(parts, s)
						}
					}
				}
			}
		}
	} else if len(rawInput) > 0 {
		parts = append(parts, string(rawInput))
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

// EvaluatePermission enforces Prof's read-only / no-demo safety policy in Go.
func EvaluatePermission(kind string, rawInput json.RawMessage, title string) (allow bool, verdict string) {
	k := strings.ToLower(strings.TrimSpace(kind))
	switch k {
	case "read", "search", "fetch", "think", "list":
		return true, "allowed"
	case "delete":
		return false, "blocked: destructive"
	case "edit", "write", "move", "create":
		return false, "blocked: no-demo policy (offer a lab)"
	case "execute", "bash", "shell", "terminal":
		cmdText := extractCommandText(rawInput, title)
		for _, re := range destructivePatterns {
			if re.MatchString(cmdText) {
				return false, "blocked: destructive"
			}
		}
		for _, re := range mutatingPatterns {
			if re.MatchString(cmdText) {
				return false, "blocked: no-demo policy (offer a lab)"
			}
		}
		return true, "allowed"
	default:
		cmdText := extractCommandText(rawInput, title)
		for _, re := range destructivePatterns {
			if re.MatchString(cmdText) {
				return false, "blocked: destructive"
			}
		}
		for _, re := range mutatingPatterns {
			if re.MatchString(cmdText) {
				return false, "blocked: no-demo policy (offer a lab)"
			}
		}
		return true, "allowed"
	}
}

// PickPermissionOption picks allow_once / reject_once (or substring fallback) from options.
func PickPermissionOption(options []PermOption, allow bool) string {
	preferred := "reject_once"
	fallbackSub := "reject"
	if allow {
		preferred = "allow_once"
		fallbackSub = "allow"
	}
	for _, opt := range options {
		if strings.EqualFold(opt.Kind, preferred) {
			return opt.OptionID
		}
	}
	for _, opt := range options {
		if strings.Contains(strings.ToLower(opt.Kind), fallbackSub) ||
			strings.Contains(strings.ToLower(opt.OptionID), fallbackSub) {
			return opt.OptionID
		}
	}
	if len(options) > 0 {
		return options[0].OptionID
	}
	return ""
}
