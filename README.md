# Prof — Always-On-Top Ghost AI Tutor

**Prof** is a compact, always-on-top desktop AI learning companion built with **Go + Wails v2** and **React + TypeScript + Tailwind CSS**.

Designed to stay docked quietly at the edge of your screen while you work, **Prof** fades out via **Ghost Mode** when you aren't using it, wakes smoothly on hover or `Alt+Tab` focus, streams responses in real time over ACP, adapts reply depth on the fly, and switches teaching personas (`Dev`, `Phil`, or custom personas) automatically by topic.

---

## Features

- **Long-Lived ACP Streaming & Per-Session Runners**
  - Connects to `agy acp --sandbox --disable-telemetry` over stdio JSON-RPC 2.0 (with warm spare thread pre-warming, `session/load` resume + digest fallback, and automatic fallback to one-shot `agy --output-format json --sandbox`).
  - Independent per-session runner queues allow multiple tabs to generate and cancel concurrently (`StopAsk(sessionID)`), with batched `prof:event` streaming, collapsible thinking notes, tool chips, and context usage metrics.
- **Code-Enforced Safety Guard**
  - Intercepts ACP `session/request_permission` requests in Go: allows read-only tools (`read`, `search`, `fetch`, `think`, read-only `execute`), blocks `delete`/`edit`/`write` and destructive/mutating shell commands, and shows verdict chips (`🛡️ blocked: ...`) right in the reply.
  - Runs backend CLI processes inside an isolated `%TEMP%\prof-playground` working directory and a Windows `KILL_ON_JOB_CLOSE` Job Object.
- **Ghost Mode & Visibility Control Bar**
  - Fades smoothly to a configurable idle opacity (`5%–100%`) when unfocused and unhovered, with adjustable fade delay (`0–2000 ms`).
  - **Alt+Tab focus-aware**: Keyboard-focusing the window restores active opacity (`40%–100%`) immediately without touching the mouse; blurring fades it back out.
  - Inline control bar for `Ghost ON/OFF`, `Idle %` slider, `Len` depth slider, active model picker, and one-click `Left` / `Right` screen-edge docking.
- **Real-Time Reply Length Slider (`1–5`)**
  - Adjust between **Terse** (`2–4` lines), **Brief**, **Balanced**, **Detailed**, and **Deep Dive** on the fly—applies on the very next message even inside an ongoing thread.
- **Multi-Persona Teaching (`~/.prof-app/profs.json`)**
  - Ships with **Dev** (Software Engineering, Git, Go, SQL, Systems) and **Phil** (Moral & Philosophy Professor inspired by **Chidi Anagonye** from *The Good Place* — Ethics, Stoicism, Existentialism, Epistemology & Mental Models).
  - Model picks the best persona via `<!--prof {"prof":"..."}-->` with word-boundary keyword fallback, or you can pick manually. Fully extensible via `profs.json`.
