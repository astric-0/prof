# Changelog

All notable changes to **Prof** are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.6.0] - 2026-12-07

### Added
- **Global Focus & Cold-Launch Hotkeys (`PROF-9`, `#11`)**: Added configurable **Focus & Un-fade Hotkey** (default `Shift+Alt+P`) via Win32 `RegisterHotKey` for instant focus & Ghost Mode un-fade while Prof is open, and **Cold-Launch Hotkey** (default `Ctrl+Alt+P`) synced to the Windows Start Menu shortcut (`Prof.lnk`).
- **Hotkey Recorder UI**: Added click-to-record hotkey controls with `Reset`, `Clear`, collision/modifier validation, and live registration status in Settings.

### Fixed
- **Foreground Focus Without Taskbar Flashing**: Updated `FocusWindow` in `internal/window/extras_windows.go` to check `IsIconic` before `SW_RESTORE` and attach to the foreground window's input thread (`AttachThreadInput` + `BringWindowToTop` + `SetForegroundWindow`).

## [0.5.0] - 2026-12-05

### Added
- **Multi-ACP Agent Registry (`~/.prof-app/agents.json`)**: Added `AgentStore` seeding `Antigravity` (`agy acp --sandbox`), `Claude Code (ACP)` (`claude-code-acp` / `claude-agent-acp`), `GitHub Copilot` (`copilot --acp`), and `Gemini CLI` (`gemini --acp --sandbox`), plus `Reload()` support for user-defined custom ACP CLIs.
- **Agent & Model Settings UI**: Added **Active ACP Agent** selector (with `PATH` availability indicator), **Edit agents.json** shortcut, per-agent model memory (`agentModels`), conditional reasoning effort state, and live `Agent · ACP` status in the Composer.
- **Generic ACP Model Discovery**: Added `ACP.ListModels`, `ListModelsFromCommand`, and `ParseModelListOutput` supporting `agy models` (`id\tName`), `gemini --list-models` (`id (Name)`), and ACP `session/new` `availableModels`.

### Changed
- **Safe Engine Hot-Swap & Session Portability**: Replaced concrete `*ai.AgyOneShot` coupling in `App` with refcounted `managedEngine` swapping (`acquireEngine`, `releaseEngine`, `swapEngine`) so changing agents swaps cleanly without killing in-flight turns, and `ensureThreadForAgent` seeds a fresh thread via `buildDigestSeed` when a session switches agents.

## [0.4.0] - 2026-12-05

### Added
- **Ric (`Poetics & Lyrics Professor`)**: Added `ric` persona (`#e11d48`) for philosophical, sentence-by-sentence, and whole-song lyrics analysis, abstract metaphor readings, strict lyric-grounding, and opt-in **Personal Mirror** inquiry (`Reflect` mode).
- **Persona-Aware Composer**: Swapped the practice chip dynamically per persona (`Lab` for Dev, `Thought Exp.` for Phil, `Reflect` for Ric) and tinted active controls with the selected persona's accent color.

### Fixed
- **Mermaid SVG Labels**: Disabled `htmlLabels` (`htmlLabels: false`) in `MarkdownView` so Mermaid renders pure SVG `<text>`/`<tspan>` labels instead of `<foreignObject>` HTML stripped by `DOMPurify`.
- **Safe `profs.json` Default Merge**: Merged missing built-in personas on startup without overwriting existing user customizations.
- **Unbiased `Auto` Turn-1 Priming**: Exposed all personas' hints on ambiguous turn-1 prompts instead of defaulting priming to `dev`.

### Changed
- Synced embedded `skills/prof/` (`SKILL.md`, `app-protocol.md`) with Ric, `Reflect`, and non-code lesson saving guidance.

## [0.3.0] - 2026-12-02

### Fixed
- **Fail-Closed Allowlist Guard**: Replaced the pattern denylist in `internal/ai/guard.go` with a read-only allowlist (`CheckCommand`, segment splitting, `git`/`gh` subcommand and flag rules), dropped `title` matching, cached `rawInput` from `session/update` tool calls, and failed closed on unknown kinds or unparseable commands.
- **Safe Permission Option Selection**: `PickPermissionOption` never selects `allow_always` or falls back to `options[0]`, cancelling instead when no safe `allow_once`/`reject_*` option exists; malformed permission requests also reply `cancelled`.
- **Separate `Primed` from `Live` Thread State**: Added `Engine.IsLive(threadID)` backed by a generation-guarded in-memory `live` map in `ACP` so restarts and backend crashes cleanly resume existing threads via `session/load` without re-sending `<prof_instructions>`.
- **Single-Flight `ACP.Start`**: Added `startAttempt` single-flight booting with an independent 30s initialization context and `gen` counter so concurrent callers share one backend spawn and turn cancellations cannot kill startup.
- **Lossless Streaming Queue**: Replaced the bounded 256-event channel in `runner.go` with an unbounded per-turn `eventQueue` and unified tool-chip deduplication across live and completion drain paths.
- **Idempotent Review Grading**: Auto-grades only during `mode == "review"` and stores `Source` + `StepBefore` in `reviews.json` so overrides (`again`/`good`/`easy`) and retries replace rather than stack.

