# Implementation Plan: Persist Queue

**Branch**: `004-persist-queue` | **Date**: 2026-12-30 | **Spec**: [spec.md](./spec.md)

**Note**: This template is filled in by the `/speckit.plan` command; its definition describes the execution workflow.

## Summary

**Primary requirement:** Persist the entire download queue (all items, statuses, progress, and download paths) to a local file on the device so that the queue is fully restored when the application is restarted. No external database, no network, no user action — save is automatic on every state change and at quit; load is automatic on startup.

**Technical approach:** Add a JSON-file persistence layer in the domain layer (`internal/domain/queue/`). A new `persistence.go` file provides `Save(path, items, version)` and `Load(path)` that read/write a single JSON file in the OS per-user config directory. The `QueueService` (in `app/`) orchestrates: on startup it calls `Load` and repopulates the in-memory queue; on every state-changing method (AddTorrent, Pause, Resume, Retry, Remove, UpdateProgress) it calls `Save`. Crash safety uses write-to-temp + atomic rename. A `formatVersion` field in the JSON enables FR-011's "discard on mismatch" behavior. No new external dependencies — `encoding/json` and `os` are stdlib. **Quit-save:** `main.go` registers a shutdown hook (a Wails application-lifecycle event, or `signal.Notify` for `SIGINT`/`SIGTERM` in dev mode) that calls `queue.Save()` exactly once before the process exits.

## Technical Context

**Language/Version**: Go 1.26 (backend / domain / persistence / BDD tests), Svelte 5 + TypeScript 5.9 (frontend — minimal change: call `List()` on mount already works, no new binding needed for the load path; the save path is server-side only).

**Primary Dependencies**: Wails3 `v3.2.0`, Svelte 5, Vite 8. **No new dependencies** — persistence uses Go stdlib `encoding/json`, `os`, `path/filepath`, and `sync`.

**Storage**: A single JSON file in the OS per-user config directory (e.g., `~/Library/Application Support/torrento/queue.json` on macOS, `%APPDATA%/torrento/queue.json` on Windows, `~/.config/torrento/queue.json` on Linux). The file is human-inspectable and requires no external database or service (FR-005). Crash safety is achieved via write-to-temp + `os.Rename` (atomic on most platforms).

**Testing**: BDD only (constitution principle VI). New BDD suites in `service_test.go` for the persistence use cases: save, load, empty-load, corrupted-load, version-mismatch-load. No unit or e2e tests. UI behavior (auto-load on mount, no "Load" button) is validated manually via `quickstart.md`.

**Target Platform**: Desktop — macOS primary, Windows and Linux cross-platform. Single-user, single instance.

**Project Type**: desktop-app (Wails3 shell wrapping Go backend + Svelte webview).

**Performance Goals**: Load and save of a 500-item queue must complete in under 2 seconds on a standard desktop SSD (SC-005). JSON encoding of 500 items with ~7 fields each is well under this budget (sub-millisecond for serialization, dominated by disk I/O which is under 50ms for a few KB).

**Constraints**: Minimal dependencies (constitution V) — stdlib only; human-inspectable format (JSON, FR-005); cross-platform file path resolution (FR — macOS/Windows/Linux); no migration on version mismatch (FR-011, clarification); save on every state change + at quit (FR-003).

**Scale/Scope**: One user, one app instance, queue of up to 500 items. Two new Go files in the domain layer; one modified Go file (`app/queueservice.go`) for orchestration; no frontend changes required (the existing `List()` call on mount already restores the queue if the domain layer has loaded it).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-checked after Phase 1 design — still passing.*

| Principle | Status | Justification |
|-----------|--------|---------------|
| I. Clean Code | Pass | New `persistence.go` is a small, single-purpose file; `Save`/`Load` are focused methods; no magic numbers (the version constant is named); `gofmt` and `go vet` must pass. No dead code. |
| II. Clean Architecture | Pass | Persistence lives in the domain layer (`internal/domain/queue/`) with no import of Wails, Svelte, or any UI type. The `QueueService` (app layer) calls `Save`/`Load` — the dependency points inward (app → domain), not outward. No UI type leaks into the backend. |
| III. Simple UX | Pass | No user action is required — save and load are automatic (FR-003, FR-004). No new UI elements. The empty-queue and corrupted-data paths show a non-blocking toast (existing `showToast` pattern in `QueuePage.svelte`). No new buttons, dialogs, or screens. |
| IV. Responsive Design | Pass | No UI layout change. The queue list reflows as before. No new components, no new screen states. |
| V. Minimal Dependencies | Pass | Zero new dependencies. JSON encoding uses Go stdlib `encoding/json`. File path resolution uses `os.UserConfigDir()`. Atomic write uses `os.CreateTemp` + `os.Rename` — both stdlib. |
| VI. BDD Tests (NON-NEGOTIABLE) | Pass | New use cases (Save queue to file, Load queue from file, Restore on startup with version check) each get exactly one BDD suite in `service_test.go`. No unit, integration, or other non-BDD test styles. |

**Result: PASS — no violations, no Complexity Tracking required.**

## Project Structure

### Documentation (this feature)

```text
specs/004-persist-queue/
├── plan.md              # This file (/speckit.plan command output)
├── research.md          # Phase 0 output (/speckit.plan command)
├── data-model.md        # Phase 1 output (/speckit.plan command)
├── quickstart.md        # Phase 1 output (/speckit.plan command)
├── contracts/           # Phase 1 output (/speckit.plan command)
│   └── queue-file-format.md
└── tasks.md             # Phase 2 output (/speckit.tasks command - NOT created by /speckit.plan)
```

### Source Code (repository root)

```text
.                                # Wails3 desktop app root (module: torrento)
├── main.go                      # CHANGED — call queue Load before the window opens + Save on quit
├── internal/
│   ├── domain/queue/
│   │   ├── item.go             # QueueItem, Status enum (UNCHANGED)
│   │   ├── service.go          # DownloadQueue in-memory ops (UNCHANGED)
│   │   ├── persistence.go      # NEW: Save(path, items, version) / Load(path) with atomic write + version check
│   │   └── service_test.go     # CHANGED: add BDD suites for Save, Load, empty-load, corrupted-load, version-mismatch
│   └── torrent/
│       ├── bencode.go
│       └── torrent.go
├── app/
│   └── queueservice.go         # CHANGED: add Save() and Load() orchestration; call Save after each state-changing op; call Load on startup
└── frontend/
    ├── bindings/               # UNCHANGED — no new Wails binding needed (List() already exists and is called on mount)
    └── src/
        ├── pages/
        │   └── QueuePage.svelte # UNCHANGED — List() on mount already restores the queue if domain has loaded it
        └── components/
            ├── QueueList.svelte        # UNCHANGED
            ├── QueueItemRow.svelte     # UNCHANGED
            ├── ConfirmDeleteDialog.svelte # UNCHANGED
            └── AddTorrentButton.svelte  # UNCHANGED
```

**Structure Decision**: Two new/changed Go files in the domain layer (`persistence.go` new, `service_test.go` extended), one changed Go file in the app layer (`queueservice.go` for orchestration). No frontend changes — the existing `List()` call on `onMount` in `QueuePage.svelte` already restores the queue if the domain layer has loaded it before the window opens. This is the minimal change consistent with the constitution's "fewest abstractions" principle (I) and "inward dependency" principle (II).

## Complexity Tracking

> No Constitution Check violations. No complexity justifications required.
