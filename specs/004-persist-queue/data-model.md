# Data Model: Persist Queue

**Branch**: `004-persist-queue` | **Date**: 2026-12-30

## Entities

### QueueItem (existing, unchanged in structure)

Defined in `internal/domain/queue/item.go`. This feature serializes the existing `QueueItem` struct to JSON. No new fields are added to `QueueItem` itself.

| Field | Type | JSON key | Notes |
|-------|------|----------|-------|
| ID | string | `ID` | Stable handle, e.g., `item-42` |
| InfoHash | string | `InfoHash` | 32-char hex SHA-1 content fingerprint |
| Name | string | `Name` | Display name shown in the row |
| SourcePath | string | `SourcePath` | Path to the selected `.torrent` file |
| Status | Status | `Status` | One of: `Queued`, `Downloading`, `Paused`, `Failed`, `Finished` |
| DownloadedBytes | int64 | `DownloadedBytes` | Bytes received so far (≥ 0) |
| TotalBytes | int64 | `TotalBytes` | Total size of the download (> 0) |
| CreatedAt | time.Time | `CreatedAt` | RFC 3339 timestamp |

### QueueState (new, the JSON file root)

A new struct that wraps the queue for serialization. Defined in `persistence.go`.

| Field | Type | JSON key | Notes |
|-------|------|----------|-------|
| Version | int | `version` | Format version. Current: `1`. Mismatch → discard (FR-011) |
| Items | []QueueItem | `items` | The full ordered list of queue items |

### DownloadQueue (existing, extended with persistence methods)

The `DownloadQueue` struct in `service.go` is extended with:
- A `path string` field (the file path for persistence; set at construction or via a separate `SetPath` method).
- A `Save() error` method that serializes the current state to the file (atomic write).
- A `Load() error` method that deserializes the file and repopulates `items` and `nextID`.

## Validation Rules

| Rule | Source | Enforcement |
|------|--------|-------------|
| `version` must equal the current version (1) | FR-011 | `Load` returns an error if `version != 1`; the caller treats this as "empty queue" |
| `items` may be empty (nil or `[]`) | Story 3 | `Load` of an empty file or missing file returns an empty queue, not an error |
| Each `QueueItem` must have a non-empty `InfoHash` | Existing (FR-011) | Already enforced in `AddTorrent`; `Load` does not re-validate — it trusts the saved data |
| `DownloadedBytes` must be ≥ 0 | Existing | Already enforced by the domain; `Load` does not re-validate |
| `TotalBytes` must be > 0 | Existing | Already enforced by the domain; `Load` does not re-validate |
| `Status` must be one of the five defined values | Existing | JSON deserialization will produce the correct `Status` string; no re-validation needed |

## State Transitions (on Load)

| Saved Status | Restored Status | Rationale |
|--------------|----------------|-----------|
| `Queued` | `Queued` | No active connection; the item is still queued for download |
| `Downloading` | `Paused` | The P2P connection was lost on shutdown; the user must manually resume (FR-006) |
| `Paused` | `Paused` | No change — the item was intentionally paused |
| `Finished` | `Finished` | No change — the download is complete |
| `Failed` | `Failed` | No change — the user can retry it |

## `nextID` Recovery

The `nextID` counter is not stored in the JSON file. On load, `nextID` is recomputed as `max(item IDs) + 1`, or `1` if the queue is empty. This ensures that new items added after load get unique IDs without colliding with loaded items.

## Relationships

- `QueueState` contains a 1-to-many relationship with `QueueItem` (one file holds many items).
- `QueueItem` has no relationships to other entities in this feature.
- `DownloadQueue` is the in-memory representation; `QueueState` is the on-disk representation. `Save` converts from in-memory to disk; `Load` converts from disk to in-memory.

## File Location

Resolved at runtime via `os.UserConfigDir()`:
- macOS: `~/Library/Application Support/torrento/queue.json`
- Windows: `%APPDATA%/torrento/queue.json`
- Linux: `~/.config/torrento/queue.json`

The directory is created if it does not exist (`os.MkdirAll`).
