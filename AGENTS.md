# AGENTS.md

Instructions for AI coding agents and developers working on **Prof** (or adapting it to a different AI CLI / backend).

## 1. Project Overview

**Prof** is a compact, always-on-top desktop AI tutor built with **Go + Wails v2** and **React + TypeScript + Tailwind CSS**. It docks cleanly as a vertical side-panel (or full landscape workspace), fades unobtrusively with **Ghost Mode** (mouse + `Alt+Tab` focus-aware), streams responses over a long-lived **ACP** backend (`agy acp`) with per-session concurrency, enforces tool permissions in Go, routes personas via model metadata + word-boundary fallback, auto-forks tangents onto fresh backend threads, renders sanitized Markdown + strict Mermaid diagrams, and persists sessions and spaced-repetition lesson notes atomically.

## 2. Repository Map

| Path | Purpose |
|---|---|
| `main.go` | Wails v2 frameless window configuration (`460x840`, min `360x540`), `SingleInstanceLock`, and loud startup error dialog |
| `app.go` | Exposed Wails backend methods (`Ask`, `StopAsk`, `Side`, `RetryLastTurn`, `UndoFork`, `GradeLesson`, `ReviewLesson`, `ResumeLesson`, `PickLessonsDir`, `RestartBackend`, `ReadClipboardExplain`, etc.), prime-once/thin-header prompt builder, `ensureThread` (`IsLive` vs `Primed`), and fork/lesson/persona orchestration |
| `runner.go` | Per-session `sessionRunner` turn queues, lossless `eventQueue`, ~60ms batched `prof:event` streaming, and `prof:done` (`engineMode`, `warning`) emission |
| `internal/ai/engine.go` | `Engine` interface (`Start`, `IsLive`, `NewThread`, `LoadThread`, `Configure`, `Prompt`, `Cancel`, `OnEvent`, `Close`), `Event`/`ToolCall` types, and `%TEMP%\prof-playground` helper |
| `internal/ai/acp.go` | Long-lived ACP JSON-RPC 2.0 stdio client (`agy acp --sandbox --disable-telemetry`), single-flight `startAttempt`, generation-guarded `live` map, `rawInputs` cache, warm spare thread, retries, `session/load` replay suppression |
| `internal/ai/agy.go` | `AgyOneShot` fallback (`--sandbox --mode plan`), `LastConversationID`, last-line/`json.Decoder` result extraction, `ListModels` |
| `internal/ai/guard.go` | Fail-closed allowlist (`CheckCommand`, `EvaluatePermission` ignoring `title`, `PickPermissionOption` never picking `allow_always`) |
| `internal/ai/job_windows.go` | Windows `KILL_ON_JOB_CLOSE` Job Object helper to terminate child process trees cleanly |
| `internal/logs/logger.go` | Daily diagnostic logger writing to `%LOCALAPPDATA%\prof\logs\prof-YYYY-MM-DD.log` |
| `internal/protocol/parser.go` | Parses `[prof-app]` markers (`<!--prof {...}-->`, `correction` fences, `<<<LESSON...LESSON>>>`, `<!--prof-review {...}-->`) |
| `internal/store/atomic.go` | `writeAtomic` (`tmp` + `os.Rename`) helper |
| `internal/store/profs.go` | Loads/seeds `~/.prof-app/profs.json` and detects persona via word-boundary regex |
| `internal/store/sessions.go` | Split per-session atomic persistence (`~/.prof-app/sessions/index.json` + `<id>.json`), per-session mutexes, deep-copy `Get()`, legacy `sessions.json` migration |
| `internal/store/settings.go` | Atomic persistence for `~/.prof-app/settings.json` with clamping/defaults |
| `internal/store/lessons.go` | Path-safe `Read`/`SaveForSession`, `reviews.json` spaced-repetition ladder (`{1,3,7,16,35,90,180}`), `AutoQuality`, idempotent `Grade` (`source` + `StepBefore`), and `INDEX.md` rebuild |
| `internal/window/ghost.go` | Win32 `WS_EX_LAYERED` + `LWA_ALPHA` opacity control by process HWND |
| `internal/window/extras_windows.go` | Win32 `MessageBoxW` error dialogs, `FocusWindow`, and `CF_UNICODETEXT` clipboard reader |
| `frontend/src/App.tsx` | Frameless layout, `prof:event`/`prof:done` listeners, per-session streaming/busy maps, tool & review grading UI, Ghost hover+focus logic |
| `frontend/src/streaming.ts` | Sanitizes half-written `[prof-app]` markers during live streaming |
| `frontend/src/components/SettingsModal.tsx` | Theme, Ghost opacity/delay, Model & Reasoning Effort, Reply Length, native `PickLessonsDir`, `RestartBackend` |
| `frontend/src/components/Composer.tsx` | Persona selector, `Aside`, `Clip`, mode chips, input, per-session `Stop` button, and `ACP` / `⚠ one-shot (guard off)` status indicator |
| `frontend/src/components/MarkdownView.tsx` | `DOMPurify`-sanitized `marked` + `highlight.js` + `mermaid` (`securityLevel: 'strict'`) renderer with zoom modal |
| `frontend/src/components/Sidebar.tsx` | Active/archived sessions with live thinking dots, `Due for review` badge, searchable lessons with `Resume` + `Quiz` |
| `skills/embed.go` & `skills/prof/` | Embedded `SKILL.md` + `app-protocol.md` (`//go:embed prof/*.md`) |
| `SPEC.md` | Full prompt-grade architectural specification for recreating or extending the app |

