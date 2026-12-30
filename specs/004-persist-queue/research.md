# Research: Persist Queue

**Branch**: `004-persist-queue` | **Date**: 2026-12-30

## Decisions Resolved

### D1: Persistence format — JSON file (not localStorage, not SQLite, not binary)

- **Decision**: A single JSON file in the OS per-user config directory.
- **Rationale**:
  - The spec requires the format to be human-inspectable and require no external database or service (FR-005, spec Assumptions).
  - JSON is the natural choice: human-readable, Go stdlib `encoding/json` (no dependency), and the `QueueItem` struct already has JSON-compatible fields.
  - Browser `localStorage` is scoped to the Wails webview and is not the standard for desktop application data; it MAY not persist reliably across application updates or be accessible outside the webview (spec Assumptions).
  - SQLite would add a dependency (violates constitution V) and is not human-inspectable.
  - Binary formats (protobuf, gob) are not human-inspectable.
- **Alternatives considered**: localStorage (webview-scoped, not reliable for desktop), SQLite (new dependency, not human-inspectable), gob (not human-inspectable), protobuf (new dependency, not human-inspectable).
- **Impact**: No new dependencies. `encoding/json` and `os` are stdlib.

### D2: File location — OS per-user config directory

- **Decision**: Use `os.UserConfigDir()` (Go stdlib) to resolve the platform-specific config directory, then store `queue.json` in a `torrento` subdirectory.
- **Rationale**:
  - macOS: `~/Library/Application Support/torrento/queue.json`
  - Windows: `%APPDATA%/torrento/queue.json`
  - Linux: `~/.config/torrento/queue.json`
  - This is the standard location for per-user application data on all three platforms.
  - The application already uses `os.UserHomeDir()` in `NewQueueService` for the default download directory, so the pattern is established.
- **Alternatives considered**: `os.UserHomeDir()` directly (pollutes user home), `os.TempDir()` (data lost on reboot), alongside the binary (permissions issues, not standard).
- **Impact**: Cross-platform compatible (spec Assumptions: macOS/Windows/Linux).

### D3: Crash-safe write — write-to-temp + atomic rename

- **Decision**: Write to a temporary file in the same directory, then `os.Rename` over the target. The rename is atomic on most file systems (POSIX, NTFS).
- **Rationale**:
  - FR-008 requires that a crash during a save does not produce a corrupted file.
  - Writing to a temp file and renaming means the target file is either the old valid content or the new valid content — never a partially written file.
  - `os.CreateTemp` + `os.Rename` is a well-known pattern in Go.
  - The temp file is in the same directory (same file system) so the rename is atomic.
- **Alternatives considered**: In-place write (risk of partial write on crash), copy-on-write with a backup file (more complex, no benefit for this use case).
- **Impact**: The save operation is slightly slower (temp file + rename) but the queue is small (≤500 items, a few KB), so the overhead is negligible.

### D4: Save frequency — on every state change and at quit

- **Decision**: Call `Save` after every state-changing operation (AddTorrent, Pause, Resume, Retry, Remove, RemoveBatch, UpdateProgress, SetFailed) and on application quit.
- **Rationale**:
  - FR-003 requires automatic persistence with no user action.
  - FR-009 requires that all state changes are reflected in the persisted state at the next save.
  - Saving on every state change is the simplest approach that satisfies FR-003 and FR-009.
  - The queue is small (≤500 items), so the write cost is negligible.
  - A periodic timer (e.g., every 5 seconds) is an optimization that can be added later if the write cost becomes a concern, but it is not required for correctness.
- **Alternatives considered**: Periodic timer only (risk of losing the last few changes on crash), save-on-quit only (risk of losing all changes on crash).
- **Impact**: A few extra disk writes per session, but each write is a few KB and the queue is small. No measurable performance concern.

### D5: Version handling — version field, discard on mismatch

- **Decision**: Include a `version` integer field in the JSON file. On load, if the version does not match the current version, discard the file and start with an empty queue. No migration logic.
- **Rationale**:
  - FR-011 (clarified 2026-12-30): "If the data format version does not match the current application version, the application MUST start with an empty queue. No migration or backward compatibility is required."
  - A version field is the simplest way to detect a format mismatch.
  - The current version is `1`. When the format changes, increment to `2`, and any file with version `1` is discarded.
- **Alternatives considered**: Schema migration (overly complex for early development), no version check (risk of parsing a different format and crashing).
- **Impact**: No migration code needed. The version check is a single integer comparison.

### D6: No frontend changes required

- **Decision**: No new Wails binding, no new event, no new frontend component. The existing `List()` call on `onMount` in `QueuePage.svelte` already restores the queue if the domain layer has loaded it before the window opens.
- **Rationale**:
  - The `QueueService.List()` method is already a Wails binding and is already called on mount.
  - The save path is server-side only — the frontend does not need to know about persistence.
  - The load happens in `NewQueueService` (or a separate `Load` call in `main.go`) before the window opens, so the queue is already populated when `List()` is called.
  - Adding a new binding or event would violate constitution I (fewest abstractions).
- **Alternatives considered**: A new `LoadQueue` binding (unnecessary — `List()` already returns the loaded queue), a `queue:loaded` event (unnecessary — the frontend calls `List()` on mount).
- **Impact**: Zero frontend changes. The feature is entirely in the Go backend.

### D7: No new Wails event for load

- **Decision**: No new event is emitted when the queue is loaded. The frontend calls `List()` on mount, which returns the loaded queue.
- **Rationale**:
  - The load happens before the window opens, so the queue is already populated when the frontend mounts.
  - The `queue:update` event is used for live progress changes; the initial load is a one-time operation handled by `List()`.
  - Adding a `queue:loaded` event would be an unnecessary abstraction (constitution I).
- **Alternatives considered**: A `queue:loaded` event (unnecessary, adds complexity), a frontend polling loop (unnecessary, `List()` on mount is sufficient).
- **Impact**: No new event registration in `main.go`.

## No NEEDS CLARIFICATION items remaining

All technical unknowns from the plan's Technical Context have been resolved. No NEEDS CLARIFICATION markers remain.
