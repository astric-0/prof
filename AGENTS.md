# AGENTS.md

Instructions for AI coding agents and developers working on **Prof** (or adapting it to a different AI CLI / backend).

## 1. Project Overview

**Prof** is a compact, always-on-top desktop AI tutor built with **Go + Wails v2** and **React + TypeScript + Tailwind CSS**. It docks cleanly as a vertical side-panel (or full landscape workspace), fades unobtrusively with **Ghost Mode** (mouse + `Alt+Tab` focus-aware), streams responses over a configurable, hot-swappable **ACP** backend (`agy`, `claude-code-acp` / `claude-agent-acp`, `copilot`, `gemini`, or custom CLIs in `~/.prof-app/agents.json`) with per-session concurrency, enforces tool permissions in Go, routes personas (`Dev`, `Phil`, `Ric`, or custom) via model metadata + word-boundary fallback, auto-forks tangents onto fresh backend threads, renders sanitized Markdown + strict Mermaid diagrams, and persists sessions and spaced-repetition lesson notes atomically.

## 2. Repository Map

| Path | Purpose |
|---|---|
| `main.go` | Wails v2 frameless window configuration (`460x840`, min `360x540`), `SingleInstanceLock`, and loud startup error dialog |
| `app.go` | Exposed Wails backend methods (`Ask`, `StopAsk`, `Side`, `RetryLastTurn`, `UndoFork`, `GradeLesson`, `ReviewLesson`, `ResumeLesson`, `PickLessonsDir`, `ListAgents`, `OpenAgentsFile`, `ListModelsForAgent`, `RestartBackend`, `ReadClipboardExplain`, etc.), refcounted `managedEngine` hot-swap, `ensureThreadForAgent` (`IsLive`, `Primed`, agent-switch digest), and fork/lesson/persona orchestration |
| `runner.go` | Per-session `sessionRunner` turn queues, lossless `eventQueue`, ~60ms batched `prof:event` streaming, and `prof:done` (`engineMode`, `agentId`, `agentName`, `warning`) emission |
| `internal/ai/engine.go` | `Engine` interface (`Start`, `IsLive`, `NewThread`, `LoadThread`, `Configure`, `Prompt`, `Cancel`, `OnEvent`, `Close`), optional `ModelLister`/`ThreadIDResolver` interfaces, `Event`/`ToolCall`/`ModelInfo` types, and `%TEMP%\prof-playground` helper |
| `internal/ai/acp.go` | Configurable ACP JSON-RPC 2.0 stdio client (`ACPConfig`, `NewACPWithConfig`, `ResolveAgentCommand`, `ListModels`), single-flight `startAttempt`, generation-guarded `live` map, `rawInputs` cache, warm spare thread, retries, `session/load` replay suppression |
| `internal/ai/agy.go` | `AgyOneShot` fallback (`--sandbox --mode plan`), `LastConversationID`, `ParseModelListOutput` (`agy models` + `gemini --list-models`), `ListModelsFromCommand`, `DefaultAgyPresets` |
| `internal/ai/guard.go` | Fail-closed allowlist (`CheckCommand`, `EvaluatePermission` ignoring `title`, `PickPermissionOption` never picking `allow_always`) |
| `internal/ai/job_windows.go` | Windows `KILL_ON_JOB_CLOSE` Job Object helper to terminate child process trees cleanly |
| `internal/logs/logger.go` | Daily diagnostic logger writing to `%LOCALAPPDATA%\prof\logs\prof-YYYY-MM-DD.log` |
| `internal/protocol/parser.go` | Parses `[prof-app]` markers (`<!--prof {...}-->`, `correction` fences, `<<<LESSON...LESSON>>>`, `<!--prof-review {...}-->`) |
| `internal/store/atomic.go` | `writeAtomic` (`tmp` + `os.Rename`) helper |
| `internal/store/agents.go` | Loads/seeds `~/.prof-app/agents.json` (`agy`, `claude`, `copilot`, `gemini`), `Reload()` for custom ACP CLIs |
| `internal/store/profs.go` | Loads/seeds `~/.prof-app/profs.json` (`dev`, `phil`, `ric`) and detects persona via word-boundary regex |
| `internal/store/sessions.go` | Split per-session atomic persistence (`~/.prof-app/sessions/index.json` + `<id>.json`) with `AgentID`, per-session mutexes, deep-copy `Get()`, legacy `sessions.json` migration |
| `internal/store/settings.go` | Atomic persistence for `~/.prof-app/settings.json` (`Agent`, `Model`, `AgentModels` per-agent memory) with clamping/defaults |
| `internal/store/lessons.go` | Path-safe `Read`/`SaveForSession`, `reviews.json` spaced-repetition ladder (`{1,3,7,16,35,90,180}`), `AutoQuality`, idempotent `Grade` (`source` + `StepBefore`), and `INDEX.md` rebuild |
| `internal/window/ghost.go` | Win32 `WS_EX_LAYERED` + `LWA_ALPHA` opacity control by process HWND |
| `internal/window/extras_windows.go` | Win32 `MessageBoxW` error dialogs, `FocusWindow`, and `CF_UNICODETEXT` clipboard reader |
| `frontend/src/App.tsx` | Frameless layout, `prof:event`/`prof:done` listeners, per-session streaming/busy maps, tool & review grading UI, Ghost hover+focus logic |
| `frontend/src/streaming.ts` | Sanitizes half-written `[prof-app]` markers during live streaming |
| `frontend/src/components/SettingsModal.tsx` | Theme, Ghost opacity/delay, Active ACP Agent & Model (with `Edit agents.json` + `PATH` status), Reasoning Effort, Reply Length, native `PickLessonsDir`, `RestartBackend` |
| `frontend/src/components/Composer.tsx` | Persona selector, `Aside`, `Clip`, mode chips, input, per-session `Stop` button, and `<Agent> · ACP` / `⚠ one-shot (guard off)` status indicator |
| `frontend/src/components/MarkdownView.tsx` | `DOMPurify`-sanitized `marked` + `highlight.js` + `mermaid` (`securityLevel: 'strict'`) renderer with zoom modal |
| `frontend/src/components/Sidebar.tsx` | Active/archived sessions with live thinking dots, `Due for review` badge, searchable lessons with `Resume` + `Quiz` |
| `skills/embed.go` & `skills/prof/` | Embedded `SKILL.md` + `app-protocol.md` (`//go:embed prof/*.md`) |
| `SPEC.md` | Full prompt-grade architectural specification for recreating or extending the app |

