# GitHub Copilot Instructions

Follow [`AGENTS.md`](../AGENTS.md) for architecture, build/test commands, and coding rules, and consult [`SPEC.md`](../SPEC.md) for the complete system specification and `[prof-app]` protocol contract.

Key invariants:
- Supply AI prompts over `stdin` in `internal/ai/agy.go` (avoid Windows CLI quote splitting).
- Keep `[prof-app]` marker parsing in `internal/protocol/parser.go` synchronized with `skills/prof/app-protocol.md`.
- Always run `npm run build` in `frontend/` and `go test ./...` before `wails build`.
