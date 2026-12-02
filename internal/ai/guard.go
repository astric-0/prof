package ai

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// PermOption mirrors an ACP permission option returned in session/request_permission.
type PermOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name,omitempty"`
	Kind     string `json:"kind"` // "allow_once" | "allow_always" | "reject_once" | "reject_always"
}

func setOf(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		m[strings.ToLower(s)] = true
	}
	return m
}

var (
	readKinds = setOf("read", "search", "fetch", "think", "switch_mode")

	safeVerbs = setOf(
		"get-childitem", "gci", "ls", "dir", "tree",
		"get-content", "gc", "cat", "type", "more",
		"get-item", "gi", "get-itemproperty", "gp", "get-location", "gl", "pwd",
		"cd", "set-location", "sl", "chdir", "push-location", "pushd", "pop-location", "popd",
		"select-string", "sls", "findstr",
		"where-object", "where", "?", "foreach-object", "%",
		"select-object", "select", "sort-object", "measure-object", "measure",
		"group-object", "compare-object",
		"format-table", "ft", "format-list", "fl", "format-wide", "fw",
		"out-string", "out-host", "write-output", "write", "echo", "write-host",
		"get-command", "gcm", "get-help", "help", "man", "get-member", "gm",
		"get-process", "gps", "get-service", "gsv", "get-date",
		"test-path", "resolve-path", "split-path", "join-path",
		"convertto-json", "convertfrom-json", "get-filehash",
		"whoami", "hostname",
	)

	safeSubcommands = map[string]map[string]bool{
		"go":     setOf("version", "doc", "help"),
		"npm":    setOf("ls", "list", "view", "info", "outdated", "help", "-v", "--version"),
		"pip":    setOf("list", "show", "freeze", "--version"),
		"dotnet": setOf("--info", "--version", "--list-sdks", "--list-runtimes"),
	}
	versionOnly  = setOf("node", "python", "py", "python3", "java", "cargo", "rustc", "docker", "kubectl", "az", "code", "agy")
	versionFlags = setOf("--version", "-v", "-version", "version", "--help", "-h")

	gitReadOnly = setOf("status", "log", "diff", "show", "blame", "shortlog", "describe",
		"rev-parse", "rev-list", "ls-files", "ls-tree", "ls-remote", "cat-file", "grep",
		"help", "version", "show-ref", "for-each-ref", "merge-base", "name-rev", "count-objects")
	gitBadFlag = regexp.MustCompile(`^(--output|--ext-diff|-O|--open-files-in-pager|--upload-pack|--receive-pack)`)

	ghAreas   = setOf("pr", "issue", "repo", "run", "release", "workflow")
	ghActions = setOf("view", "list", "status", "diff", "checks")

	methodCall   = regexp.MustCompile(`[\w\])]\.[A-Za-z_]\w*\s*\(`)
	staticCall   = regexp.MustCompile(`\]\s*::`)
	assignPrefix = regexp.MustCompile(`^\$[\w:]+\s*[-+*/]?=\s*`)
)

// commandFrom extracts the command/script/cmd/input string from rawInput JSON only (never title).
func commandFrom(rawInput json.RawMessage) string {
	if len(rawInput) == 0 || string(rawInput) == "null" {
		return ""
	}
	var fields map[string]any
	if json.Unmarshal(rawInput, &fields) == nil {
		var parts []string
		for _, k := range []string{"command", "cmd", "script", "input"} {
			if v, ok := fields[k]; ok {
				switch val := v.(type) {
				case string:
					if strings.TrimSpace(val) != "" {
						parts = append(parts, val)
					}
				case []any:
					for _, item := range val {
						if s, ok := item.(string); ok && s != "" {
							parts = append(parts, s)
						}
					}
				}
			}
		}
		if args, ok := fields["args"].([]any); ok && len(parts) > 0 {
			for _, item := range args {
				if s, ok := item.(string); ok && s != "" {
					parts = append(parts, s)
				}
			}
		}
		return strings.TrimSpace(strings.Join(parts, " "))
	}
	var s string
	if json.Unmarshal(rawInput, &s) == nil {
		return strings.TrimSpace(s)
	}
	return ""
}

