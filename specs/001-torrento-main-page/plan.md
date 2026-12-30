# Implementation Plan: Torrento Main Page (Download Queue)

**Branch**: `001-torrento-main-page` | **Date**: 2026-12-29 | **Spec**: [spec.md](./spec.md)

## Summary

**Primary requirement:** A single main page for "torrento", a desktop torrent downloader,
that shows the download **queue** — one row per torrent displaying its file name, status
(Queued / Downloading / Paused / Failed / Finished), and the **percentage of bytes
downloaded**. Finished items stay in the list. The user adds a download by clicking an
**"Add"** control that opens a **native `.torrent` file picker**. The UI uses a modern,
light theme with fun pastel colors.

**Technical approach:** A pure Go **domain + use-case layer** parses a selected `.torrent`
(file name + content "info hash" for duplicate detection) and owns the queue use cases
(add / pause / resume / retry / list, plus progress updates). That layer is exposed to a
**Svelte 5** frontend through **Wails3 generated bindings** plus a registered **progress
event** — the frontend never talks to Go any other way. The UI is a thin, responsive,
light/pastel presentation over those use cases. Per the constitution (principle VI) and
the user directive, the **only** automated tests are **one BDD scenario suite per main
use case** (Go, Given/When/Then); there are **no unit or e2e tests**. The actual torrent
download engine is assumed to exist (out of scope for this feature); this feature covers
the queue view, the add flow, and the in-session lifecycle.

## Technical Context

**Language/Version**: Go 1.26 (backend / domain / use-cases / BDD), Svelte 5 +
TypeScript 5.9 (frontend), built with Vite 8.

**Primary Dependencies**: Wails3 `v3.2.0` (desktop shell + Go↔JS bindings), `@wailsio/runtime`
`v3.2.0`, Svelte 5, Vite 8. Torrent `.torrent` parsing is done with a **minimal,
zero-dependency bencode decoder** (small internal component) and Go stdlib
`crypto/sha1` for the info hash — no heavy torrent/bittorrent library. Testing: Go stdlib
`testing` with a small local Given/When/Then runner (zero new test dependencies).

**Storage**: Local filesystem only — a user-chosen download folder, the selected `.torrent`
files, and an **in-session** queue. No database, no cross-restart persistence (out of
scope per spec).

**Testing**: BDD only — one Given/When/Then scenario suite per main use case at the Go
use-case layer. No unit tests, no e2e (per user directive; consistent with constitution
principle VI "BDD … and no other tests").

**Target Platform**: Desktop — macOS primary (developer host), Wails3 also targets Windows
and Linux. Single-user, single instance.

**Project Type**: desktop-app (Wails3 shell wrapping a Go backend and a Svelte webview).

