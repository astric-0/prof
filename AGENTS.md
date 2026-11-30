# AGENTS.md

Instructions for AI coding agents and developers working on **Prof** (or adapting it to a different AI CLI / backend).

## 1. Project Overview

**Prof** is a compact, always-on-top desktop AI tutor built with **Go + Wails v2** and **React + TypeScript + Tailwind CSS**. It docks cleanly as a vertical side-panel (or full landscape workspace), fades unobtrusively with **Ghost Mode** (mouse + `Alt+Tab` focus-aware), supports multiple keyword-routed teaching personas (`Dev`, `Phil`, or custom entries), auto-forks tabs when topics pivot, renders Mermaid diagrams, and persists warm sessions and lesson notes.

## 2. Repository Map

| Path | Purpose |
|---|---|
| `main.go` | Wails v2 frameless window configuration (`460x840`, min `360x540`) |
| `app.go` | Exposed Wails backend methods (`Ask`, `StopAsk`, `GetSettings`, `SaveSettings`, `ListModels`, `DockWindow`, `SetWindowOpacity`, etc.) & `[prof-app]` prompt builder |
| `internal/ai/agy.go` | AI backend adapter (`AskAgy` via stdin + `--output-format json`, `ListModels`) |
| `internal/protocol/parser.go` | Parses `[prof-app]` markers (`<!--prof {...}-->`, `correction` fences, `<<<LESSON...LESSON>>>`, `<!--prof-review {...}-->`) |
| `internal/store/profs.go` | Loads/seeds `~/.prof-app/profs.json` and detects persona by keyword |
| `internal/store/sessions.go` | Persists sessions, messages, corrections, and quiz scores to `~/.prof-app/sessions.json` |
| `internal/store/settings.go` | Persists user preferences to `~/.prof-app/settings.json` with clamping/defaults |
| `internal/store/lessons.go` | Saves markdown lesson notes and rebuilds `INDEX.md` |
| `internal/window/ghost.go` | Win32 `WS_EX_LAYERED` + `LWA_ALPHA` opacity control by process HWND |
| `frontend/src/App.tsx` | Frameless layout, dedicated tab row, collapsible vertical menu, Visibility/Length control bar, Ghost hover+focus logic, optimistic chat UX |
| `frontend/src/components/SettingsModal.tsx` | Theme, Ghost opacity/delay, Model & Reasoning Effort, Reply Length, and persona/storage settings |
| `frontend/src/components/Composer.tsx` | Persona selector, mode chips (`ELI5`, `Deeper`, `Diagram it`, `Example`, `Cheat sheet`, `Lab`, `Quiz`), input, and live `Stop` button |
| `frontend/src/components/MarkdownView.tsx` | `marked` + `highlight.js` + `mermaid` renderer with zoom modal |
| `frontend/src/components/Sidebar.tsx` | Session history, archive/restore, and searchable lesson notes |
| `skills/prof/` | Portable `SKILL.md` + `app-protocol.md` for installing Prof into any compatible AI CLI |
| `SPEC.md` | Full prompt-grade architectural specification for recreating or extending the app |

## 3. Setting Up With Any AI CLI / Provider

Out of the box, Prof invokes the `agy` CLI in `internal/ai/agy.go`. If you use a different AI tool (`claude`, `codex`, `copilot`, `ollama`, or an HTTP API):

1. **Install the skill:** Copy `skills/prof/` into your agent CLI's skills directory (for example `~/.codex/skills/prof/`, `~/.claude/skills/prof/`, `~/.copilot/skills/prof/`, or `~/.gemini/config/skills/prof/`).
2. **Adapt `internal/ai/agy.go`:**
   - Keep the signature and contract of `AskAgy(ctx, prompt, conversationID, model, effort) (AgyResult, error)` and `ListModels(ctx) []ModelInfo`.
   - Pass `prompt` over `stdin` (never shell-quoted `-p` flags on Windows if the prompt may contain quotes/newlines).
   - Map your provider's thread/session ID to `AgyResult.ConversationID` and markdown text to `AgyResult.Response`.
3. **Preserve `[prof-app]` markers:** Make sure your model receives `skills/prof/app-protocol.md` (either via skill invocation or prepended system prompt) so `internal/protocol/parser.go` can parse metadata, corrections, lessons, and quiz scores.

## 4. Customizing Personas (`~/.prof-app/profs.json`)

Personas are data-driven. On first run, `internal/store/profs.go` seeds `dev` and `phil` into `~/.prof-app/profs.json`. Add any persona (e.g., Math, History, Japanese) with `id`, `name`, `title`, `accent`, `keywords`, and `systemHint`; `ProfStore.Detect()` selects it automatically when a new session starts.

## 5. Build, Test, and Conventions

- **Frontend build (must pass before `wails build`):**
  ```bash
  cd frontend
  npm run build
  ```
- **Go unit tests:**
  ```bash
  go test -v ./...
  ```
- **Desktop binary (`build/bin/prof.exe`):**
  ```bash
  wails build
  ```
- **Coding guidelines:**
  - Keep Win32 APIs isolated in `internal/window/` (use process-PID matching via `EnumWindows` so unrelated windows are never modified).
  - Never assume `frontend/wailsjs/` is manually edited — regenerate via `wails build`.
  - Keep `internal/protocol/parser.go` tests updated whenever adding new `[prof-app]` markers.
