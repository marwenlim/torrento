# Feature Specification: Persist Queue

**Feature Branch**: `004-persist-queue`

**Created**: 2026-12-30

**Status**: Draft

**Input**: User description: "persisting queue - now i need to make the list of the queue persisted that the list (and there status) is not lost when the user quits the application. No real database is needed just some file or localstorage in the device (pick the best for this useCase)"

## Clarifications

### Session 2026-12-30

- Q: What should happen to the user's saved queue when the application is updated to a newer version that uses a different internal data format? → A: Discard old data and start fresh — no migration or backward compatibility is required. If the data format version does not match the current version, the application starts with an empty queue. The user loses their queue on a format change, but this is acceptable for the current development stage.

## User Scenarios & Testing

### User Story 1 - Queue Restored After Application Restart (Priority: P1)

The user has added several torrents, some are downloading, some are paused, and some have finished. They close the application and later reopen it. The queue is exactly as they left it: the same torrents, in the same order, with the same statuses and progress where applicable.

**Why this priority**: This is the core problem the feature solves. Without it, every time the user quits the app they lose their entire download list and must re-add every torrent. This is the most disruptive gap in the current product — the pause feature (003) explicitly deferred persistence to this feature.

**Independent Test**: Add three torrents to the queue, let one finish, pause a second, and leave the third downloading. Quit the application. Reopen it. Verify that all three torrents appear with their correct statuses and that the finished torrent shows 100%.

**Acceptance Scenarios**:

1. **Given** the user has a queue with at least one torrent in each of the statuses "Downloading", "Paused", "Finished", and "Queued", **When** the user quits the application and reopens it, **Then** all four torrents are visible in the queue with the statuses and progress they had when the application was closed.
2. **Given** the user has a queue with torrents, **When** the user quits the application and reopens it, **Then** the queue is presented without the user needing to click a "Load" or "Restore" button — restoration is automatic.
3. **Given** the user quits and reopens the application, **When** a torrent that was "Downloading" at the time of quit is restored, **Then** its status is restored to "Paused" (the download connection was lost, so it cannot remain "Downloading"), and the user can resume it manually.
4. **Given** the user quits and reopens the application, **When** a torrent that was "Finished" at the time of quit is restored, **Then** it remains "Finished" with 100% progress.

---

### User Story 2 - Queue Survives an Ungraceful Shutdown (Priority: P2)

The application crashes, is force-killed, or the computer loses power while the user has an active queue. When the user reopens the application, the queue is recovered from the last saved state.

**Why this priority**: Ungraceful shutdowns are common (system updates, OS-level kills). Losing the entire queue because of a crash is unacceptable and would make the application unreliable. This story ensures the persistence mechanism writes often enough that a crash does not cause significant data loss.

**Independent Test**: Add five torrents and leave them downloading. Force-kill the application process (simulate a crash). Reopen the application. Verify that the queue contains the five torrents and that no torrent is missing.

**Acceptance Scenarios**:

1. **Given** the user has an active queue of at least one torrent, **When** the application process is killed ungracefully, **Then** the next time the application is opened, the queue is restored from the most recent saved state.
2. **Given** the application is killed ungracefully while torrents are downloading, **When** the queue is restored, **Then** torrents that were "Downloading" are restored as "Paused" (their download progress up to the last save is retained).
3. **Given** the application is killed ungracefully, **When** the queue is restored, **Then** no torrent that was present before the crash is silently dropped from the queue.

---

### User Story 3 - First Launch Shows an Empty Queue (Priority: P3)

A user who installs the application for the first time (no saved queue exists yet) sees an empty queue with no errors, no corrupted state, and no crash.

**Why this priority**: The "no saved data" path must not produce a confusing error. This is a basic robustness requirement that prevents a broken first-run experience.

**Independent Test**: Delete any saved queue file from the application's data directory. Launch the application. Verify that an empty queue is shown with the "Add torrent" action available and no error message.

**Acceptance Scenarios**:

1. **Given** no saved queue exists on the device (first install or the saved data was deleted), **When** the user opens the application, **Then** an empty queue is shown and the "Add torrent" button is available — no error or crash occurs.
2. **Given** the saved queue file is corrupted or unreadable, **When** the user opens the application, **Then** an empty queue is shown and the user is not blocked from adding new torrents — a brief non-blocking notification MAY inform the user that saved data could not be loaded.

---

### Edge Cases

- **Zero torrents at quit time**: If the user adds torrents, deletes them all, and then quits, the next launch shows an empty queue (the "no saved data" path in Story 3). No corrupted empty file causes errors.
- **Queue file is being written when the app is killed**: If a write operation is interrupted mid-write by a crash, the next load MUST not crash or produce a corrupted queue. The system MUST recover from an interrupted write (e.g., by using a write-to-temp-then-rename pattern).
- **Very large queue**: The queue MAY contain hundreds of torrents. The persistence and load mechanism MUST not degrade performance unacceptably for queues up to at least 500 items.
- **Status changes while a save is in progress**: If the queue changes (a torrent finishes, a new one is added) while a save operation is running, the next save MUST reflect the most recent state, not a stale snapshot.
- **Torrent in "Failed" state at quit**: A torrent that was in the "Failed" state when the application was closed MUST be restored as "Failed" on restart. The user can retry it as before.
- **Download folder no longer exists**: If a torrent was downloading to a folder that has since been deleted or disconnected (e.g., an external drive), the torrent MUST still appear in the queue with its last-known status. No crash occurs.

