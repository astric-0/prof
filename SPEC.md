# Prof — Architectural Specification & Recreation Blueprint

> This document is written so an engineer or AI coding agent can recreate **Prof** from scratch in Go + Wails + React (or adapt it to any other stack) with full behavioral fidelity.

---

## 1. Product Goal

Build a lightweight, always-on-top desktop AI tutor designed to live quietly on the edge of a developer's or thinker's screen:
- **Zero-friction sidekick**: Single-instance frameless window (`460×840`, min `360×540`) that docks vertically along the left or right edge and expands cleanly into a full landscape layout (`>= 860px` wide).
- **Non-intrusive presence (Ghost Mode)**: Fades to a configurable idle opacity (`5%–100%`) when both unfocused and unhovered, and immediately wakes to active opacity (`40%–100%`) on **mouse enter OR OS window focus (`Alt+Tab`)**.
- **Multi-ACP streaming engine & per-session concurrency**: Long-lived, hot-swappable ACP JSON-RPC 2.0 backend (`agy`, `claude-code-acp` / `claude-agent-acp`, `copilot`, `gemini`, or custom CLIs in `~/.prof-app/agents.json`) with refcounted engine retirement, per-session runner queues, batched streaming events, code-enforced tool permissions, and `agy` one-shot CLI fallback.
- **Real-time depth & persona control**: Adjust reply length live per turn (`1=Terse` to `5=Deep Dive`), let the model choose among teaching personas (`Dev`, `Phil`, or custom JSON personas) with word-boundary keyword fallback, and run interactive 1-question-at-a-time quizzes.
- **Knowledge persistence & spaced repetition**: Auto-fork unrelated tangents onto fresh backend threads with one-click undo, persist atomic split sessions on disk, export session-owned Markdown lesson notes (merge-on-save), and schedule reviews on a spaced-repetition ladder.

---

## 2. Prompt to Recreate From Scratch

If feeding this spec to an AI coding agent, use:

> Build **Prof** using Go + Wails v2 (frameless Windows desktop app) and React + TypeScript + Vite + Tailwind CSS following every schema, UI row, engine/runner contract, safety guard, protocol marker, and window behavior defined in Sections 3–8 of `SPEC.md`. Verify with `npm run build`, `go test -count=1 ./...`, and `wails build -s`.

---

## 3. Layout & Responsive Rules

### Desktop Window Chrome (`main.go`)
- Frameless window (`460×840`, min `360×540`), docked `16px` from the active screen's left or right edge (`DockWindow`).
- Enforce single-instance behavior via `options.SingleInstanceLock` (focusing/restoring the existing window on second launch).
- Surface startup/store initialization errors via native `MessageBoxW` instead of ignoring constructor errors.
- Dark default splash background (`#000000`) to avoid bright flashes on OLED displays.

### Vertical Stack (Top to Bottom)
1. **Row 1 — Slim Frameless Title Bar (`drag-region`)**
   - Left (`no-drag`): Sidebar toggle button + active Prof indicator dot & name (title hidden below `720px`).
   - Right (`no-drag`):
     - Above `720px` (landscape): inline icon buttons for `Quiz Session`, `Save Lesson`, `Ghost Mode`, `Always on Top`, `Cycle Theme`, `Settings`.
     - Below `720px` (vertical): collapse those actions into a single `⋮` popover dropdown menu with click-away & `Escape` dismissal.
     - Always visible: `Minimize`, `Maximize/Restore`, `Close`.
2. **Row 2 — Dedicated Full-Width Session Tab Strip**
   - Occupies 100% of the window width with ultra-thin horizontal scrollbar (`3px`) and `+` button so 4+ tabs stay accessible in narrow vertical view.
3. **Row 3 — Visibility & Length Control Bar** *(toggleable in Settings)*
   - `Ghost ON/OFF` toggle pill
   - `Idle` opacity slider (`5%–100%`) with numeric `%` readout
   - `Len` reply-length slider (`1–5` snapped stops: `Terse`, `Brief`, `Balanced`, `Detailed`, `Deep`)
   - Active Agent/Model pill (opens Settings)
   - Quick Dock toggle (`Left` / `Right`)
