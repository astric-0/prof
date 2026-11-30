# Prof — Always-On-Top Ghost AI Tutor

**Prof** is a compact, always-on-top desktop AI learning companion built with **Go + Wails v2** and **React + TypeScript + Tailwind CSS**.

Designed to stay docked quietly at the edge of your screen while you work, **Prof** fades out via **Ghost Mode** when you aren't using it, wakes smoothly on hover or `Alt+Tab` focus, adapts reply depth in real time, and switches teaching personas (`Dev`, `Phil`, or custom personas) automatically by topic.

---

## Features

- **Ghost Mode & Visibility Control Bar**
  - Fades smoothly to a configurable idle opacity (`5%–100%`) when unfocused and unhovered, with adjustable fade delay (`0–2000 ms`).
  - **Alt+Tab focus-aware**: Keyboard-focusing the window restores active opacity (`40%–100%`) immediately without touching the mouse; blurring fades it back out.
  - Inline control bar for `Ghost ON/OFF`, `Idle %` slider, `Len` depth slider, active model picker, and one-click `Left` / `Right` screen-edge docking.
- **Real-Time Reply Length Slider (`1–5`)**
  - Adjust between **Terse** (`2–4` lines), **Brief**, **Balanced**, **Detailed**, and **Deep Dive** on the fly—applies on the very next message even inside an ongoing thread.
- **Multi-Persona Teaching (`~/.prof-app/profs.json`)**
  - Ships with **Dev** (Software Engineering, Git, Go, SQL, Systems) and **Phil** (Moral & Philosophy Professor inspired by **Chidi Anagonye** from *The Good Place* — Ethics, Stoicism, Existentialism, Epistemology & Mental Models).
  - Auto-selects the right Prof from your opening question, or lets you pick manually. Fully extensible via `profs.json`.
- **Stop Generation Anytime**
  - Click **Stop** (either in the Composer or inside the thinking card) to immediately cancel the active `agy` request and terminate its subprocess.
- **Responsive Vertical & Landscape Layouts**
  - Frameless drag bar + dedicated full-width session tab row + collapsible `⋮` action menu in narrow vertical view (`< 720px`).
  - Sidebar auto-opens when expanding to landscape (`>= 860px`), auto-closes when returning to vertical, and opens as an overlay drawer on narrow screens.
- **Auto-Forking Session Tabs & Warm Persistence**
  - Tangents (`side`) and unrelated pivots (`new`) automatically spin into their own session tabs while preserving context in `~/.prof-app/sessions.json`.
- **Interactive Quiz Mode & Spaced Lesson Notes**
  - **Quiz** chip runs a 1-question-at-a-time 3-question check on the active session and displays a `Quiz Score` badge.
  - Export structured Markdown lessons (with YAML frontmatter and `INDEX.md`) to your configured lessons folder, and click any saved lesson in the sidebar to launch a review quiz.
- **Themes & Rich Rendering**
  - **Warm Light**, **Slate Dark**, and **Pure Black (OLED)** themes with matching thin custom scrollbars and adjustable text scale (`Compact` / `Normal` / `Large`).
  - Renders syntax-highlighted code (`highlight.js`) and interactive **Mermaid** diagrams with a click-to-zoom modal.
- **Settings Panel**
  - Manage theme, text size, Ghost opacity/delay, Always on Top, Dock side, AI model (`agy models` + custom model ID), reasoning effort, auto-forking, default persona, and lessons folder.

---

## Quick Start

### 1. Prerequisites
- An AI CLI backend on `PATH` (configured for `agy` out of the box; see [Adapting to Another AI Setup](#adapting-to-another-ai-setup) below).
- Install the bundled Prof skill into your AI agent's skills folder:
  - Copy [`skills/prof/`](skills/prof/) to your agent CLI skills directory (e.g., `~/.gemini/config/skills/prof/`, `~/.codex/skills/prof/`, `~/.claude/skills/prof/`, or `~/.copilot/skills/prof/`).

### 2. Run Prebuilt Binary (Windows)
Download `prof.exe` from **GitHub Releases** and launch it directly. It docks along the right edge of your screen and seeds `~/.prof-app/` automatically on first start.

---

## Adapting to Another AI Setup

Prof is agent-agnostic by design:
- **Prompt protocol & skill**: Bundled cleanly in [`skills/prof/SKILL.md`](skills/prof/SKILL.md) and [`skills/prof/app-protocol.md`](skills/prof/app-protocol.md).
- **Backend adapter**: All CLI calls live in a single file — [`internal/ai/agy.go`](internal/ai/agy.go) (`AskAgy` and `ListModels`). Swap `exec.CommandContext(ctx, "agy", ...)` for `claude`, `codex`, `copilot`, `ollama`, or an HTTP client while preserving `stdin` prompt delivery and `AgyResult` JSON mapping.
- **Agent instructions & full build blueprint**:
  - [`AGENTS.md`](AGENTS.md) — Instructions for any AI coding assistant (Codex, Copilot, Claude Code, Cursor, Antigravity) working on this repo.
  - [`SPEC.md`](SPEC.md) — Complete specification and prompt-grade architecture blueprint if you want an AI agent to regenerate or port Prof to another stack from scratch.

---

## Building From Source

### Prerequisites
- **Go** `1.22+` (built with `1.26`)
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
wails build
```

---

## Architecture Overview

```
prof/
├── main.go                       # Wails frameless window config (460x840)
├── app.go                        # Wails bindings, Ask() lifecycle, [prof-app] prompt builder
├── internal/
│   ├── ai/agy.go                 # Stdin CLI adapter & model listing
│   ├── protocol/parser.go        # Parses <!--prof-->, correction blocks, lessons, quiz scores
│   ├── store/
│   │   ├── profs.go              # Data-driven persona registry & keyword router
│   │   ├── sessions.go           # Warm session persistence (~/.prof-app/sessions.json)
│   │   ├── settings.go           # Persisted preferences (~/.prof-app/settings.json)
│   │   └── lessons.go            # Markdown lesson export & INDEX.md maintenance
│   └── window/ghost.go           # Win32 WS_EX_LAYERED window alpha control
├── frontend/src/
│   ├── App.tsx                   # Shell, dedicated tab strip, Ghost hover/focus engine
│   └── components/               # Sidebar, Composer, MarkdownView, SettingsModal
└── skills/prof/                  # Portable SKILL.md & app-protocol.md
```
