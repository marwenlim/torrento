# Data Model: Launch Torrent Download (006-launch-download)

Phase 1 output. Canonical definitions of the new entities this feature introduces and how
they relate to the existing `QueueItem` and `TorrentMetadata`. Field constraints derive
from the functional requirements in [spec.md](./spec.md); design choices cite
[research.md](./research.md).

## Entities

### Settings (NEW — `internal/domain/settings/`)

The persistent application setting(s) for this feature. Backed by `settings.json` in the
config dir (mirrors `torrentmeta/`, see
[contracts/settings-file-format.md](./contracts/settings-file-format.md)).

| Field | Type | Constraint | Source / FR |
|-------|------|-----------|-------------|
| `MaxActiveDownloads` | int | `≥ 1`; default `DefaultMaxActiveDownloads = 5`; the global cap on simultaneously active downloads. | FR-006, FR-008 (D7) |
| `version` | int | `1`; on load a mismatch discards the file (no migration), as in feature 004/005. | — |

- **Operations**: `Load()`, `Save()`, `GetMaxActiveDownloads() (int)`,
  `SetMaxActiveDownloads(int) error` (rejects `< 1`).
- **Load behaviour**: missing/empty/corrupt ⇒ defaults applied, no error; version
  mismatch ⇒ discard, no migration.

### DownloadManager (NEW — `internal/domain/download/`)

Owns the concurrency policy (D2). Not persisted directly; its inputs/outputs are the
`Settings` cap and the `QueueItem` statuses.

| Field | Type | Constraint | Source / FR |
|-------|------|-----------|-------------|
| `cap` | int | From `Settings.MaxActiveDownloads`; reconfigurable at runtime (FR-008). | FR-006, FR-008 |
| `waiting` | ordered queue of torrent IDs | `Queued` torrents not yet launched; oldest-first by `QueueItem.CreatedAt` (FR-007). | FR-007 |
| `active` | set of running `ActiveDownload` | `|active| ≤ cap` at all times (FR-006/SC-003). | FR-006 |

- **Operations**:
  - `Launch(id)` — start the torrent's download if a slot is free; else enqueue `waiting`.
  - `Stop(id)` — cancel that download, release its slot, promote next (FR-011).
  - `Pause(id)` / `Resume(id)` — stop + free the slot / re-launch (with a `.part` re-check,
    D4). Resume of a no-source torrent is a no-op (D6).
  - `Promote()` — start the next `waiting` torrent while `|active| < cap` (FR-007).
  - `SetCap(n)` — adjust the cap at runtime; promote or stop to match (FR-008).
- **Invariants**: `|active| ≤ cap`; every active download is independent (a single
  torrent's start/finish/fail/stop never affects another, FR-004); promotion is
  oldest-first.

### ActiveDownload (NEW — `internal/bittorrent/`)

A running download for one torrent (FR-004 "independently in its own lane").

| Field | Type | Constraint | Source / FR |
|-------|------|-----------|-------------|
| `TorrentID` | string | The owning `QueueItem.ID`; one active download per ID at a time. | FR-004 |
| `InfoHash` | string | Identity / dedup key (40 hex). | — |
| `Metadata` | `torrent.ParsedTorrent` | Read from `torrentmeta` (FR-014); not re-read from disk. | FR-014 |
| `Progress` | 0–100 | Derived from verified bytes / `TotalBytes`; drives `queue:update`. | FR-003 |
| `context` | `context.Context` | Cancelled on Stop/Pause/Delete; bounds the goroutine (FR-011). | FR-011 |
| `partPath` | string | `<name>.part` in the download folder (D4). | FR-019 |

- **Lifecycle**: `launch → (announce → peers → pieces → verify → assemble) → Finished`
  or `→ Failed` (after backoff, FR-010/FR-017) or `→ stopped` (cancel). Each runs in its
  own goroutine; failure is contained (FR-004).

### Allocator / `.part` file (NEW — `internal/bittorrent/allocator.go`)

Writes received pieces to a per-torrent `.part` file and, on completion, produces the
final file(s).

| Aspect | Rule | Source / FR |
|--------|------|-------------|
| Location | `<downloadFolder>/<torrentName>.part` (single-file) or a temp working file for multi-file. | FR-019 |
| Resume | On (re)start, re-check the `.part` against `info.pieces`; valid pieces are skipped (D4). | FR-021 |
| Completion | When all pieces verified, the `.part` is **atomically renamed** to the final
  name(s) (`info.name`, or the `info.files[]` layout). | FR-002/FR-020 |
| Failure | A write error fails **only this** torrent; others continue (FR-019). | FR-019 |

## Relationships

- `QueueItem` (existing) **1:1** `ActiveDownload` while downloading; the `DownloadManager`
  maps a `QueueItem.ID` to its active download. The manager never mutates queue *state*
  directly — status transitions stay in `internal/domain/queue` (the manager calls the
  existing `StartDownload`/`Pause`/`Resume`/`SetFailed`/`UpdateProgress`).
- `ActiveDownload` **reads** one `TorrentMetadata` by `InfoHash` from `torrentmeta`
  (FR-014); it does not re-read the `.torrent` file.
- `DownloadManager` **reads/writes** `Settings.MaxActiveDownloads` (FR-006/FR-008).
- `ActiveDownload` **owns** one `.part`/Allocator (D4).
- `Tracker`/`WebSeed` (from `TorrentMetadata`, feature 005) are the **inputs** the
  `ActiveDownload` uses to reach the network; an empty set ⇒ not launched (FR-009, D6).

## Validation rules (from requirements)

- **FR-009 / no source**: `Trackers` empty **and** `WebSeeds` empty ⇒ not launched; the
  item stays `Queued` and a toast explains why (D6); no schema/status change.
- **FR-006/SC-003 / cap**: `|active| ≤ MaxActiveDownloads` at all times; extra `Queued`
  items wait.
- **FR-008 / cap validity**: `SetMaxActiveDownloads(n)` rejects `n < 1`; default is `5`.
- **FR-021 / resume**: valid pieces in the `.part` are verified-then-skipped; no data is
  discarded on pause or restart.
- **FR-020 / finish**: `Finished` only when all pieces are received **and** verified.
- **FR-010/FR-017 / failure**: transient tracker/peer failures retry with backoff; a
  sustained failure (or a write error) ⇒ `Failed`, isolated to that torrent.

## State transitions

`ActiveDownload` drives the existing `QueueItem` status machine (unchanged), with the
manager controlling promotion:

```
        Launch (slot free)
Queued ─────────────────► Downloading ──all verified──► Finished
  ▲                          │  ▲  │
  │  slot frees, oldest      │  │  └─ sustained fail / write error ─► Failed ──retry──► Queued
  │  first (FR-007)          │  │
  └──────────────────────────┘  └─ Pause/Stop ──► Paused ──Resume( re-check .part )──► Downloading
   (cap change)              (release slot; promote next)
```

- **Restart**: persisted `Downloading` ⇒ `Paused` (FR-015, feature 004); a resume then
  re-checks the `.part` (FR-021). Only **newly added** torrents auto-launch (D3/FR-001).