## 3. Setting Up With Any AI CLI / Provider

Out of the box, Prof drives `agy acp` via `internal/ai/acp.go` and falls back to `agy --output-format json` via `internal/ai/agy.go`. If you swap in a different AI CLI or API (`copilot --acp`, `claude`, `codex`, `ollama`, or HTTP):

1. **Implement `ai.Engine` (`internal/ai/engine.go`):**
   - For any ACP-compliant CLI (e.g. `copilot --acp`), point `exec.Command` in `internal/ai/acp.go` at your CLI and adjust any disable-MCP flags if needed.
   - For non-ACP CLIs or HTTP streams, implement `Engine` (`Start`, `NewThread`, `LoadThread`, `Configure`, `Prompt`, `Cancel`, `OnEvent`, `Close`) and swap the primary engine in `NewApp()` (`app.go`).
2. **Keep tool safety in Go (`internal/ai/guard.go`):**
   - Never rely solely on prompt instructions for safety; enforce read-only / no-demo verdicts in code and run subprocesses inside `ai.EnsurePlaygroundDir()`.
3. **Preserve `[prof-app]` markers:**
   - First turns on an unprimed thread automatically inline `skills.ProfSkill` and `skills.ProfAppProtocol` via `//go:embed`, so no manual skill install is needed. Keep `internal/protocol/parser.go` and `frontend/src/streaming.ts` aligned if you add new markers.

## 4. Customizing Personas (`~/.prof-app/profs.json`)

Personas are data-driven. On first run, `internal/store/profs.go` seeds `dev` and `phil` into `~/.prof-app/profs.json`. Add any persona (e.g., Math, History, Japanese) with `id`, `name`, `title`, `accent`, `description`, `keywords`, and `systemHint`. On the first answer of a session (or `relation: "new"`), Prof adopts `Meta.Prof` if valid and falls back to word-boundary regex matching in `ProfStore.Detect()`.

## 5. Build, Test, and Conventions

- **Frontend build (must pass before `wails build`):**
  ```bash
  cd frontend
  npm run build
  ```
- **Go unit tests:**
  ```bash
  go test -count=1 -v ./...
  ```
- **Desktop binary (`build/bin/prof.exe`):**
  ```bash
  wails build -s
  ```
- **Coding guidelines:**
  - Keep Win32 APIs isolated in `internal/window/` and `internal/ai/job_windows.go` (use process-PID matching via `EnumWindows` so unrelated windows are never modified).
  - Never assume `frontend/wailsjs/` is manually edited — regenerate via `wails build -s`.
  - Keep `LessonsDir` updates gated behind `PickLessonsDir()` (`runtime.OpenDirectoryDialog`), never raw strings from JS `SaveSettings`.
  - Keep `internal/ai/guard.go` fail-closed (allowlist, ignore `title`, never pick `allow_always` or fall back to `options[0]`), and never confuse persistent `Session.Primed` with in-process `Engine.IsLive`.
  - Never swallow store constructor errors or write session/lesson/settings files non-atomically.
  - Keep `app_test.go`, `internal/ai/acp_test.go`, `internal/ai/guard_test.go`, `internal/protocol/parser_test.go`, and `internal/store/store_test.go` updated whenever changing engine, markers, persistence, or guard rules.
