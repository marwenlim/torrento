# Implementation Plan: Pause Torrent

**Branch**: `003-pause-torrent` | **Date**: 2026-12-30 | **Spec**: [spec.md](./spec.md)

**Note**: This template is filled in by the `/speckit.plan` command; its definition describes the execution workflow.

## Summary

**Primary requirement:** Replace the text "Pause" / "Resume" buttons on each
torrent row with icon buttons — a "||" (pause) glyph shown only for
`Downloading` items and a "▶" (play) glyph shown only for `Paused` items.
Clicking the "||" pauses the download with no confirmation; clicking "▶" resumes
from the last progress point. No multi-select, no confirmation dialog, no new
backend behavior.

**Technical approach:** This is a **frontend-only** change. The domain
`DownloadQueue.Pause` / `Resume` methods, the `QueueService.Pause` / `Resume`
Wails adapters, and the generated `Pause` / `Resume` bindings **already exist**
(and are covered by the `TestPauseResume` BDD suite). The single change is in
`frontend/src/components/QueueItemRow.svelte`: swap the two text buttons for
inline-SVG icon buttons (mirroring the existing trash-bin delete icon), keep the
`aria-label`s, and keep the same `Pause(item.ID)` / `Resume(item.ID)` handlers.
State-aware visibility (US3) and the double-click no-op (FR-009) fall out of the
existing status-driven `{#if}` branching and the `queue:update` event.
Persistence of the paused state across restarts is **explicitly out of scope**
(FR-011, deferred to a future feature). No new dependencies, no new Go code, no
new BDD suite (the use case is unchanged — see Constitution Check, principle VI).

## Technical Context

**Language/Version**: Go 1.26 (backend / domain / use-cases / BDD — untouched for
this feature), Svelte 5 + TypeScript 5.9 (frontend — the only layer changed),
built with Vite 8.

**Primary Dependencies**: Wails3 `v3.2.0`, `@wailsio/runtime` `v3.2.0`,
Svelte 5, Vite 8. **No new dependencies** — the "||" and "▶" icons are inline SVG
(no icon library, per constitution principle V), exactly like the existing
trash-bin delete icon.

**Storage**: In-session memory only. No persistence, no database. Per FR-011
(2026-12-30 clarification), persistence of the Paused state across app restarts
is **out of scope** — the queue (including paused items) may be lost on restart.

**Testing**: BDD only — the `Pause` / `Resume` use cases are **unchanged** and
already covered by `TestPauseResume` in `service_test.go`. No new or changed use
case ⇒ no new BDD suite is required (constitution principle VI applies to new or
changed use cases). No unit or e2e tests (principle VI). UI behavior is validated
manually via `quickstart.md`.

**Target Platform**: Desktop — macOS primary. Single-user, single instance.

**Project Type**: desktop-app (Wails3 shell wrapping Go backend + Svelte webview).

**Performance Goals**: The icon buttons trigger the same in-memory
`Pause` / `Resume` calls as before (O(n) scan of a few hundred items). No new
measurable concern. UI feedback under ~200ms (the existing `queue:update`
refresh path).

**Constraints**: Minimal dependencies (constitution V) — inline SVG, no icon
library; confirmation dialog MUST NOT appear (FR-002, FR-005); multi-select MUST
NOT be introduced (FR-007); each pause/resume targets a single torrent
independently (FR-012); persistence out of scope (FR-011).

**Scale/Scope**: One user, one app instance, queue of up to a few hundred
items. One component file changed (`QueueItemRow.svelte`); no other file
required.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-checked after Phase 1 design — still passing.*

| Principle | Status | Justification |
|-----------|--------|---------------|
| I. Clean Code | Pass | The two icon buttons reuse the existing `onPause` / `onResume` handlers; SVGs mirror the existing trash-bin pattern; no dead code; `gofmt` / `go vet` / `svelte-check` / `tsc` gates still apply (frontend-only change). |
| II. Clean Architecture | Pass | No Go changes. The frontend reaches Go **only** through the existing `Pause` / `Resume` bindings (`frontend/src/lib/wails/index.ts`). No UI type leaks into the backend; no new binding. |
| III. Simple UX | Pass | Each row surfaces one obvious action for its state (pause when downloading, resume when paused). No confirmation (FR-002/FR-005); immediate feedback via the status badge swap; no multi-select. |
| IV. Responsive Design | Pass | The icon buttons are inline elements that reflow with the row (same pattern as the existing trash-bin icon); no layout change at any window size. |
| V. Minimal Dependencies | Pass | Zero new dependencies — "||" and "▶" are inline SVG glyphs, consistent with the existing trash-bin icon. |
| VI. BDD Tests (NON-NEGOTIABLE) | Pass | The `Pause` / `Resume` use cases are **unchanged** at the domain layer, so the existing `TestPauseResume` suite already satisfies principle VI. No new or changed use case ⇒ no new suite is required. No non-BDD tests are added. |

**Result: PASS — no violations, no Complexity Tracking required.**

## Project Structure

### Documentation (this feature)

```text
specs/003-pause-torrent/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output
│   └── ui-pause-icon-contract.md
└── tasks.md             # Phase 2 output (NOT created by /speckit.plan)
```

### Source Code (repository root)

```text
.                                # Wails3 desktop app root (module: torrento)
├── main.go                      # Wails entry point (unchanged)
├── internal/
│   ├── domain/queue/
│   │   ├── item.go             # QueueItem, Status enum (unchanged)
│   │   ├── service.go          # Pause / Resume already exist (UNCHANGED)
│   │   └── service_test.go     # TestPauseResume already covers Pause/Resume (UNCHANGED)
│   └── torrent/
│       ├── bencode.go
│       └── torrent.go
├── app/
│   └── queueservice.go         # QueueService.Pause / Resume already exist (UNCHANGED)
└── frontend/
    ├── bindings/               # Pause / Resume bindings already generated (UNCHANGED)
    └── src/
        ├── App.svelte
        ├── pages/
        │   └── QueuePage.svelte        # unchanged (rows already render with status)
        ├── components/
        │   ├── QueueList.svelte        # unchanged
        │   ├── QueueItemRow.svelte     # CHANGED: text "Pause"/"Resume" → inline SVG "||"/"▶"
        │   ├── ConfirmDeleteDialog.svelte # unchanged (belongs to 002)
        │   └── AddTorrentButton.svelte  # unchanged
        └── lib/
            └── wails/          # Pause / Resume already re-exported (UNCHANGED)
```

**Structure Decision**: No new project, no new top-level directory, no new
component. Exactly one file changes — `frontend/src/components/QueueItemRow.svelte`
— swapping the two text buttons for inline-SVG icon buttons. The backend
(domain, Wails service, generated bindings) and the BDD test file are untouched
because the `Pause` / `Resume` use cases already exist. This is the minimal
change consistent with the constitution's "fewest abstractions" principle (I).

## Complexity Tracking

> No Constitution Check violations. No complexity justifications required.
