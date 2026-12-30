# Feature Specification: Pause Torrent

**Feature Branch**: `003-pause-torrent`

**Created**: 2026-12-30

**Status**: Draft

**Input**: User description: "pause torrent - lets add a button next to every row to let the user pause the torrent (no checkbox for multiple pause for now). when the user clicks on the button, the downloading file pauses and its status changes to paused (no confirmation needed). the button should have the appearance of a pause "||" (not letters)."

## Clarifications

### Session 2026-12-30

- Q: Does the Paused state survive an application restart? → A: Deferred — for now the paused state may be lost on app restart (the whole queue may be lost); persistence is out of scope and left for a later feature.
- Q: Is pause a per-torrent action when several torrents download at once? → A: Yes — each pause/resume targets one torrent independently; pausing one leaves the others downloading.

## User Scenarios & Testing

### User Story 1 - Pause a Downloading Torrent (Priority: P1)

The user sees a "||" (pause) icon button on each downloading torrent row. Clicking it immediately pauses the download — no confirmation dialog, no multi-select. The torrent's status changes to "Paused" and the download stops.

**Why this priority**: This is the core capability the user requested. Pausing a download is a fundamental torrent-client operation. The "||" icon is universally understood as "pause" (as in a media player), making the action discoverable without a text label.

**Independent Test**: Add a torrent, wait until it starts downloading, click the "||" button on its row, and verify the status badge changes to "Paused" and the progress stops advancing. No dialog appears.

**Acceptance Scenarios**:

1. **Given** a torrent is actively downloading, **When** the user clicks the "||" button on that row, **Then** the download stops and the status badge changes to "Paused" immediately — no confirmation dialog is shown.
2. **Given** a torrent is actively downloading, **When** the user clicks the "||" button, **Then** the downloaded-so-far progress is retained (the progress bar does not reset to 0%).
3. **Given** a torrent is not in the "Downloading" state, **When** the user looks at the row, **Then** the "||" pause button is not shown (or is disabled) because there is nothing to pause.
4. **Given** multiple torrents are downloading at the same time, **When** the user pauses one of them, **Then** the other torrents continue downloading and their status is unchanged.

---

### User Story 2 - Resume a Paused Torrent (Priority: P2)

When a torrent is paused, the "||" button changes to a "▶" (play) button. Clicking it resumes the download from where it left off — no confirmation needed.

**Why this priority**: Pause without resume is incomplete. The natural companion action is to resume a paused download. The user did not explicitly request this, but it is the obvious next step and is already available as a text "Resume" button in the existing UI. This story formalizes the toggle behavior with a consistent icon-based control.

**Independent Test**: Pause a downloading torrent (verify status is "Paused"), then click the "▶" button and verify the status changes back to "Downloading" and progress resumes.

**Acceptance Scenarios**:

1. **Given** a torrent is in the "Paused" state, **When** the user clicks the "▶" (play) button on that row, **Then** the download resumes from the last progress point and the status badge changes to "Downloading" — no confirmation dialog is shown.
2. **Given** a torrent is in any non-paused state, **When** the user looks at the row, **Then** the "▶" resume button is not shown because the torrent is not paused.

---

### User Story 3 - State-Aware Button Visibility (Priority: P3)

The pause/play button on each row reflects the current status of the torrent. The "||" pause icon is shown only when the torrent is downloading. The "▶" play icon is shown only when the torrent is paused. For finished, failed, or queued torrents, neither icon is shown.

**Why this priority**: This is a UX refinement that ensures the button always communicates the correct action. It prevents confusing or misleading button states.

**Independent Test**: For each torrent status (Downloading, Paused, Finished, Failed, Queued), verify that the correct button (or no button) is displayed.

**Acceptance Scenarios**:

1. **Given** a torrent is in "Downloading" status, **When** the user views the row, **Then** the "||" pause button is visible and the "▶" resume button is hidden.
2. **Given** a torrent is in "Paused" status, **When** the user views the row, **Then** the "▶" resume button is visible and the "||" pause button is hidden.
3. **Given** a torrent is in "Finished", "Failed", or "Queued" status, **When** the user views the row, **Then** neither the "||" nor the "▶" button is visible.

---

### Edge Cases

