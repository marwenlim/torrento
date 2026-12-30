# Feature Specification: Torrento Main Page (Download Queue)

**Feature Branch**: `001-torrento-main-page`

**Created**: 2026-12-29

**Status**: Draft

**Input**: User description: "init main page - the application should [be] a torrent file
downloader called 'torrento'. there should be a simple main page with a list of files in
the 'queue' (to download or downloading or finished downloading). in every line we should
see the % of accomplished [downloaded] Bytes. when a file is finished it stays in the list.
to add a new download, the user can click on add and a dialog box is opened to select a
file from the local storage of his computer with '.torrent' extension. let's use a modern
light theme with fun pastel colors."

## Clarifications

### Session 2026-12-29

- Q: When a download stops before it finishes (user-cancel, network/peer loss), what
  status should its row show? → A: Two extra statuses — "Paused" (user-initiated) and
  "Failed" (a problem) — so the user can tell a deliberate stop from a broken one.
- Q: When a download finishes (100%), what should torrento do with the completed file? → A:
  Leave it in a chosen download folder and do nothing else with it — no auto-open, no
  auto-run, and no "reveal in file manager" action.
- Q: How does torrento decide two `.torrent` files are the same (to block duplicates)? → A:
  By the torrent's content fingerprint (its "info hash"), so the same content is a duplicate
  even under a different file name.

## User Scenarios & Testing *(mandatory)*

<!--
  User stories are PRIORITIZED as user journeys ordered by importance (P1 first).
  Each story is independently testable: implementing just one still yields a usable
  slice. P1 alone is a viable MVP.
-->

### User Story 1 - View the Download Queue (Priority: P1)

The user opens torrento and sees the main page: a simple list of everything in the
download "queue". Each row shows the file's name, its current status (Queued,
Downloading, Paused, Failed, or Finished), and the percentage of the file's bytes that
have been downloaded. A finished download is not removed — it stays in the list so the
user can see what is complete.

**Why this priority**: This is the heart of the app. Without a readable queue, the user
has no reason to interact. P1 alone is a viable MVP: a queue the user can watch.

**Independent Test**: Seed the queue with items in each state and open the main page.
Verify every row shows a name, a status, and a progress percentage, and that a finished
item remains visible. No other story is required to demonstrate this.

**Acceptance Scenarios**:

1. **Given** the queue is empty, **when** the user opens the main page, **then** they see
   a clearly labelled empty state and the "Add" control — not a blank page.
2. **Given** the queue holds one item that has not started, **when** the user views the
   page, **then** its row shows the file name, the status "Queued", and 0% progress.
3. **Given** an item is downloading, **when** the user views its row, **then** the row
   shows the status "Downloading" and a progress percentage that reflects the fraction of
   the file's bytes downloaded.
4. **Given** an item has finished downloading, **when** the user views the list, **then**
   its row shows "Finished" with 100% and the row remains in the list.

---

### User Story 2 - Add a Download via the .torrent File Picker (Priority: P2)

The user wants to start a new download. They click an "Add" control on the main page,
which opens a native file-selection dialog restricted to `.torrent` files on their
computer. They pick one, and it appears in the queue ready to download.

**Why this priority**: Adding downloads is the action that makes the queue grow, so the
app becomes useful. It builds on the queue view (P1) but is a distinct journey.

**Independent Test**: With the main page open, click "Add", choose a `.torrent` file, and
verify a new row appears in the queue with status "Queued" and 0% progress. Cancelling the
dialog leaves the queue unchanged.

**Acceptance Scenarios**:

1. **Given** the main page, **when** the user clicks "Add", **then** a native file dialog
   opens that offers only `.torrent` files.
2. **Given** the file dialog, **when** the user selects a valid `.torrent` file, **then** a
   new row is added to the queue showing status "Queued" and 0% progress.
3. **Given** the file dialog, **when** the user cancels it, **then** no row is added and
   the queue is unchanged.

---

### User Story 3 - Watch Downloads Progress and Keep Finished Items (Priority: P3)

As a download runs, the user watches its row update in place, and when it completes the row
stays. This makes the queue feel alive and trustworthy — the user can leave it open and see
work happen, and finished items are never silently lost.

**Why this priority**: It turns the static view into a live, reassuring experience, but it
presupposes a working queue and add flow, so it comes after P1 and P2.

**Independent Test**: Start an item downloading and observe its row's percentage increase
over time; let it reach 100% and confirm the row remains, now labelled "Finished".

**Acceptance Scenarios**:

1. **Given** a row is "Downloading", **when** more of the file's bytes arrive, **then** the
   row's progress percentage increases without the user taking any action.
2. **Given** a row has reached 100%, **when** the user views the list afterward, **then**
   the row is still present and labelled "Finished".

---

### Edge Cases

- **Empty queue**: The main page shows a friendly empty state (with the "Add" control
  visible), never a blank or broken view.