## Requirements

### Functional Requirements

- **FR-001**: The system MUST persist the entire download queue (all items and their statuses) to local device storage so that the queue is restored when the application is restarted.
- **FR-002**: The following attributes of each queue item MUST be persisted: unique identifier, **infoHash (duplicate-detection key)**, display name, **source `.torrent` path**, current status, downloaded bytes, total bytes, and **creation timestamp**. The single global download folder is **not** persisted in this feature; per-item destination folders are out of scope.
- **FR-003**: The system MUST persist the queue automatically — no user action (such as clicking a "Save" button) is required. Persistence MUST occur on every state change and at application quit. (A periodic timer is out of scope; see research D4.)
- **FR-004**: On application startup, the system MUST load the persisted queue from local storage and display it without user interaction. If no persisted queue exists, an empty queue MUST be shown.
- **FR-005**: The persistence mechanism MUST NOT require an external database server, network connection, or cloud account. All storage is local to the device on which the application runs.
- **FR-006**: A torrent that was in the "Downloading" state when the application was closed or crashed MUST be restored in the "Paused" state, because the underlying download connection cannot survive a restart. The user MUST be able to resume it manually.
- **FR-007**: A torrent that was in the "Paused", "Finished", or "Failed" state when the application was closed MUST be restored in the same state, with the same progress and path.
- **FR-008**: The persistence mechanism MUST tolerate an interrupted write (crash during save) without producing a corrupted queue that prevents the next load. The system MUST recover by using the last successfully written state.
- **FR-009**: Adding a torrent to the queue, deleting a torrent, pausing a torrent, resuming a torrent, and any other status transition MUST be reflected in the persisted state at the next save — no manual save is required.
- **FR-010**: The existing features from `001-torrento-main-page` (main page, add torrent, choose download folder), `002-delete-torrent` (delete from queue), and `003-pause-torrent` (pause/resume) MUST continue to function correctly with the persistent queue — no regression.
- **FR-011**: If the persisted data file is missing (first install), corrupted, or its data format version does not match the current application version, the application MUST start with an empty queue and MUST NOT crash. No migration or backward compatibility is required for format changes.
- **FR-012**: The application MUST support a queue of at least 500 torrent items without a measurable degradation in load or save time (under 2 seconds on a standard desktop SSD).

### Key Entities

- **QueueItem** (from `001-torrento-main-page` and `003-pause-torrent`): A single torrent in the download queue. Attributes: unique ID, display name, status (Downloading, Paused, Finished, Failed, Queued), downloaded bytes, total bytes, download target path. This entity is already defined by prior features; this feature adds the persistence of these attributes.
- **QueueState**: The complete collection of QueueItems that makes up the user's current download queue. This is the unit that is persisted and restored. It includes the full list of items in their current order.
- **Local Storage File**: The on-device persistence store. For a desktop application, the most appropriate mechanism is a single data file stored in the operating system's per-user application data directory (not browser localStorage, which is scoped to a webview and is not the standard for desktop apps). The exact format is a plan-level decision; it MUST be human-inspectable and survive across operating system upgrades.

## Success Criteria

### Measurable Outcomes

- **SC-001**: After quitting and restarting the application, 100% of the torrents that were in the queue are restored with their correct statuses and progress.
- **SC-002**: After an ungraceful shutdown (crash, force-kill), 100% of the torrents that were present before the crash are restored on the next launch.
- **SC-003**: The user requires zero actions to restore the queue — no "Load", "Restore", or "Open" step is needed on startup.
- **SC-004**: First-time users (no saved data) and users with corrupted saved data both see an empty, usable queue with no crash or blocking error within 2 seconds of launch.
- **SC-005**: Load and save operations complete in under 2 seconds for a queue of 500 items on a standard desktop solid-state drive.
- **SC-006**: No regression in existing features — add, delete, pause, and resume all work identically to before this feature.

## Assumptions

- For a desktop application (Wails-based), a file-based approach in the operating system's per-user application data directory is the correct persistence mechanism. Browser `localStorage` is scoped to a webview context and is not the standard for desktop application data; it MAY not persist reliably across application updates or be accessible outside the webview. This is the "best for this use case" choice the user asked the specifier to make.
- The torrent download connection itself does not survive a restart: a torrent that was "Downloading" when the application closed will be restored as "Paused". The user must manually resume it. This is a reasonable default because the underlying peer-to-peer connection cannot be re-established without reconnecting to the tracker/peer network.
- The persisted data format is a plan-level decision. The spec requires that the format is human-inspectable and does not require an external database or service.
- The queue is a single flat list (no folders, tags, or grouping). This matches the current UI and is not expanded by this feature.
- The application writes to the data file at a reasonable interval (e.g., every few seconds) and on every significant state change (add, delete, pause, resume, status transition), so that an ungraceful shutdown loses at most a few seconds of progress.
- The "Choose download folder" dialog and the "Add torrent" flow from `001-torrento-main-page` are unchanged.
- The delete and pause/resume features from `002-delete-torrent` and `003-pause-torrent` continue to work as before; this feature makes the queue they operate on survive restarts.
- The application runs on macOS (the current development target). The persistence mechanism MUST be cross-platform-compatible (also work on Windows and Linux) because the desktop app platform is not limited to macOS.
- No backward compatibility or data migration is required when the application is updated to a new version with a different data format. The queue is discarded and starts fresh on a format version mismatch (FR-011). This is acceptable for the current early-development stage.
