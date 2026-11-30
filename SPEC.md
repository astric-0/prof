# Prof — Architectural Specification & Recreation Blueprint

> This document is written so an engineer or AI coding agent can recreate **Prof** from scratch in Go + Wails + React (or adapt it to any other stack) with full behavioral fidelity.

---

## 1. Product Goal

Build a lightweight, always-on-top desktop AI tutor designed to live quietly on the edge of a developer's or thinker's screen:
- **Zero-friction sidekick**: Docks vertically along the left or right edge (`460×840`, min `360×540`), while expanding cleanly into a full landscape layout (`>= 860px` wide).
- **Non-intrusive presence (Ghost Mode)**: Fades to a configurable idle opacity (`5%–100%`) when both unfocused and unhovered, and immediately wakes to active opacity (`40%–100%`) on **mouse enter OR OS window focus (`Alt+Tab`)**.
- **Real-time depth & persona control**: Adjust reply length live per turn (`1=Terse` to `5=Deep Dive`), switch teaching personas (`Dev`, `Phil`, or custom JSON personas), and run interactive 1-question-at-a-time quizzes.
- **Knowledge persistence**: Auto-fork unrelated tangents into separate tabs, preserve warm session history on disk, and export structured Markdown lesson notes with a self-updating `INDEX.md`.

---

## 2. Prompt to Recreate From Scratch

If feeding this spec to an AI coding agent, use:

> Build **Prof** using Go + Wails v2 (frameless Windows desktop app) and React + TypeScript + Vite + Tailwind CSS following every schema, UI row, protocol marker, and window behavior defined in Sections 3–8 of `SPEC.md`. Verify with `npm run build`, `go test ./...`, and `wails build`.

---

## 3. Layout & Responsive Rules

### Desktop Window Chrome (`main.go`)
- Frameless window (`460×840`, min `360×540`), docked `16px` from the active screen's left or right edge (`DockWindow`).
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
   - Active Model pill (opens Settings)
   - Quick Dock toggle (`Left` / `Right`)
4. **Row 4 — Main Workspace (`Sidebar` + `Chat` + `Composer`)**
   - **Responsive Sidebar**:
     - Auto-opens when crossing `< 860px` → `>= 860px`; auto-closes when crossing `>= 860px` → `< 860px` (preserving manual toggles within either regime).
     - Below `720px`, renders as an overlay drawer (`z-30`) with translucent backdrop instead of squeezing the chat pane.
     - Contains active sessions, collapsible archived sessions, searchable saved lessons (click to launch a review quiz), `INDEX.md` button, and `Folder` button.
   - **Chat Stream**:
     - Optimistically appends the user's message immediately on submit plus a pulsing `"<Prof> is thinking..."` card (with inline `Stop` button) until the AI returns or is cancelled via `StopAsk()`.
     - Pins `Correction corner` cards directly beneath the corresponding user message.
     - Renders assistant Markdown with `marked`, `highlight.js`, zoomable `mermaid` diagrams (click to inspect in a modal), and `Quiz Score: X / Y` badges.
   - **Composer**:
     - Persona dropdown (`Auto Prof` + loaded personas — **Dev** and **Phil** [Chidi Anagonye-inspired ethics & philosophy])
     - Mode chips: `ELI5`, `Deeper`, `Diagram it`, `Example`, `Cheat sheet`, `Lab`, `Quiz`
     - Multi-line textarea (`Enter` submits, `Shift+Enter` inserts newline), with Send morphing into a red `Stop` button while generating.

---

## 4. Ghost Mode & Window Behavior (`internal/window/ghost.go` + `App.tsx`)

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

## 6. Data Schemas (`~/.prof-app/`)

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
  "model": "",
  "effort": "",
  "autoFork": true,
  "defaultProfId": "auto",
  "lessonsDir": "C:\\Notes\\lessons",
  "dockSide": "right",
  "fontScale": 1.0,
  "replyLength": 3
}
```

### `profs.json`
Array of personas with `id`, `name`, `title`, `accent`, `description`, `keywords[]`, and `systemHint`. `ProfStore.Detect(prompt)` scores case-insensitive keyword hits and defaults to the first persona (`dev`) on ties.

### `sessions.json`
Array of `Session` objects (`id`, `title`, `profId`, `conversationId`, `tags[]`, `archived`, `createdAt`, `updatedAt`, `messages[]`), where each `Message` holds `id`, `role`, `content`, `corrections[]`, `review { score, of }`, and `timestamp`.

---

## 7. `[prof-app]` Wire Protocol (`internal/protocol/parser.go`)

Prompts are tagged with `[prof-app]` and must be piped via **stdin** to the AI backend (`agy --output-format json [--conversation <id>] [--model <id>] [--effort <level>]`) to avoid shell quote splitting.

Every assistant response uses:
1. Line 1 metadata: `<!--prof {"topic":"...","relation":"same|side|new","tags":["..."]}-->`
   - If `relation` is `"side"` or `"new"`, `autoFork` is enabled, the session already has messages, and mode is not `Quiz`/`review`, fork the exchange into a new session tab (`new` re-runs persona detection).
2. Optional corrections block: fenced ` ```correction ` block stripped from body and pinned below the user bubble.
3. Diagrams: fenced ` ```mermaid ` blocks.
4. Lesson export (when requested): `<<<LESSON\n...\nLESSON>>>` saved to `<lessonsDir>/<slug>.md` (never overwriting a different topic) and rebuilding `INDEX.md`.
5. Quiz completion score: `<!--prof-review {"score":2,"of":3}-->` parsed into `Message.Review`.

---

## 8. Real-Time Reply Length Directives

Every turn injects the active `replyLength` (`1–5`) into the prompt with an explicit *"Override any previous turn's length"* rule so sliding `Len` after turn 1 immediately governs turn 2 inside a resumed conversation:
- `1` (**Terse**): 2–4 crisp lines only, no tables/diagrams/labs.
- `2` (**Brief**): Short core idea + 1 compact example/gotcha (< ~120 words).
- `3` (**Balanced**): Standard structured Prof sections, concise.
- `4` (**Detailed**): Full explanation, Quick Uses table, Mermaid diagram, Gotchas.
- `5` (**Deep Dive**): Exhaustive internals, edge cases, diagram, lab/thought experiment, study path.