- **Isolated Auto-Forking Tabs, Aside & Undo**
  - Tangents (`side`) and unrelated pivots (`new`)—or manual **Aside** questions—spin into a **fresh backend thread** seeded with carried context (never polluting the parent thread's memory), with one-click **Undo fork**.
- **Atomic Split Persistence (`~/.prof-app/sessions/`)**
  - Stores tab metadata in `sessions/index.json` and per-session history in `sessions/<id>.json` via atomic write+rename, preserving failed turns with a one-click **Retry** button.
- **Interactive Quiz Mode & Spaced-Repetition Lesson Notes**
  - **Quiz** chip runs a 1-question-at-a-time 3-question check and displays a `Quiz Score` badge with `Again` / `Good` / `Easy` grading buttons.
  - Saves structured Markdown lessons owned by the originating session (merge-on-save), maintains `INDEX.md` and `~/.prof-app/reviews.json` (`1/3/7/16/35/90/180` day ladder), surfaces a **Due for review** badge in the sidebar, and supports **Review** (hidden-seed quiz) and **Resume** tabs.
- **Themes, Security & Niceties**
  - **Warm Light**, **Slate Dark**, and **Pure Black (OLED)** themes with matching thin custom scrollbars and adjustable text scale (`Compact` / `Normal` / `Large`).
  - Renders syntax-highlighted code (`highlight.js`) and zoomable **Mermaid** diagrams (`securityLevel: 'strict'`), sanitized with **DOMPurify**.
  - Includes **Clip** (explain Windows clipboard text), **SingleInstanceLock**, native folder picker for `LessonsDir`, **Restart AI Backend**, and daily diagnostics in `%LOCALAPPDATA%\prof\logs`.

---

## Quick Start

### 1. Prerequisites
- An AI CLI backend on `PATH` (configured for `agy` out of the box—supports both `agy acp` and `agy --output-format json`; see [Adapting to Another AI Setup](#adapting-to-another-ai-setup) below).
- **Zero external skill install required**: `skills/prof/*.md` is embedded into the binary via `//go:embed` (`skills/embed.go`) and primed once per backend thread.

### 2. Run Prebuilt Binary (Windows)
Download `prof.exe` from **GitHub Releases** and launch it directly. It docks along the right edge of your screen and seeds `~/.prof-app/` automatically on first start.

---

## Adapting to Another AI Setup

Prof is agent-agnostic by design:
- **Prompt protocol & skill**: Bundled and embedded from [`skills/prof/SKILL.md`](skills/prof/SKILL.md) and [`skills/prof/app-protocol.md`](skills/prof/app-protocol.md).
- **Engine abstraction**: All backend transports implement [`Engine`](internal/ai/engine.go) (`Start`, `NewThread`, `LoadThread`, `Configure`, `Prompt`, `Cancel`, `OnEvent`, `Close`).
  - [`internal/ai/acp.go`](internal/ai/acp.go) drives any ACP-compatible CLI (`agy acp`, `copilot --acp`, etc.) over newline-delimited JSON-RPC 2.0 on stdio with [`internal/ai/guard.go`](internal/ai/guard.go) enforcing tool permissions.
  - [`internal/ai/agy.go`](internal/ai/agy.go) provides the `AgyOneShot` fallback and `ListModels`.
- **Agent instructions & full build blueprint**:
  - [`AGENTS.md`](AGENTS.md) — Instructions for any AI coding assistant (Codex, Copilot, Claude Code, Cursor, Antigravity) working on this repo.
  - [`SPEC.md`](SPEC.md) — Complete specification and prompt-grade architecture blueprint if you want an AI agent to regenerate or port Prof to another stack from scratch.

---

## Building From Source

### Prerequisites
- **Go** `1.26+`
- **Node.js** `18+` & `npm`
- **Wails CLI v2** (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- Windows WebView2 Runtime (preinstalled on Windows 10/11)

### Commands
```bash
# 1. Build frontend assets
cd frontend
npm install
npm run build
cd ..

# 2. Run Go unit tests
go test -v ./...

# 3. Live development mode (hot reload)
wails dev

# 4. Production desktop binary -> build/bin/prof.exe
wails build -s
```

---

## Architecture Overview

```text
prof/
├── main.go                          # Wails frameless window config, SingleInstanceLock, loud startup errors
├── app.go                           # Wails bindings, engine lifecycle, fork/review/lesson orchestration
├── runner.go                        # Per-session turn queues & batched 60ms prof:event/prof:done streaming
├── internal/
│   ├── ai/
│   │   ├── engine.go                # Engine interface, Event/ToolCall types, playground dir helper
│   │   ├── acp.go                   # Long-lived ACP JSON-RPC stdio client (spare thread, retries, replay filter)
│   │   ├── agy.go                   # AgyOneShot fallback, safer JSON extraction, ListModels
│   │   ├── guard.go                 # Code-enforced session/request_permission safety evaluator
│   │   └── job_windows.go           # Windows KILL_ON_JOB_CLOSE Job Object process-tree cleanup
│   ├── logs/logger.go               # Daily diagnostic logs under %LOCALAPPDATA%\prof\logs
│   ├── protocol/parser.go           # Parses <!--prof-->, correction blocks, lessons, quiz scores
│   ├── store/
│   │   ├── atomic.go                # Atomic write + rename helper
│   │   ├── profs.go                 # Data-driven persona registry & word-boundary keyword router
│   │   ├── sessions.go              # Split atomic session persistence (sessions/index.json + sessions/<id>.json)
│   │   ├── settings.go              # Persisted preferences (~/.prof-app/settings.json)
│   │   └── lessons.go               # Path-safe lessons, reviews.json spaced repetition & INDEX.md maintenance
│   └── window/
│       ├── ghost.go                 # Win32 WS_EX_LAYERED window alpha control
│       └── extras_windows.go        # Native MessageBoxW errors, FocusWindow, CF_UNICODETEXT clipboard read
├── frontend/src/
│   ├── App.tsx                      # Shell, per-session streaming state, Ghost hover/focus engine
│   ├── streaming.ts                 # Half-written protocol marker sanitizer for live chunks
│   └── components/                  # Sidebar, Composer, MarkdownView (DOMPurify + strict Mermaid), SettingsModal
└── skills/
    ├── embed.go                     # //go:embed prof/*.md for zero-install prompt priming
    └── prof/                        # Portable SKILL.md & app-protocol.md
```