- **Rapid double-click on "||"**: If the user clicks the pause button twice in quick succession, the second click has no effect (the torrent is already paused). No error is shown.
- **Rapid double-click on "▶"**: If the user clicks the resume button twice in quick succession, the second click has no effect (the torrent is already downloading). No error is shown.
- **Pausing a torrent that just finished**: If the download reaches 100% at the same moment the user clicks pause, the status transitions to "Finished" and the pause has no effect. The "||" button disappears.
- **Pausing a Queued torrent**: A torrent that has not yet started downloading (Queued) cannot be paused. The "||" button is not shown for Queued torrents.

## Requirements

### Functional Requirements

- **FR-001**: System MUST display a "||" (pause) icon button on each torrent row that is in the "Downloading" state. The button MUST use a pause glyph (two vertical bars), not the word "Pause".
- **FR-002**: When the user clicks the "||" button on a downloading torrent, the system MUST stop the download and transition the torrent's status to "Paused". No confirmation dialog MUST appear.
- **FR-003**: When a torrent is paused, its progress (downloaded bytes) MUST be retained — resuming MUST continue from where it left off, not from 0%.
- **FR-004**: System MUST display a "▶" (play/resume) icon button on each torrent row that is in the "Paused" state. The button MUST use a play glyph (right-pointing triangle), not the word "Resume".
- **FR-005**: When the user clicks the "▶" button on a paused torrent, the system MUST resume the download and transition the status back to "Downloading". No confirmation dialog MUST appear.
- **FR-006**: The "||" pause button MUST NOT be shown for torrents in any state other than "Downloading". The "▶" resume button MUST NOT be shown for torrents in any state other than "Paused".
- **FR-007**: Multi-select pause (checkbox-based batch pause) MUST NOT be included in this feature. Each pause/resume action targets a single torrent.
- **FR-008**: The pause/play button MUST be keyboard-accessible and have an appropriate label (e.g., "Pause [torrent name]" / "Resume [torrent name]").
- **FR-009**: Clicking the pause button on an already-paused torrent or the resume button on an already-downloading torrent MUST be a no-op (no error, no duplicate action).
- **FR-010**: The pause/play button MUST replace the existing text-based "Pause" / "Resume" buttons on the row — there MUST NOT be both a text button and an icon button for the same action.
- **FR-011**: Persistence of the "Paused" state (and the whole torrent queue) across application restarts is explicitly OUT OF SCOPE for this feature — the queue may be lost on restart. Persistence is deferred to a future feature.
- **FR-012**: Pausing or resuming one torrent MUST NOT change the status or progress of any other torrent — each action targets a single torrent independently, even when multiple torrents download concurrently.

### Key Entities

- **QueueItem**: Represents a torrent in the download queue. Relevant attributes: unique ID, display name, current status (Downloading, Paused, Finished, Failed, Queued), downloaded bytes, total bytes. The queue is in-memory for this feature and may be lost on app restart (persistence is out of scope, FR-011).
- **Pause/Resume Action**: A user-initiated state transition. Pause: Downloading → Paused. Resume: Paused → Downloading. No confirmation, no side effects on disk. Each action MUST be independent of other torrents (FR-012).

## Success Criteria

### Measurable Outcomes

- **SC-001**: The user can pause a downloading torrent in a single click (no confirmation dialog, no additional steps).
- **SC-002**: The "||" pause and "▶" resume buttons are visually distinguishable and immediately understandable without reading a text label.
- **SC-003**: Pausing and resuming a torrent does not lose any downloaded progress.
- **SC-004**: The pause/play button is only shown when the corresponding action is valid, preventing user confusion from clicking a button that does nothing.
- **SC-005**: The feature introduces no multi-select or batch-pause mechanism, keeping the interaction model simple.
- **SC-006**: Pausing one torrent does not change the status or progress of any other torrent.

## Assumptions

- The domain layer already supports Pause and Resume state transitions; this feature is a UI change to use icon buttons instead of text labels.
- Persisting the "Paused" state (and the whole torrent queue) across application restarts is OUT OF SCOPE and deferred to a future feature — the queue is in-memory and may be lost on restart (FR-011).
- The "||" and "▶" icons are rendered as inline SVG glyphs (no icon library dependency, per constitution principle V).
- The existing progress event system continues to drive live status updates; the pause/resume action triggers a status change that is reflected in the UI through the existing event mechanism.
- Multiple torrents may download concurrently, and each torrent's pause/resume is independent; the application does not enforce a single-download-at-a-time model (FR-012).
- Failed and Finished torrents retain their existing Retry and no-button behaviors respectively — this feature does not alter those.
- The "Choose download folder" and "Add torrent" features from `001-torrento-main-page` and `002-delete-torrent` are unaffected.