4. **Row 4 — Main Workspace (`Sidebar` + `Chat` + `Composer`)**
   - **Responsive Sidebar**:
     - Auto-opens when crossing `< 860px` → `>= 860px`; auto-closes when crossing `>= 860px` → `< 860px` (preserving manual toggles within either regime).
     - Below `720px`, renders as an overlay drawer (`z-30`) with translucent backdrop instead of squeezing the chat pane.
     - Contains active sessions (with pulsing amber indicator while generating), collapsible archived sessions, a **Due for review** section with badge when `reviews.json` has due lessons, searchable saved lessons (`Quiz` on click + `Resume` button + next review date), `INDEX.md` button, and `Folder` button.
   - **Chat Stream**:
     - Persists user + pending assistant messages immediately on `Ask()` (`AskAck`) and streams chunks/thoughts/tool chips/usage via Wails `prof:event` and `prof:done` events.
     - Sanitizes half-written streaming protocol markers in the UI (`frontend/src/streaming.ts`: hold back incomplete `<!--`, strip `<!--prof...-->`, hide open ```` ```correction ```` fences, show `"📜 writing lesson note..."` for open `<<<LESSON`).
     - Renders `note` entries (e.g., `"↳ moved to its own tab"` with `Undo` button), `Undo fork` banner on forked tabs, collapsible `Thinking notes`, tool chips (`🛡️ blocked: ...` on guard rejections), `Retry` button on failed turns, `Correction corner` cards pinned beneath user messages, `DOMPurify`-sanitized `marked` + `highlight.js` + strict (`securityLevel: 'strict'`) zoomable `mermaid` diagrams, and `Quiz Score: X / Y` badges with `Again` / `Good` / `Easy` idempotent override buttons.
   - **Composer**:
     - Persona dropdown (`Auto Prof` + loaded personas — **Dev**, **Phil** [Chidi Anagonye-inspired ethics & philosophy], and **Ric** [poetics & lyrics])
     - `Aside` toggle (forces a manual forked tab via `Side()`), `Clip` button (`CF_UNICODETEXT` clipboard explain), and persona-aware mode chips (`ELI5`, `Deeper`, `Diagram it`, `Example`, `Cheat sheet`, `Lab` / `Thought Exp.` / `Reflect`, `Quiz`)
     - Multi-line textarea (`Enter` submits, `Shift+Enter` inserts newline), with Send morphing into a red `Stop` button that cancels only the active session (`StopAsk(sessionId)`), plus an engine status indicator (`<Agent> · ACP` vs `⚠ one-shot (guard off)`).
   - **Settings Modal**:
     - **Agent & Model**: Active ACP Agent selector (`PATH` availability indicator + description), **Edit agents.json** button, **Refresh** button, Active Model dropdown (`<Agent> Default` + discovered/preset models + custom model ID input), and Reasoning effort controls (disabled with hint when agent `effortConfigId` is empty).
     - Read-only `Lessons Folder` path paired with a `"Choose..."` button invoking native `runtime.OpenDirectoryDialog` (`PickLessonsDir`), `"Edit profs.json"`, `"Lessons Folder"`, and `"Restart AI Backend"` (`RestartBackend`).

---

## 4. Ghost Mode & Window Behavior (`internal/window/` + `App.tsx`)

- **HWND Lookup**: Enumerate top-level visible windows matching `os.Getpid()` (`EnumWindows` + `GetWindowThreadProcessId` + `IsWindowVisible`), falling back to `FindWindowW` by title. Never mutate another process's window.
- **Opacity Engine**: Apply/remove `WS_EX_LAYERED` + `LWA_ALPHA` via `user32.dll`. Strip `WS_EX_LAYERED` at `>= 0.995` opacity for crisp native rendering. Smoothly interpolate opacity over ~130ms.
- **Visibility Rule**:
  - `stayVisible = pointerInside || windowFocused || settingsOpen || !ghostMode`
  - `windowFocused` tracks `window` `focus`/`blur` events (`Alt+Tab` restores `activeOpacity` immediately without touching the mouse).
  - Fade to `ghostOpacity` runs after `fadeDelayMs` only when `!pointerInside && !windowFocused && !settingsOpen`.

---

## 5. Themes & Styling

Support three CSS-variable themes (`light`, `dark`, `black`):
- **Warm Light** (`.root`): `#f7f4ee` app, `#efeae0` sidebar, `#ffffff` cards
- **Slate Dark** (`.dark`): `#0f172a` app, `#111827` sidebar, `#1e293b` cards
- **Pure Black / OLED** (`.black`): `#000000` app, `#070707` sidebar, `#0e0e0e` cards

Custom thin scrollbars (`5px` standard, `3px` horizontal strips) and styled range sliders must inherit theme variables cleanly.

---

## 6. Data Schemas & Persistence (`~/.prof-app/`)

All JSON writes use `writeAtomic` (write `<path>.tmp`, then `os.Rename`). Constructor/read errors on non-missing files fail loudly instead of silently resetting state.

### `settings.json`
```json
{
  "theme": "dark",
  "ghostMode": true,
  "ghostOpacity": 0.22,
  "activeOpacity": 1.0,
  "fadeDelayMs": 500,
  "showVisibilityBar": true,
  "alwaysOnTop": true,
  "agent": "agy",
  "model": "",
  "agentModels": {},
  "effort": "",
  "autoFork": true,
  "defaultProfId": "auto",
  "lessonsDir": "~/Documents/Prof/lessons (or existing C:\\Notes\\lessons)",
  "dockSide": "right",
  "fontScale": 1.0,
  "replyLength": 3
}
```
- Defense in depth: `SaveSettings` preserves `prev.LessonsDir`; only `PickLessonsDir()` (`runtime.OpenDirectoryDialog`) changes `LessonsDir`.

### `agents.json`
Array of ACP agent definitions (`id`, `name`, `description`, `command`, `args[]`, optional `env{}`, `modelsCommand`, `modelsArgs[]`, `effortConfigId`, `presets[]`). Seeded on first run with `agy`, `claude` (`claude-code-acp` / `claude-agent-acp`), `copilot`, and `gemini`. `AgentStore.Reload()` re-reads edits without restarting the app, and `ResolveAgentCommand()` locates executables on `PATH` (resolving `claude-agent-acp` / `claude-code-acp` aliases for `claude`).

### `profs.json`
Array of personas with `id`, `name`, `title`, `accent`, `description`, `keywords[]`, and `systemHint`. `ProfStore.Detect(prompt)` scores case-insensitive **word-boundary** keyword matches (`(?:^|[^a-z0-9_])kw(?:$|[^a-z0-9_])`) so substrings like `"go"` inside `"good"` never misfire.

### `sessions/index.json` & `sessions/<id>.json`
- Split persistence: `sessions/index.json` holds `SessionMeta[]` (tab list/order without messages), and each `sessions/<id>.json` holds one full `Session` (`id`, `title`, `profId`, `agentId`, `conversationId`, `seed`, `primed`, `routeFrom`, `lessonSlug`, `tags[]`, `archived`, `createdAt`, `updatedAt`, `messages[]`).
- Each `Message` holds `id`, `role` (`user` | `assistant` | `note`), `content`, `thought`, `corrections[]`, `tools[]` (`id`, `title`, `kind`, `status`, `verdict`), `review { score, of, quality }`, `error`, `forkId`, and `timestamp`.
- Per-session mutexes protect concurrent tab turns; `Get()` returns a deep copy; legacy `sessions.json` is migrated cleanly on first load without deleting the legacy file.

### `reviews.json` & Lessons (`<lessonsDir>/`)
- `LessonStore.Read(slug)` validates `filepath.Base(slug) == slug` (rejecting `.`, `..`, empty, and separators).
- First save allocates a unique slug (`<slug>`, `<slug>-2`, ...); re-saving from a session with `Session.LessonSlug` set updates that owned file (merge-on-save prompt includes the previous note).
- `reviews.json` maps `slug -> { step, next (YYYY-MM-DD), history[] }` over ladder `[1, 3, 7, 16, 35, 90, 180]` days:
  - First save schedules `today + 1`.
  - `AutoQuality(score, of)`: `>= 0.9` → `easy` (`step + 2`), `>= 0.6` → `good` (`step + 1`), else `again` (`step = 0`).
  - Auto-grade triggers only when `mode == "review"` (`ReviewLesson`); `GradeRecord` stores `source` (review session ID) and `stepBefore` so overrides or retries from the same session replace rather than stack.
  - `RebuildIndex()` writes `INDEX.md` atomically with the populated `Next review` column.

---

## 7. Engine, Concurrency, Safety Guard & `[prof-app]` Protocol

### Engine & Concurrency (`internal/ai/` + `runner.go`)
- **`Engine` interface**: `Start`, `IsLive`, `NewThread`, `LoadThread`, `Configure`, `Prompt`, `Cancel`, `OnEvent`, `Close`, plus optional `ModelLister` and `ThreadIDResolver` interfaces.
  - **Primary (`ACP` via `ACPConfig`)**: Long-lived stdio JSON-RPC 2.0 client (`bufio.NewReaderSize(r, 1<<20)` with `ReadBytes('\n')`) driven by the active `agents.json` entry (`command`, `args`, `env`, `effortConfigId`), `startAttempt` single-flight booting with an independent 30s timeout, in-memory `live` thread map guarded by process generation `gen`, warm spare thread, 3× retries on transient `session/new` & `session/load` errors, replay suppression during `session/load`, model discovery (`ModelsCommand` via `ParseModelListOutput`, live ACP `session/new` `availableModels`, or `Presets`), digest-seed fallback (`last ~12 messages`) when `session/load` fails or when a session switches agents (`ensureThreadForAgent`), and Windows `KILL_ON_JOB_CLOSE` Job Object cleanup.
  - **Hot-Swap Lifecycle (`app.go`)**: `managedEngine` refcounts active turns (`acquireEngine` / `releaseEngine`). Changing `settings.Agent` calls `swapEngine()` to start the new ACP engine immediately while deferring `Close()` on the retired engine until its in-flight turns complete.
  - **Fallback (`AgyOneShot`)**: Used when the active agent is `agy`; spawns `agy --output-format json --sandbox --mode plan [--conversation <id>] [--model <id>] [--effort <level>]` in `%TEMP%\prof-playground` (`cmd.WaitDelay = 3s` + Job Object), implements `ThreadIDResolver.LastConversationID(threadID)`, and scans from the last line / `json.Decoder` for `AgyResult`.
- **Per-session runner**: `Ask()` persists user + pending assistant messages before any backend call, enqueues the turn on `runner[sessionID]`, and returns `AskAck` immediately. Events flow through an unbounded per-turn `eventQueue` (with a 1-slot coalescing `notify` doorbell and complete drain on `<-promptDone`), batching chunks/thoughts every ~60ms over `runtime.EventsEmit(ctx, "prof:event", ...)` and finalizing with `"prof:done"` (including `engineMode`, `agentId`, `agentName`, and `warning`). `StopAsk(sessionID)` clears the queue and cancels only that session.
- **Safety Guard (`internal/ai/guard.go`)**: Fail-closed read-only allowlist handling ACP `session/request_permission` in Go — caches `rawInput` per `ToolCallID` from `session/update`, inspects `commandFrom(rawInput)` without trusting `title` prose, allows only `read`/`search`/`fetch`/`think`/`switch_mode` and provably read-only commands (`CheckCommand`: safe verbs, benign redirects like `2>&1`/`>$null`, read-only `git`/`gh` subcommands without `-c`/`--output`/file-writing flags, version checks), and rejects everything else (`delete`, `edit`/`write`, method/static calls, redirects, path invocations, unknown kinds). `PickPermissionOption` never selects `allow_always` and never falls back to `options[0]`, returning `""` (`cancelled`) when no safe option exists.
- **Daily Logs**: Append process start/exit, stderr lines, permission verdicts, and turn timings to `%LOCALAPPDATA%\prof\logs\prof-YYYY-MM-DD.log`.

### `[prof-app]` Prompt & Markers (`skills/embed.go` + `internal/protocol/parser.go`)
- Embed `skills/prof/SKILL.md` and `skills/prof/app-protocol.md` via `//go:embed`.
- **Prime once per thread**: When `!sess.Primed` (first turn, fork, or resume), inline the embedded skill/protocol, available personas, and optional hidden `sess.Seed`. On subsequent turns, send only the thin `[prof-app]` header + `replyLength` directive + optional mode + `Student: <text>`.
- Every assistant response is parsed authoritatively once in Go upon turn completion:
  1. Metadata: `<!--prof {"topic":"...","relation":"same|side|new","tags":["..."],"prof":"dev|phil"}-->`
     - On a session's first answer (or `relation == "new"`), adopt `Meta.Prof` if valid, else fall back to `ProfStore.Detect`.
     - If `relation` is `"side"` or `"new"`, `autoFork` is enabled, the session already has prior messages, and mode is not `Quiz`/`review`, fork into a new tab with a **fresh** `ConversationID: ""`, `Primed: false`, `RouteFrom: parent.ID`, carried `Seed` context, and an undoable `"↳ moved to its own tab"` note in the parent.
  2. Corrections: fenced ` ```correction ` blocks stripped from body and pinned below the user bubble.
  3. Diagrams: fenced ` ```mermaid ` blocks.
  4. Lesson export: `<<<LESSON\n...\nLESSON>>>` saved via `SaveForSession` and linked to `Session.LessonSlug`.
  5. Quiz score: `<!--prof-review {"score":2,"of":3}-->` parsed into `Message.Review` and auto-graded into `reviews.json` if linked to a lesson.

---

## 8. Real-Time Reply Length Directives

Every turn injects the active `replyLength` (`1–5`) into the prompt with an explicit *"override earlier turns"* rule so sliding `Len` after turn 1 immediately governs turn 2 inside a resumed conversation:
- `1` (**Terse**): 2–4 crisp lines only, no tables/diagrams/labs.
- `2` (**Brief**): Short core idea + 1 compact example/gotcha (< ~120 words).
- `3` (**Balanced**): Standard structured Prof sections, concise.
- `4` (**Detailed**): Full explanation, Quick Uses table, Mermaid diagram, Gotchas.
- `5` (**Deep Dive**): Exhaustive internals, edge cases, diagram, lab/thought experiment, study path.
