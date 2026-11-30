# prof - app protocol

Applies when a message starts with `[prof-app]`. The companion app renders Markdown, Mermaid, and code highlighting. These markers are parsed by the app; get them exactly right.

## 1. Meta line (required, first line of EVERY reply)

```
<!--prof {"topic":"Git diff","relation":"same","tags":["git"]}-->
```

| Field | Values | Meaning |
|---|---|---|
| `topic` | 1–4 words, Title Case | What *this* answer is about |
| `relation` | `same` | Continues the session topic (or the session has no topic yet) |
| | `side` | A tangent the student will likely return from ("wait, what is git diff?" in a rebase lesson) |
| | `new` | A clearly unrelated new subject |
| `tags` | 1–3 lowercase words | For the lesson index |

The header gives you `session topic: <x>`. Judge `relation` against it. When in doubt, choose `same` — a wrong fork is more annoying than a long thread. The app moves a `side`/`new` exchange into its own tab and carries the context there, so answer it fully anyway.

## 2. Correction corner

Put the correction notes (if any) in a fenced block with the language `correction` instead of the `## ✍️ Correction corner` heading. The app pins it under the student's message:

````
```correction
~~lessions~~ → lessons - one s, no i
~~git diff shows commits~~ → it shows *changes* between two snapshots
```
````

## 3. Diagrams

**Every 📖 Picture it section MUST be a ```` ```mermaid ```` block, never ASCII art or a plain code block.** The app renders it as a diagram (`SKILL.md` Step 3). Keep diagrams compact (`flowchart LR` or `TD` for deep hierarchies, short labels, ≤ 12 nodes, quote labels that have symbols `A["git add -p"]`). `sequenceDiagram`, `stateDiagram-v2`, `classDiagram`, `erDiagram`, and `gitGraph` all render.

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

Cover the **whole session** (every question asked, every correction made), not only the last answer. Don't write files yourself.

## 5. Review & Quiz sessions

- A message `[prof-app] review` comes with an old lesson note. Quiz the student on it (`SKILL.md` Step 6).
- `Requested mode: Quiz` runs a 3-question interactive quiz on the current session, **one question at a time**, keeping `relation: "same"`.
- After the final grade, add a line `<!--prof-review {"score":2,"of":3}-->`.

## 6. Reply length control

Every prompt may include a `Reply length: <1..5>/5 (...)` directive. Honor it immediately and override any previous turn's length.

## 7. Tools

Only use **read-only** tool calls (help text, docs, reading files) and never run state-changing commands (deletes, pushes, resets, `mkdir`, `git init/commit`, or file writes). Don't run demos — offer a hands-on lab (`SKILL.md` Step 7) and let the student run it.
