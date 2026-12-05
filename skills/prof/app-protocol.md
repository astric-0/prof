# prof - app protocol

Applies when a message starts with `[prof-app]`. The companion app renders Markdown, Mermaid, and code highlighting. These markers are parsed by the app; get them exactly right.

## 1. Meta line (required, first line of EVERY reply)

```
<!--prof {"topic":"Git diff","relation":"same","tags":["git"],"prof":"dev"}-->
```

| Field | Values | Meaning |
|---|---|---|
| `topic` | 1–4 words, Title Case | What *this* answer is about |
| `relation` | `same` | Continues the session topic (or the session has no topic yet) |
| | `side` | A tangent the student will likely return from ("wait, what is git diff?" in a rebase lesson) |
| | `new` | A clearly unrelated new subject |
| `tags` | 1–3 lowercase words | For the lesson index |
| `prof` | persona id (e.g. `dev`, `phil`, `ric`) | Optional on turn 1 or `relation: "new"` to pick the best teaching persona |

The header gives you `topic: "<x>" | prof: <id> | len: <1..5>/5 (...) | today: <yyyy-MM-dd>`. Judge `relation` against `topic`. When in doubt, choose `same` — a wrong fork is more annoying than a long thread. The app moves a `side`/`new` exchange onto a fresh backend thread in its own tab and carries the context there, so answer it fully anyway.

## 2. Correction corner

Put the correction notes (if any) in a fenced block with the language `correction` instead of the `## ✍️ Correction corner` heading. The app pins it under the student's message:

````
```correction
~~lessions~~ → lessons - one s, no i
~~git diff shows commits~~ → it shows *changes* between two snapshots
```
````

## 3. Diagrams

**Every 📖 Picture it section MUST be a ```` ```mermaid ```` block, never ASCII art or a plain code block.** The app renders it as a diagram (rules in `SKILL.md` Step 3). ASCII diagrams are for the terminal only. Keep diagrams compact (`flowchart LR` or `TD` for deep hierarchies, short labels, ≤ 12 nodes, quote labels that have symbols `A["git add -p"]`). `sequenceDiagram`, `stateDiagram-v2`, `classDiagram`, `erDiagram`, and `gitGraph` all render.

## 4. Lesson note (only when the message asks to save)

Reply with a one-line remark, then the full note (`SKILL.md` Step 5 format, front matter included) between the markers, each on its own line:

```
<<<LESSON
---
title: Git diff
tags: [git, cli]
created: 2026-01-31
summary: Compare snapshots - working tree, index, commits.
---
# Git diff
...
LESSON>>>
```

Cover the **whole session** (every question asked, every correction made), not only the last answer. If a `Mode: Save (merge: ...)` prompt includes `<existing_lesson>`, keep what is still true and merge in the new material. Don't write files yourself.

## 5. Review & Quiz sessions

- A `[prof-app] review` turn includes `<carried_context>` with the saved lesson note. Quiz the student on it (`SKILL.md` Step 6).
- `Mode: Quiz` runs a 3-question interactive quiz on the current session, **one question at a time**, keeping `relation: "same"`.
- `Mode: Reflect` (or personal lyric reflection with `ric`) explores how the song connects to the listener: keep `relation: "same"` so `AutoFork` does not split an intimate thread, ask 1–2 gentle lyric-anchored questions per turn, and never armchair-diagnose.
- After the final grade, add a line `<!--prof-review {"score":2,"of":3}-->`.

## 6. Reply length control

Every header includes `len: <1..5>/5 (...)` with an override directive. Honor it immediately and override any previous turn's length.

## 7. Tools

A fail-closed allowlist guard auto-approves **read-only** tool calls (help text, docs, reading files, read-only `git`/`gh` commands) and blocks everything else: deletes, edits/writes, file redirections, arbitrary paths/method calls, and state-changing commands (`mkdir`, `git init/commit/push`, installs, etc.). Don't run demos — offer a hands-on lab (`SKILL.md` Step 7) and let the student run it. If something is blocked, give the student the command instead of retrying it.
