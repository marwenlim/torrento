# Feature Specification: Delete Torrent

**Feature Branch**: `002-delete-torrent`

**Created**: 2026-12-30

**Status**: Draft

**Input**: User description: "delete torrent - lets add a button next to every row to let the user delete the torrent (new checkbox for multiple delete for now). when the user clicks on the button, a dialog box should appear for confirmation and tell the user that the deletion will not delete the downloaded files from disk. the button should have the appearance of a trash bin (not letters)."

## User Scenarios & Testing

### User Story 1 - Delete a single torrent from the queue (Priority: P1)

The user sees each row in the download queue with a small trash-bin icon button on the right side. Clicking the trash-bin icon on a single row opens a confirmation dialog. The dialog explains that removing the torrent from the queue will NOT delete the downloaded files from disk. The user confirms, and the row is removed from the queue.

**Why this priority**: This is the core delete action. Without it, the user has no way to remove unwanted torrents. It is the minimal viable delete capability.

**Independent Test**: Add a torrent to the queue, click the trash-bin icon on its row, confirm in the dialog, and verify the row disappears. The downloaded file (if any) remains on disk.

**Acceptance Scenarios**:

1. **Given** a torrent row is visible in the queue, **When** the user clicks the trash-bin icon, **Then** a confirmation dialog appears explaining that files on disk will not be deleted.
2. **Given** the confirmation dialog is open, **When** the user clicks confirm, **Then** the torrent is removed from the queue and the dialog closes.
3. **Given** the confirmation dialog is open, **When** the user clicks cancel or closes the dialog, **Then** the torrent remains in the queue unchanged.
4. **Given** a torrent is currently downloading and the user deletes it, **When** the user confirms deletion, **Then** the download is stopped and the row is removed from the queue.
5. **Given** a torrent is paused or finished, **When** the user deletes it, **Then** the row is removed from the queue.

---

### User Story 2 - Delete multiple torrents via checkboxes (Priority: P2)

Each row has a checkbox on the left side. The user checks one or more rows, then triggers a "Delete Selected" action. A confirmation dialog appears showing how many items will be deleted and the same warning about files on disk. On confirm, all selected rows are removed.

**Why this priority**: Multi-delete is a convenience extension of the single-delete flow. It is valuable for bulk cleanup but not essential to the core capability.

**Independent Test**: Add multiple torrents, check two or more checkboxes, click "Delete Selected", confirm, and verify all checked rows are removed while unchecked rows remain.

**Acceptance Scenarios**:

1. **Given** the queue has at least two rows, **When** the user checks the checkboxes on two rows, **Then** a "Delete Selected" action becomes available.
2. **Given** two or more rows are checked, **When** the user triggers "Delete Selected", **Then** a confirmation dialog shows the count of items to delete and the files-on-disk warning.
3. **Given** the multi-delete confirmation dialog is open, **When** the user confirms, **Then** all checked rows are removed and checkboxes on remaining rows are cleared.
4. **Given** the multi-delete confirmation dialog is open, **When** the user cancels, **Then** no rows are removed and checkbox selections remain.
5. **Given** no checkboxes are checked, **When** the user attempts "Delete Selected", **Then** the action is unavailable (disabled or hidden).

---

### User Story 3 - Confirmation dialog content and accessibility (Priority: P3)

The confirmation dialog is a modal overlay that blocks interaction with the queue behind it. It contains a clear message, the count of items (for multi-delete), a warning that downloaded files on disk are not affected, and two buttons: Confirm and Cancel. The dialog is keyboard reachable and focusable.

**Why this priority**: The dialog is a shared UI component used by both single and multi-delete. Its content and accessibility are important for usability but are secondary to the delete action itself.

**Independent Test**: Open the dialog, verify the message text, verify the warning about disk files, verify Confirm/Cancel buttons are present and keyboard reachable.

**Acceptance Scenarios**:

1. **Given** a delete action is triggered, **When** the dialog appears, **Then** it displays a message asking for confirmation.
2. **Given** the dialog is open, **When** the user presses Escape, **Then** the dialog closes and no deletion occurs.
3. **Given** the dialog is open, **When** the user tabs through focus, **Then** both Confirm and Cancel buttons are reachable via keyboard.
4. **Given** a multi-delete with 3 items, **When** the dialog appears, **Then** the message references the number of items being deleted.