## 3. Setting Up With Any AI CLI / Provider

Out of the box, Prof drives any configured ACP CLI via [`internal/store/agents.go`](internal/store/agents.go) (`~/.prof-app/agents.json`) and [`internal/ai/acp.go`](internal/ai/acp.go), with `agy --output-format json` one-shot fallback (`internal/ai/agy.go`) when the active agent is `agy`.

1. **Add an ACP-compliant CLI with zero code changes (`~/.prof-app/agents.json`):**
   - Seeded presets include `agy`, `claude` (`claude-code-acp` / `claude-agent-acp`), `copilot` (`copilot --acp`), and `gemini` (`gemini --acp --sandbox`).
   - Add custom ACP entries in `~/.prof-app/agents.json` (`id`, `name`, `command`, `args`, optional `env`, `modelsCommand`/`modelsArgs`, `effortConfigId`, `presets`) and reload via `RestartBackend()` or reopening Settings.
2. **Add a non-ACP CLI or HTTP transport (`internal/ai/engine.go`):**
   - Implement `Engine` (`Start`, `IsLive`, `NewThread`, `LoadThread`, `Configure`, `Prompt`, `Cancel`, `OnEvent`, `Close`) plus optional `ModelLister` / `ThreadIDResolver`, and wire it in `App.swapEngine()` (`app.go`) with refcounted `acquireEngine`/`releaseEngine` so hot-swaps never interrupt in-flight turns.
3. **Keep tool safety in Go (`internal/ai/guard.go`):**
   - Never rely solely on prompt instructions for safety; enforce read-only / no-demo verdicts in code and run subprocesses inside `ai.EnsurePlaygroundDir()`.
4. **Preserve `[prof-app]` markers:**
   - First turns on an unprimed thread automatically inline `skills.ProfSkill` and `skills.ProfAppProtocol` via `//go:embed`, so no manual skill install is needed. Keep `internal/protocol/parser.go` and `frontend/src/streaming.ts` aligned if you add new markers.

## 4. Customizing Personas (`~/.prof-app/profs.json`)

Personas are data-driven. On first run, `internal/store/profs.go` seeds `dev`, `phil`, and `ric` into `~/.prof-app/profs.json` (and merges missing built-in defaults on startup without overwriting custom entries). Add any persona (e.g., Math, History, Japanese) with `id`, `name`, `title`, `accent`, `description`, `keywords`, and `systemHint`. On the first answer of a session (or `relation: "new"`), Prof adopts `Meta.Prof` if valid and falls back to word-boundary regex matching in `ProfStore.Detect()`.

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