// CheckCommand allows only commands that are provably read-only and fails closed on everything else.
func CheckCommand(line string) (bool, string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return false, "blocked: no command visible"
	}
	if methodCall.MatchString(line) || staticCall.MatchString(line) {
		return false, "blocked: method/.NET calls can change state (offer a lab)"
	}
	segs, redirect, unsafe := splitSegments(line)
	if unsafe != "" {
		return false, "blocked: " + unsafe
	}
	if redirect {
		return false, "blocked: writes a file via redirection (offer a lab)"
	}
	for _, s := range segs {
		if ok, why := segmentAllowed(s); !ok {
			return false, why
		}
	}
	return true, "allowed: read-only"
}

// splitSegments breaks a line into simple commands, ignoring separators inside quotes.
func splitSegments(line string) (segs []string, redirect bool, unsafe string) {
	r := []rune(line)
	var cur strings.Builder
	var quote rune
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			segs = append(segs, s)
		}
		cur.Reset()
	}
	for i := 0; i < len(r); i++ {
		ch := r[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			} else if quote == '"' && ch == '$' && i+1 < len(r) && r[i+1] == '(' {
				unsafe = `"$( … )" runs a command inside a string`
			}
			cur.WriteRune(ch)
			continue
		}
		switch ch {
		case '\'', '"':
			quote = ch
			cur.WriteRune(ch)
		case '`':
			if i+1 < len(r) && (r[i+1] == '\n' || r[i+1] == '\r') {
				i++ // PowerShell line continuation
				continue
			}
			flush()
		case ';', '|', '&', '\n', '\r', '(', ')', '{', '}':
			flush()
		case '>':
			if end, ok := benignRedirectEnd(r, i); ok {
				i = end
			} else {
				redirect = true
			}
		default:
			cur.WriteRune(ch)
		}
	}
	flush()
	return segs, redirect, unsafe
}

// benignRedirectEnd recognises 2>&1, *>&1, >$null, > nul, >/dev/null and returns the last consumed rune index.
func benignRedirectEnd(r []rune, i int) (int, bool) {
	j := i + 1
	if j < len(r) && r[j] == '>' {
		j++
	}
	if j < len(r) && r[j] == '&' {
		k := j + 1
		for k < len(r) && r[k] >= '0' && r[k] <= '9' {
			k++
		}
		if k > j+1 {
			return k - 1, true
		}
		return i, false
	}
	for j < len(r) && r[j] == ' ' {
		j++
	}
	rest := strings.ToLower(string(r[j:]))
	for _, sink := range []string{"$null", "nul", "/dev/null"} {
		if strings.HasPrefix(rest, sink) {
			end := j + len(sink)
			if end == len(r) || strings.ContainsRune(" ;|&)\r\n", r[end]) {
				return end - 1, true
			}
		}
	}
	return i, false
}

func segmentAllowed(seg string) (bool, string) {
	seg = assignPrefix.ReplaceAllString(seg, "")
	f := strings.Fields(seg)
	if len(f) == 0 {
		return true, ""
	}
	first, args := f[0], f[1:]
	switch {
	case strings.HasPrefix(first, "$"): // expression: $_.Length -gt 5
		return true, ""
	case len(first) > 1 && first[0] == '.' && isLetter(first[1]): // (Get-Item x).Length
		return true, ""
	case first[0] >= '0' && first[0] <= '9': // 1..10, 42
		return true, ""
	}
	bare := strings.Trim(first, `"'`)
	if strings.ContainsAny(bare, `\/`) {
		return false, fmt.Sprintf("blocked: runs a program by path (%s)", bare)
	}
	verb := strings.TrimSuffix(strings.ToLower(bare), ".exe")

	if verb == "foreach-object" || verb == "%" {
		if len(args) > 0 { // `gci | % Delete` invokes a method on every item
			return false, "blocked: ForEach-Object member form can call methods"
		}
		return true, ""
	}
	if safeVerbs[verb] {
		return true, ""
	}
	if verb == "git" {
		return gitAllowed(args)
	}
	if verb == "gh" {
		return ghAllowed(args)
	}
	if subs, ok := safeSubcommands[verb]; ok && len(args) > 0 && subs[strings.ToLower(args[0])] {
		return true, ""
	}
	if versionOnly[verb] && len(args) == 1 && versionFlags[strings.ToLower(args[0])] {
		return true, ""
	}
	return false, fmt.Sprintf("blocked: %q is not on the read-only list (offer a lab)", verb)
}

func isLetter(b byte) bool { return (b|0x20) >= 'a' && (b|0x20) <= 'z' }