---

### Edge Cases

- **Deleting a downloading torrent**: The download must be stopped before the row is removed. The confirmation dialog should not behave differently, but the backend must stop the active download.
- **All rows deleted**: After deleting the last row, the queue returns to the empty state ("No downloads yet").
- **Deleting while a download completes**: If a torrent finishes downloading in the same moment the user triggers delete, the row is still removed.
- **Checkbox state after deletion**: When a checked row is deleted via single-delete, its checkbox is gone. When deleting via multi-delete, all remaining checkboxes are cleared after the batch operation.
- **Confirmation dialog is the only gate**: No other path (keyboard shortcut, drag, etc.) can delete a torrent without the confirmation dialog.

## Requirements

### Functional Requirements

- **FR-001**: Each queue row MUST display a trash-bin icon button that is distinct from the Pause/Resume/Retry action buttons.
- **FR-002**: Each queue row MUST display a checkbox on the left side for multi-selection.
- **FR-003**: Clicking the trash-bin icon on a single row MUST open a confirmation dialog before deleting.
- **FR-004**: Clicking "Delete Selected" with one or more checked rows MUST open a confirmation dialog before deleting.
- **FR-005**: The confirmation dialog MUST state that deleting a torrent from the queue does NOT delete the downloaded files from disk.
- **FR-006**: The confirmation dialog MUST show the count of items being deleted when more than one is selected.
- **FR-007**: Confirming the dialog MUST remove the selected torrent(s) from the queue.
- **FR-008**: Cancelling the dialog MUST leave all selected torrents in the queue unchanged.
- **FR-009**: Deleting a downloading torrent MUST stop the active download before removing the row.
- **FR-010**: The "Delete Selected" action MUST be unavailable when no checkboxes are checked.
- **FR-011**: After a multi-delete, all checkbox selections on remaining rows MUST be cleared.
- **FR-012**: The confirmation dialog MUST be dismissable via the Escape key (equivalent to cancel).
- **FR-013**: The confirmation dialog MUST be keyboard-accessible with focusable Confirm and Cancel buttons.
- **FR-014**: The delete action MUST NOT remove files from the user's filesystem.
- **FR-015**: A torrent may be deleted regardless of its current status (Queued, Downloading, Paused, Failed, or Finished).

### Key Entities

- **QueueItem**: An existing entity representing a single torrent in the queue. No new attributes are added for this feature; deletion is a removal operation, not a state transition.
- **SelectionState**: A transient UI-only state tracking which queue items are checked for multi-delete. Not persisted, not part of the domain model.
- **ConfirmationDialog**: A transient modal UI component. Not persisted.

## Success Criteria

### Measurable Outcomes

- **SC-001**: A user can delete a single torrent from the queue in fewer than 3 interactions (click trash icon, read dialog, click confirm).
- **SC-002**: A user can delete up to 10 torrents in one batch operation without needing to repeat the delete action for each item.
- **SC-003**: The confirmation dialog is displayed in 100% of delete actions (single or multi), preventing accidental deletion.
- **SC-004**: After any delete operation, the downloaded files on disk remain intact and unchanged.
- **SC-005**: The "Delete Selected" action is discoverable — it becomes visible or enabled when any checkbox is checked, with no search or menu navigation required.

## Assumptions

- The delete operation is queue-only: it removes the torrent from the in-session download queue and does not touch files on disk. The user is warned of this in the confirmation dialog.
- The confirmation dialog is a modal overlay rendered within the Wails webview (no native OS dialog), consistent with the existing UI pattern.
- The trash-bin icon uses a standard trash/删除 glyph (e.g., an SVG icon), not text like "Delete" or "Remove".
- The checkbox is a standard HTML checkbox styled to match the light/pastel theme.
- The "Delete Selected" action is a button that appears in the toolbar area (near the "Add" button) when one or more checkboxes are checked.
- Deleting a downloading torrent stops the download at the queue level. No partial-file cleanup is attempted (consistent with FR-014).
- The feature does not add persistence: deleted items do not survive an app restart (consistent with the in-session queue model).
