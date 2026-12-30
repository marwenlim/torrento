# Data Model: Delete Torrent

**Feature**: [spec.md](./spec.md) | **Date**: 2026-12-30

## Entities

### QueueItem (existing, unchanged)

No new attributes. Deletion is a removal operation, not a state transition.

| Field | Type | Description |
|-------|------|-------------|
| ID | string | Stable handle, used as the removal key |
| InfoHash | string | 32-char SHA-1 hex; duplicate-detection key |
| Name | string | File name shown in the row |
| SourcePath | string | Path to the selected .torrent file |
| Status | Status | Queued / Downloading / Paused / Failed / Finished |
| DownloadedBytes | int64 | Bytes received so far (>= 0) |
| TotalBytes | int64 | Total size (> 0) |
| CreatedAt | time.Time | When the item entered the queue |

### SelectionState (UI-only, transient)

Not persisted, not part of the domain model. Lives in `QueuePage.svelte`.

| Field | Type | Description |
|-------|------|-------------|
| selected | Set<string> | Set of QueueItem IDs currently checked |

Cleared after a multi-delete operation (FR-011). A single-delete of a checked
item removes that ID from the set implicitly (the row is gone).

### ConfirmDeleteDialog (UI-only, transient)

Not persisted. Rendered when a delete action is triggered.

| Prop | Type | Description |
|------|------|-------------|
| open | boolean | Whether the dialog is visible |
| count | number | Number of items being deleted (1 for single, N for batch) |
| onConfirm | () => void | Called when the user confirms |
| onCancel | () => void | Called when the user cancels or presses Escape |

## Relationships

```
QueuePage.svelte
  ├── owns: SelectionState (Set<string>)
  ├── renders: QueueItemRow[] (each receives checked + onToggle)
  ├── renders: "Delete Selected" button (enabled when selection.size > 0)
  └── renders: ConfirmDeleteDialog (open when a delete action is triggered)

ConfirmDeleteDialog
  └── calls: onConfirm → QueueService.RemoveBatch(ids) or Remove(id)
             → onQueueRemoved event → QueuePage updates item list
```

## State Transitions

No new Status enum values. Deletion removes the item entirely; it is not a
transition to a new status.

## Validation Rules

- `Remove(id)`: returns an error if the ID is not found in the queue.
- `RemoveBatch(ids)`: silently skips IDs not found; returns the count of
  actually removed items.
- The "Delete Selected" button is disabled when `selection.size === 0` (FR-010).
- The confirmation dialog is the only path to deletion (FR edge case: no
  keyboard shortcut, drag, or other path bypasses the dialog).

## Invariants

- After removal, `List()` no longer contains the removed item.
- Files on disk are never touched by the delete operation (FR-014).
- The selection set is cleared after a batch delete (FR-011).
- Deleting a Downloading item stops the active download before removal
  (FR-009, handled by the service layer, not the domain).