**Performance Goals**: From the spec — add a `.torrent` to the queue within 10s
(SC-001); reflect a status/progress change on screen within 1s (SC-002). UI interaction
feedback under ~200ms. No throughput target (downloads are I/O-bound, not the app's).

**Constraints**: Minimal dependencies (constitution V); offline-capable UI (the download
network is separate from the UI); save-only on finish — **no auto-open / auto-run /
reveal** (FR-015); native `.torrent` picker; single-user.

**Scale/Scope**: One user, one app instance, a queue of up to a few hundred items, one
main screen. No multi-user, no server.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-checked after Phase 1 design — still passing.*

| Principle | Status | Justification |
|-----------|--------|---------------|
| I. Clean Code | Pass | Small, single-purpose Go functions; domain layer free of UI/framework types; no dead code. `gofmt`/`go vet`/`svelte-check`/`tsc` are the mechanical gates. |
| II. Clean Architecture | Pass | Strict inward dependency rule: `domain/queue` and `torrent` (pure Go, no Wails/Svelte imports) are adapted to the frontend by a thin Wails service layer; the frontend reaches Go **only** via generated bindings + registered events. BDD suites run against the pure use-case layer **without a running Wails window**. |
| III. Simple UX | Pass | One screen, one obvious primary action ("Add"); explicit empty/loading/error/progress states; immediate feedback. Accessibility (contrast, keyboard, semantics) is mandated here and verified manually. |
| IV. Responsive Design | Pass | Svelte layout reflows to any window size (flex/grid, relative units, in-container scroll); verified at min/max window sizes on target platforms. |
| V. Minimal Dependencies | Pass | Stack is the Wails3/Svelte/Vite defaults; BDD via Go stdlib (zero new test deps); `.torrent` parsing via a small hand-rolled bencode decoder + stdlib SHA-1, not a heavy library. Watch item: keep bencode minimal. |
| VI. BDD Tests (NON-NEGOTIABLE) | Pass | **One BDD scenario suite per main use case, and no other tests.** This **aligns** with the user's "no unit tests or e2e" directive. BDD suites target the Go use cases (the "main use cases"); the Svelte presentation layer carries **no** automated tests, which is justified because it is thin presentation over tested use cases and the user explicitly excluded unit/e2e — UX/responsiveness are instead covered by principles III/IV and checked manually. |

**Result: PASS — no violations, no Complexity Tracking required.**

## Project Structure

### Documentation (this feature)

```text
specs/001-torrento-main-page/
├── plan.md              # This file (/speckit.plan command output)
├── research.md          # Phase 0 output (/speckit.plan command)
├── data-model.md        # Phase 1 output (/speckit.plan command)
├── quickstart.md        # Phase 1 output (/speckit.plan command)
├── contracts/           # Phase 1 output (/speckit.plan command)
│   ├── go-queue-binding.md
│   └── ui-queue-contract.md
└── tasks.md             # Phase 2 output (/speckit.tasks command - NOT created by /speckit.plan)
```

### Source Code (repository root)

The repo is already a Wails3 app: Go at the root, a Svelte/Vite frontend, and
Wails-generated bindings under `frontend/bindings/`. The plan extends it with a clean,
layered layout — no new project type is introduced.

```text
.                                # Wails3 desktop app root (module: torrento)
├── main.go                      # Wails entry point: registers the queue service, wires the
│                                # progress event, opens the window
├── greetservice.go              # EXAMPLE only — replaced/removed when the queue service lands
├── internal/
│   ├── domain/queue/            # PURE domain + use-cases (NO Wails, NO Svelte imports)
│   │   ├── item.go             # QueueItem, Status enum, Progress
│   │   ├── service.go          # Add / Pause / Resume / Retry / List use cases
│   │   └── service_test.go     # BDD scenario suites — the ONLY test files
│   └── torrent/                # PURE: parse a .torrent -> {name, infoHash}
│       ├── bencode.go          # minimal bencode decoder (zero-dep)
│       └── torrent.go          # name + info-hash extraction (SHA-1 of the "info" dict)
├── app/                        # Wails service layer: adapts the pure domain to the frontend
│   └── queueservice.go         # thin adapter registered with Wails; emits progress events
├── frontend/
│   ├── bindings/               # Wails-generated Go<->JS (do NOT hand-edit; regenerated)
│   │   └── <module>/          # e.g. torrento/queueservice.ts once module is renamed
│   └── src/
│       ├── App.svelte
│       ├── pages/
│       │   └── QueuePage.svelte        # the main page
│       ├── components/
│       │   ├── QueueList.svelte
│       │   ├── QueueItemRow.svelte     # name + status + progress %
│       │   └── AddTorrentButton.svelte # opens the native .torrent picker
│       └── lib/
│           └── wails/                  # typed access to generated bindings + event subscription
```

**Structure Decision**: Single Wails3 desktop project (the repo's existing shape), with a
strict inward-dependency split — `internal/domain/queue` and `internal/torrent` are pure Go
(tested by BDD with no Wails window), `app/` is the only place that imports Wails and adapts
the domain to the frontend, and `frontend/` (Svelte) reaches Go exclusively through the
generated `bindings/` and registered events. This realizes constitution principle II
(Clean Architecture) and keeps the use cases independently testable. The Go module
(`changeme`) will be renamed to `torrento` so bindings generate under
`frontend/bindings/torrento/`.

## Complexity Tracking

> No Constitution Check violations, so no complexity justifications are required. The two
> deliberate tensions and how they stay inside the principles:

| Tension | Why within bounds | Simpler alternative rejected because |
|---------|-------------------|--------------------------------------|
| A bencode decoder for `.torrent` parsing | Needed to read name + info hash (not in stdlib); kept minimal and zero-dependency, satisfying principle V | A full bittorrent library would add heavy deps and pull the download engine into scope (out of scope) |
| No automated frontend tests | Justified under principle VI: the "main use cases" live in the tested Go layer; the frontend is thin presentation governed by principles III/IV | Adding frontend unit/e2e tests would violate the user directive and principle VI ("no other tests") |