### Changed
- Added `AgyOneShot.LastConversationID`, `--mode plan` for one-shot fallback, surfaced `Configure` warnings, UTF-8-safe `truncateText`, and a live `ACP` / `⚠ one-shot (guard off)` status indicator in the Composer.
- Added unit tests for allowlist/permission edge cases (`internal/ai/guard_test.go`), concurrent single-flight `ACP.Start` & `rawInput` caching (`internal/ai/acp_test.go`), restart resume & lossless 20k-chunk streaming (`app_test.go`), and idempotent review overrides (`internal/store/store_test.go`).

## [0.2.0] - 2026-12-02

### Added
- **Long-lived ACP Engine & Streaming**: Added `Engine` interface with `agy acp` stdio JSON-RPC backend (warm spare thread, `session/load` resume with digest fallback, batched `prof:event` streaming, and `AgyOneShot` fallback).
- **Per-Session Concurrency**: Replaced global cancel/busy state with per-session runner queues (`StopAsk(sessionID)`), `Aside` manual forking, `RetryLastTurn`, and `UndoFork`.
- **Code-Enforced Safety Guard**: Intercepts ACP `session/request_permission` requests in Go and displays tool verdict chips.
- **Spaced Repetition & Lesson Ownership**: Added `reviews.json` (`1/3/7/16/35/90/180` day ladder), `Due for review` sidebar badge, `Again`/`Good`/`Easy` override grading, hidden-seed `ReviewLesson`/`ResumeLesson`, and session-owned merge-on-save.
- **Embedded Prompts & Model Persona Routing**: Embedded `skills/prof/*.md` via `//go:embed` (prime once per thread, thin per-turn header) and wired `Meta.Prof` selection with word-boundary keyword fallback.
- **Extras**: Clipboard explain (`Clip`), `SingleInstanceLock`, `RestartBackend`, Windows `KILL_ON_JOB_CLOSE` Job Objects + `cmd.WaitDelay`, daily logs under `%LOCALAPPDATA%\prof\logs`, startup error dialogs, and expanded table-driven tests.

### Fixed
- **Fork Isolation**: Forked tabs start fresh backend threads with carried context instead of sharing the parent's `ConversationID`.
- **XSS & Path Hardening**: Added `DOMPurify` Markdown/SVG sanitization, Mermaid `securityLevel: 'strict'`, native `OpenDirectoryDialog` picker for `LessonsDir`, and slug traversal validation in `ReadLesson`.
- **Atomic Split Persistence**: Migrated to `sessions/index.json` + `sessions/<id>.json` using `writeAtomic`, per-session mutexes, deep-copy `Get()`, and pre-call user/error persistence.
- **Sandbox Isolation**: Set agent `cmd.Dir` to `%TEMP%\prof-playground` and pass `--sandbox`.

## [0.1.0] - 2026-11-30

### Added
- **Ghost Mode & Visibility Control Bar**: Fades to configurable idle opacity (`5%–100%`) when unfocused and unhovered, and wakes immediately on cursor enter or `Alt+Tab` window focus.
- **Real-Time Reply Length Slider (`1–5`)**: Adjust depth live from *Terse* (`2–4` lines) to *Deep Dive* on the very next reply.
- **Multi-Persona Teaching**: Includes **Dev** and **Phil** (Chidi Anagonye-inspired moral & philosophy professor), auto-selected by topic or extensible via `~/.prof-app/profs.json`.
- **Responsive Vertical & Landscape Shell**: Frameless drag bar, dedicated full-width session tab strip, collapsible `⋮` action menu in compact view, auto-closing overlay sidebar, and Warm Light / Slate Dark / Pure Black OLED themes.
- **Quiz Mode & Lesson Notes**: 1-question-at-a-time 3-question interactive session quizzes with score badges, Mermaid diagrams with zoom modal, Correction corner cards, and Markdown lesson export with `INDEX.md`.
- **Stop Generation & Agent-Agnostic Docs**: Cancel active AI responses (`StopAsk`), plus `README.md`, `SPEC.md`, `AGENTS.md`, `.github/copilot-instructions.md`, and bundled `skills/prof/`.

[Unreleased]: https://github.com/astric-0/prof/compare/v0.5.0...HEAD
[0.5.0]: https://github.com/astric-0/prof/releases/tag/v0.5.0
[0.4.0]: https://github.com/astric-0/prof/releases/tag/v0.4.0
[0.3.0]: https://github.com/astric-0/prof/releases/tag/v0.3.0
[0.2.0]: https://github.com/astric-0/prof/releases/tag/v0.2.0
[0.1.0]: https://github.com/astric-0/prof/releases/tag/v0.1.0
