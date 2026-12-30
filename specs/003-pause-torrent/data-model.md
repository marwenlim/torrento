# Data Model: Pause Torrent

**Feature**: [spec.md](./spec.md) | **Date**: 2026-12-30

This feature changes **no data model**. The `Pause` / `Resume` transitions and
the `QueueItem` entity already exist (features `001`/`002`). The only change is
presentational. No new entity, field, relationship, or `Status` value is added.

## Entities

### QueueItem (existing, unchanged)

| Field | Type | Description |
|-------|------|-------------|
| ID | string | Stable handle, used for pause/resume/event targeting |
| InfoHash | string | 32-char SHA-1 hex; duplicate-detection key |
| Name | string | File name shown in the row; used in the icon button `aria-label` |
| SourcePath | string | Path to the selected .torrent file |
| Status | Status | Queued / Downloading / Paused / Failed / Finished |
| DownloadedBytes | int64 | Bytes received so far (>= 0) |
| TotalBytes | int64 | Total size (> 0) |
| CreatedAt | time.Time | When the item entered the queue |

No attribute is added, removed, or redefined. Per FR-011 (2026-12-30
clarification), the queue — including any `Paused` items — is **in-session only**
and may be lost on app restart; this is **not** modeled as persistence.

### Pause / Resume Action (existing, unchanged)

A user-initiated state transition on a single torrent:

- **Pause**: `Downloading → Paused` (retains `DownloadedBytes`).
- **Resume**: `Paused → Downloading` (resumes from `DownloadedBytes`).

No confirmation, no disk side effects. Each action targets one `QueueItem` by
`ID` and is independent of all other items (FR-012).

## Relationships

```
QueueItemRow.svelte (CHANGED — presentation only)
  ├── reads: item.Status  → chooses which icon to render (|| or ▶ or none)
  ├── reads: item.Name    → aria-label ("Pause {name}" / "Resume {name}")
  ├── reads: item.DownloadedBytes / item.TotalBytes → progress bar (unchanged)
  └── on click:
        || (Downloading) → Pause(item.ID)  → QueueService → DownloadQueue.Pause
        ▶  (Paused)      → Resume(item.ID) → QueueService → DownloadQueue.Resume
   QueueService emits queue:update { id, status, progressPercent }
   QueuePage.svelte updates item.Status → row re-renders (icon swaps ||↔▶)
```

## State Transitions

No new `Status` enum values. The transitions used by this feature already exist:

```
Downloading ──Pause (||)──▶ Paused
Paused      ──Resume (▶)──▶ Downloading
```

- The `||` icon is rendered **only** when `Status === "Downloading"` (FR-001, FR-006).
- The `▶` icon is rendered **only** when `Status === "Paused"` (FR-004, FR-006).
- For `Queued`, `Failed`, `Finished`, **neither** icon is rendered (FR-006).

## Validation Rules

- `Pause(id)`: returns an error if the item is not in `Downloading` (the "||"
  button is not shown in any other state, so this is normally unreachable from
  the UI; a stray double-click is a no-op — FR-009).
- `Resume(id)`: returns an error if the item is not in `Paused` (the "▶" button
  is not shown in any other state; a stray double-click is a no-op — FR-009).
- Clicking `||` / `▶` MUST NOT open a confirmation dialog (FR-002, FR-005).
- No checkbox / multi-select path exists for pause (FR-007).

## Invariants

- Pausing retains `DownloadedBytes` (the progress bar does not reset to 0%)
  (FR-003, SC-003).
- After a pause, the row shows `▶`; after a resume, the row shows `||` — driven
  by the `queue:update` event (US3).
- Pausing one torrent does not change the status or progress of any other torrent
  (FR-012, SC-007).
- The paused state is **not** persisted across restarts (FR-011, out of scope).
- Exactly one of {`||`, `▶`} may be visible on a given row at a time; for
  non-downloadable/non-paused states, neither is visible (FR-006).
