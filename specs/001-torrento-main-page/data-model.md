# Data Model: Torrento Main Page (Download Queue)

Phase 1 output. Entities are derived from `spec.md` (FR-001…FR-015, Key Entities).

## Entities

### QueueItem
A single torrent in the queue.

| Field | Type | Notes / Validation |
|-------|------|--------------------|
| `id` | string (internal) | Stable handle for pause/resume/retry/event targeting |
| `infoHash` | string (16-byte / 32-hex-char SHA-1) | **Content fingerprint; the duplicate-detection key (FR-011).** Non-empty. |
| `name` | string | File name shown in the row (FR-002). Non-empty; truncated for display when long. |
| `sourcePath` | string | Path to the selected `.torrent` file (the add input). |
| `status` | `Status` | See enum below. |
| `downloadedBytes` | int ≥ 0 | Bytes received so far. |
| `totalBytes` | int > 0 | Size of the download; `0` is invalid. |
| `progressPercent` | int 0–100 | **Derived:** `floor(downloadedBytes / totalBytes * 100)`, clamped to [0,100]. Not stored independently. |
| `createdAt` | timestamp | When the item entered the queue. |

**Invariants:**
- `progressPercent` is always derived from the byte counts, never set directly.
- `status == Finished` ⟺ `progressPercent == 100`.
- `status == Failed`/`Paused` retain the last `progressPercent` (never reset to 0).
- No two items in the queue share the same `infoHash` (FR-011).

### Status (enum)
`Queued` · `Downloading` · `Paused` · `Failed` · `Finished`
(FR-003 — exactly these five.)

### DownloadQueue
An ordered collection of `QueueItem`. In-session only (no cross-restart persistence).
Finished, Paused, and Failed items are **retained** (FR-004 + edge cases).

### DownloadFolder
The user-chosen folder completed files are saved to (FR-015). A single app-level setting
for v1; per-item save location is out of scope.

## State Transitions

```
                add .torrent (dedup by infoHash)
   (start) ───────────────────────────────► Queued
                                              │
                              start download  │  user pause
                                              ▼        │
                                          Downloading  │
                                   │     ▲        │    ▼
        problem (lost peers, net,  │     │        │ Paused
        unreadable source)          │     │resume   │
                                   ▼     └──────────┘
                                 Failed
                                   │
                               retry
                                   └────────────► Queued  (retry, FR-014)

   Downloading ── 100% ──► Finished   (terminal; retained in the list, FR-004)
```

- **Queued → Downloading**: download starts.
- **Downloading → Paused**: user pauses; last progress retained; **Paused → Downloading** on
  resume (FR-013).
- **Downloading → Failed**: a problem occurs; last progress retained; **Failed → Queued** on
  retry (FR-014).
- **Downloading → Finished**: reaches 100%; terminal and retained (FR-004).

## Validation Rules (from requirements)

- **Add (FR-006):** a valid, readable `.torrent` → new item `Queued`, `progressPercent 0`.
- **Cancel add (FR-007):** no item added; queue unchanged.
- **Duplicate (FR-011):** an `infoHash` already present is rejected with a message; no second
  item.
- **Invalid/unreadable (FR-012):** not added; a clear, non-technical message is shown.
- **Save-only on finish (FR-015):** the completed file is saved to `DownloadFolder`; the app
  does **not** auto-open, auto-run, or reveal it.

## Relationships

- `DownloadQueue` —1..*→ `QueueItem` (each item belongs to the one in-session queue).
- `QueueItem.sourcePath` —N:1→ a local `.torrent` file (read at add time; not stored after
  parsing for v1).
- `DownloadFolder` —1:1→ app settings (single value for v1).
- `QueueItem` events reference `id` to update the matching row (the `queue:update` event).