func gitAllowed(args []string) (bool, string) {
	i := 0
	for i < len(args) && strings.HasPrefix(args[i], "-") {
		a := args[i] // case-sensitive on purpose: -C (dir) vs -c (config)
		switch {
		case a == "-c" || strings.HasPrefix(a, "--config-env") || strings.HasPrefix(a, "--exec-path"):
			return false, "blocked: git -c / --config-env can run arbitrary programs"
		case a == "--version" || a == "--help" || a == "-h":
			return true, ""
		case a == "-C" || a == "--git-dir" || a == "--work-tree" || a == "--namespace":
			i += 2
		default:
			i++
		}
	}
	if i >= len(args) {
		return true, ""
	}
	sub, rest := args[i], args[i+1:]
	for _, a := range rest {
		if gitBadFlag.MatchString(a) {
			return false, "blocked: git flag writes a file or runs a program"
		}
	}
	if gitReadOnly[sub] || gitConditional(sub, rest) {
		return true, ""
	}
	return false, fmt.Sprintf("blocked: git %s changes state (offer a lab)", sub)
}

func gitConditional(sub string, rest []string) bool {
	first := ""
	if len(rest) > 0 {
		first = rest[0]
	}
	switch sub {
	case "branch", "tag":
		listing := false
		for _, a := range rest {
			switch {
			case a == "-l" || a == "--list" || a == "--show-current":
				listing = true
			case sub == "branch" && (a == "-a" || a == "--all" || a == "-r" || a == "--remotes" ||
				a == "-v" || a == "-vv" || a == "--verbose"):
			case strings.HasPrefix(a, "--sort=") || strings.HasPrefix(a, "--format=") ||
				strings.HasPrefix(a, "--contains") || strings.HasPrefix(a, "--merged") ||
				strings.HasPrefix(a, "--no-merged") || strings.HasPrefix(a, "--points-at"):
			case strings.HasPrefix(a, "-"):
				return false // -d -D -m -M -c -C -f -u -a(tag) -s ...
			default:
				if !listing {
					return false // positional without --list creates a ref
				}
			}
		}
		return true
	case "remote":
		return first == "" || first == "-v" || first == "--verbose" || first == "show" || first == "get-url"
	case "config":
		for _, a := range rest {
			if a == "--add" || a == "--unset" || a == "--unset-all" || a == "--replace-all" ||
				a == "-e" || a == "--edit" || strings.HasPrefix(a, "--remove-section") || strings.HasPrefix(a, "--rename-section") {
				return false
			}
		}
		for _, a := range rest {
			if a == "--get" || a == "--get-all" || a == "--get-regexp" || a == "-l" || a == "--list" {
				return true
			}
		}
		return false
	case "stash":
		return first == "list" || first == "show"
	case "reflog":
		return first == "" || first == "show" || strings.HasPrefix(first, "-")
	case "worktree":
		return first == "list"
	case "submodule":
		return first == "" || first == "status"
	}
	return false
}

func ghAllowed(args []string) (bool, string) {
	if len(args) == 1 && (args[0] == "--version" || args[0] == "--help") {
		return true, ""
	}
	if len(args) >= 2 && ghAreas[args[0]] && ghActions[args[1]] {
		return true, ""
	}
	return false, "blocked: gh can change remote state; only <area> view/list/status/diff/checks"
}

// EvaluatePermission enforces Prof's read-only allowlist policy in Go without trusting title text.
func EvaluatePermission(kind string, rawInput json.RawMessage, _ string) (allow bool, verdict string) {
	k := strings.ToLower(strings.TrimSpace(kind))
	cmd := commandFrom(rawInput)
	switch {
	case k == "delete":
		return false, "blocked: deleting is never allowed"
	case cmd != "":
		return CheckCommand(cmd)
	case readKinds[k]:
		return true, "allowed: read"
	case k == "execute" || k == "bash" || k == "shell" || k == "terminal":
		return false, "blocked: can't see the command"
	default:
		return false, "blocked: no-demo policy (offer a lab)"
	}
}

// PickPermissionOption returns "" when no safe option exists so the caller fails closed with cancelled.
func PickPermissionOption(options []PermOption, allow bool) string {
	want := []string{"reject_once", "reject_always"}
	if allow {
		want = []string{"allow_once"} // never allow_always: it disables future checks
	}
	for _, k := range want {
		for _, o := range options {
			if strings.EqualFold(o.Kind, k) {
				return o.OptionID
			}
		}
	}
	return ""
}