- **Duplicate `.torrent`**: Selecting a `.torrent` whose content is already in the queue
  (matched by its "info hash", not its file name or path) does not create a second copy;
  the user is told it is already present.
- **Invalid or unreadable `.torrent`**: A file that cannot be read or parsed is not added,
  and the user is shown a clear, non-technical message.
- **Very long file name**: The row keeps the name readable (e.g. truncated with an
  ellipsis) without breaking the layout.
- **Window resizing**: Because the application window is resizable, the queue layout
  reflows to any window size rather than clipping or overflowing.
- **Download paused by the user**: Pausing shows "Paused" with the last progress %;
  resuming returns the row to "Downloading" without losing that %.
- **Download that fails**: A problem (lost peers, network drop, unreadable source) shows
  "Failed" with the last progress % — the row never hangs on "Downloading"; a Failed item
  can be retried.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The main page MUST display the full download queue as a list of items.
- **FR-002**: Each queue item MUST display its file name, its current status, and the
  percentage of the file's bytes downloaded.
- **FR-003**: An item's status MUST be exactly one of: Queued, Downloading, Paused,
  Failed, Finished.
- **FR-004**: When an item reaches 100% (Finished), it MUST remain in the list.
- **FR-005**: The user MUST be able to add a download by clicking an "Add" control that
  opens a native file-selection dialog restricted to `.torrent` files.
- **FR-006**: When a valid `.torrent` file is selected, a new item MUST appear in the queue
  with status "Queued" and 0% progress.
- **FR-007**: When the user cancels the file dialog, no item MUST be added and the queue
  MUST be unchanged.
- **FR-008**: A downloading item's progress percentage MUST update in place as more bytes
  are downloaded, without user action.
- **FR-009**: The interface MUST use a light theme with a pastel color palette
  (a design aesthetic, verified by design review, not an automated test).
- **FR-010**: When the queue is empty, the main page MUST show a clearly labelled empty
  state while still showing the "Add" control.
- **FR-011**: A `.torrent` whose content fingerprint ("info hash") is already in the queue
  MUST NOT be added again; the user MUST be informed it is already present. Duplicates are
  matched by content fingerprint, not by file name or path.
- **FR-012**: Selecting a `.torrent` that cannot be read or parsed MUST NOT be added; the
  user MUST be shown a clear message.
- **FR-013**: The user MUST be able to pause a downloading item (becoming Paused, keeping
  its last progress %) and resume a Paused item (becoming Downloading).
- **FR-014**: A Failed item MUST be retryable, moving it back to Queued.
- **FR-015**: Completed files MUST be saved to a user-chosen download folder; torrento MUST
  NOT auto-open, auto-run, or reveal a completed file.

### Key Entities

- **Download Queue Item**: Represents a single torrent in the queue. Attributes: content
  identifier (its "info hash", the duplicate-detection key), file name, reference to the
  source `.torrent` file, status (Queued / Downloading / Paused / Finished / Failed),
  downloaded bytes, total bytes, and derived progress percentage (0–100%).
- **Download Queue**: The ordered collection of Download Queue Items shown on the main page.
  An item's lifecycle moves Queued → Downloading → Finished; it may also enter Paused
  (user-initiated, resumable) or Failed (a problem, retryable). Finished, Paused, and
  Failed items are all retained in the list.
- **Download Folder**: The user-chosen folder completed files are saved to (FR-015). A
  single app-level value for v1; a per-item save location is out of scope.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A user can add a `.torrent` file to the queue within 10 seconds of clicking
  "Add".
- **SC-002**: A change in an item's status or progress is reflected on screen within one
  second.
- **SC-003**: 100% of finished items remain visible in the list after completion (no
  auto-removal).
- **SC-004**: At least 90% of first-time users add their first download successfully on
  the first attempt.
- **SC-005**: The main page stays fully usable and readable when the window is resized to its
  smallest and largest expected sizes.

## Assumptions

- Single-user desktop application: one local user interacts at a time.
- The application performs the actual downloading and `.torrent` parsing; this feature
  covers the queue view, progress display, and the add flow, not the download engine
  internals.
- Duplicate handling: a `.torrent` whose content ("info hash") is already in the queue is
  rejected with a message, not added a second time.
- Invalid or unreadable `.torrent` files are reported to the user and not added.
- Finished items are never auto-removed; clearing completed items is out of scope for this
  feature.
- Theme: a modern light theme with pastel colors; a dark theme is out of scope for v1.
- Queue state is for the current session; persistence across application restarts is out of
  scope for this feature and a reasonable future enhancement.
- The "Add" control is the entry point for new downloads; drag-and-drop is out of scope for
  v1.
- For v1 a download auto-starts when added (no separate "start" action); the
  Queued → Downloading transition is driven by the assumed download engine.
- Completed files are saved to a single user-chosen download folder, defaulting to the
  system Downloads folder until changed; a per-item save location is out of scope for v1.
