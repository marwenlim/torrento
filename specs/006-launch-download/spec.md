# Feature Specification: Launch Torrent Download

**Feature Branch**: `006-launch-download`

**Created**: 2026-12-31

**Status**: Draft

**Input**: User description: "launch torrent download — when a torrent is added and its content is correctly read, we should automatically launch the connection to the tracker to begin downloading the bytes of each file behind the torrent. Each file should be launched independently of the other torrents. Be sure that the concurrency is well configured and managed between the different downloads."

## Clarifications

### Session 2026-12-31

- Q: How far should this feature take a download? → A: Full end-to-end — retrieve the data, verify it against the torrent's content, and write the complete file(s) to the download folder, then mark the torrent "Finished".
- Q: What should the managed concurrency limit cap? → A: A global cap on how many torrents download at once (the oldest-waiting starts next when a slot frees); a cap on peer connections within a single torrent is out of scope.
- Q: What is "launched independently of the other torrents"? → A: Per-torrent — each whole torrent (all of its files together) downloads in its own parallel lane; selective per-file downloading is out of scope.

- Q: When a torrent that has only partially downloaded is resumed (after a pause, a retry, or an app restart), should it continue from the data it already received, or start over? → A: Continue from partial — resume reuses the data already received; nothing is re-downloaded.
- Q: How should the user set the concurrency limit (FR-008)? → A: A control on the main queue screen to raise or lower the global limit, saved with the queue so it persists across a restart.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Automatically begin downloading a newly added torrent (Priority: P1)

The moment the user adds a torrent and the application has read and understood its
content, the application connects to the torrent's tracker on the user's behalf and
begins retrieving the data that makes up the torrent's file(s) — with no second
"start" or "download" action from the user. The torrent's row changes from waiting
to active, and the user can watch its progress.

**Why this priority**: This is the core of the feature. The whole point is that adding
a torrent immediately starts its download. Without this, the prior features (adding,
reading, and storing a torrent's content) produce a queued item that never actually
downloads. It is the single most valuable slice and the minimum viable product for
this feature.

**Independent Test**: Add a valid torrent and, without any further action, observe that
the application reaches out to the torrent's tracker and the item's status becomes
active and its progress begins to advance. Deliverable: a single add action produces a
live, progressing download with no follow-up step.

**Acceptance Scenarios**:

1. **Given** the user adds a valid torrent, **When** the application finishes reading its content, **Then** the application automatically connects to the torrent's tracker and the item's status becomes "Downloading" with no additional user action.
2. **Given** a torrent whose download has just started, **When** the user watches its row, **Then** the row shows the active "Downloading" state and progress advances as data arrives.
3. **Given** a torrent that finishes receiving all of its data, **When** every part has been received, **Then** the item's status becomes "Finished" and its progress reaches 100%.
4. **Given** a torrent whose tracker cannot be reached or no data can be retrieved, **When** the attempt fails, **Then** the item's status becomes "Failed" and the user is informed, while the rest of the queue is unaffected.
5. **Given** a torrent that has already finished and is sitting in the queue, **When** the application is running, **Then** it is not re-downloaded and remains "Finished".

---

### User Story 2 - Download every torrent independently and in parallel (Priority: P2)

Each torrent downloads on its own, in its own lane, so that adding or finishing one
torrent does not stop, slow, or wait on any other. While one torrent is downloading,
another may be downloading at the same time; a failure in one torrent leaves the others
running. The user can add several torrents and watch several progress at once.

**Why this priority**: The user explicitly asked that downloads be "launched
independently of the other torrents." This independence is what makes a multi-torrent
queue feel like a real downloader rather than a single serial job. It builds directly
on the automatic launch of Story 1 and is the second slice of value.

**Independent Test**: Add two or more torrents at the same time and confirm more than
one is downloading at once; then make one of them fail and confirm the others continue.
Deliverable: multiple active, independent downloads that do not block or break one
another.

**Acceptance Scenarios**:

1. **Given** two valid torrents are added, **When** both have begun downloading, **Then** at least two downloads are active at the same time, each progressing without waiting for the other to finish.
2. **Given** one active torrent fails to reach its tracker, **When** the failure is reported, **Then** every other active or waiting torrent keeps downloading and is not interrupted.
3. **Given** a torrent is removed from the queue while others are downloading, **When** the removal happens, **Then** only that torrent stops and the others are unaffected.
4. **Given** the user adds a torrent while several are already downloading, **When** the new torrent is read, **Then** it starts in its own lane without pausing or reordering the ones already active.

---

### User Story 3 - Keep the number of simultaneous downloads in check (Priority: P3)

When many torrents are waiting or active at once, the application does not try to
download all of them at full strength at the same time. Instead it manages how many
downloads run at once so the application stays responsive and does not overwhelm the
user's machine or connection. Waiting torrents are picked up as active ones finish, in
a predictable order.

**Why this priority**: The user explicitly asked that "concurrency is well configured
and managed between the different downloads." Without a managed limit, adding many
torrents would open an unbounded number of simultaneous connections. This is the third
slice of value: it makes parallel downloads safe and predictable at scale.

**Independent Test**: Add many torrents at once and confirm only a bounded number are
active simultaneously; when one finishes, the next waiting one becomes active.
Deliverable: a configurable, bounded number of simultaneous downloads with a fair,
predictable wait queue.

**Acceptance Scenarios**:

1. **Given** more torrents are waiting than the application allows to run at once, **When** the limit is reached, **Then** additional torrents stay in the "Queued" state instead of all starting at once.
2. **Given** a torrent finishes while others are waiting, **When** a slot frees up, **Then** the next waiting torrent (in a predictable, oldest-first order) becomes active.
3. **Given** the application is running many torrents, **When** downloads proceed, **Then** the application stays responsive and does not open more simultaneous downloads than the configured limit allows.
4. **Given** the limit is changed, **When** the change takes effect, **Then** active downloads respect the new limit and waiting torrents start or stop to match it.

---

### Edge Cases

- **No tracker and no web seed**: a torrent that names neither a tracker nor a web seed still enters the queue, but its download cannot be started; the item is left in a clear, non-broken state (not "Downloading") and the user is told it has no source to reach.
- **Tracker temporarily unreachable**: a transient failure to reach a tracker or peers is retried with backoff rather than immediately failing the torrent; only a sustained failure moves the item to "Failed".
- **Adding a torrent whose content is already in the queue**: duplicate content is not launched a second time; the existing download continues and no new lane is opened.
- **Adding a torrent whose content could not be read**: an unreadable or invalid torrent is not added and its download is not launched, leaving the queue and any active downloads untouched.
- **Removing a torrent that is mid-download**: the download for that torrent stops cleanly and its lane is released for waiting torrents; partially received data does not corrupt the rest of the queue.
- **Pausing and resuming a launch**: a "Downloading" item can be paused (freeing its lane for waiting torrents) and later resumed, consistent with the existing pause/resume behaviour.
- **Restart of the application**: torrents that were downloading before a restart are restored in a paused state (the live connection cannot survive a restart) and can be resumed; resuming continues from the data already received (it is not a restart of the download), and only newly added torrents auto-launch.
- **Running out of space or a write error**: if the destination cannot be written to, the affected torrent is marked "Failed" and reported, without stopping the other downloads.
- **Many trackers for one torrent**: a torrent may name several trackers (in tiers); the application uses them in order, trying the next when one fails, so a single bad tracker does not fail the torrent.
- **A download that stalls (no progress for a long time)**: a torrent that stops advancing is detected and handled (retried or marked "Failed") rather than sitting silently active.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: When a torrent is added and its content is correctly read, the application MUST automatically begin downloading that torrent, contacting the torrent's tracker(s) without any additional user action.
- **FR-002**: On a successful launch, the item's status MUST transition from "Queued" to "Downloading"; when all data has been received it MUST transition to "Finished"; when the download cannot succeed it MUST transition to "Failed".
- **FR-003**: The application MUST report each torrent's download progress (from 0 to 100% as data arrives) so the user can watch it advance.
- **FR-004**: Each torrent's download MUST run independently of every other torrent: the start, progress, completion, failure, pause, or removal of one torrent MUST NOT stop, block, or slow any other torrent's download.
- **FR-005**: The application MUST allow more than one torrent to download at the same time.
- **FR-006**: The application MUST limit the number of torrents that download simultaneously to a configured maximum, so that when more torrents are waiting than the limit allows, the remainder stay in the "Queued" state until a slot frees up.
- **FR-007**: When an active download finishes, is removed, or is paused and frees a slot, the application MUST start the next waiting torrent, choosing in a predictable order (oldest waiting first).
- **FR-008**: The simultaneous-download limit MUST be configurable by the user through a control on the main queue screen, so they can raise or lower how many downloads run at once; the limit MUST have a sensible default so downloads are managed without any configuration, and the chosen limit MUST persist across an app restart.
- **FR-009**: A torrent that names neither a tracker nor a web seed MUST NOT be launched as a download; it MUST remain in a clear non-downloading state with a clear indication that it has no source to reach.
- **FR-010**: A transient failure to reach a tracker or peers MUST be retried with backoff rather than immediately failing the torrent; only a sustained failure MUST move the torrent to "Failed".
- **FR-011**: When a torrent is removed or its download is stopped, the application MUST stop that download cleanly, release its slot for waiting torrents, and MUST NOT affect other active downloads.
- **FR-012**: A torrent whose content is already present in the queue MUST NOT be launched a second time; the existing download MUST continue and no additional lane MUST be opened.
- **FR-013**: A torrent whose content could not be read or validated on add MUST NOT be launched; the queue and all active downloads MUST be left untouched.
- **FR-014**: The application MUST reuse the torrent's already-parsed metadata (name, content identity, file layout, size, tracker tiers, and web seeds) to reach the tracker and retrieve the data; it MUST NOT require re-reading the original file.
- **FR-015**: When the application restarts, torrents that were downloading before the restart MUST be restored in the "Paused" state (not auto-resumed); only newly added torrents auto-launch, consistent with the existing persistence behaviour.
- **FR-016**: The existing pause, resume, retry, and delete actions MUST continue to work on downloading, paused, and failed torrents as they do today.
- **FR-017**: A sustained failure to reach a tracker or to write received data MUST mark the torrent "Failed" and inform the user, while leaving the rest of the queue running.
- **FR-018**: A download that stops advancing for an extended period MUST be detected and handled (retried or marked "Failed"), not left silently active.
- **FR-019**: Downloading data MUST be written to the user's configured download folder; if that folder cannot be written to, only the affected torrent is marked "Failed" and reported, with other downloads unaffected.
- **FR-020**: Received data MUST be verified against the torrent's content captured when the torrent was read; a torrent MUST be marked "Finished" only when all of its data has been received and verified, not merely when a tracker connection is established.

- **FR-021**: When a torrent is resumed after a pause, a retry, or an app restart, the download MUST continue from the data already received rather than re-downloading it; already-received data MUST NOT be discarded on pause or on an app restart.

### Key Entities

- **Queue Item**: the existing entry in the user's download list. It now additionally reflects the live lifecycle of an automatic download: it moves through "Queued", "Downloading", "Paused", "Finished", and "Failed", and carries its received-so-far and total size for progress.
- **Torrent Metadata**: the already-parsed and stored description of a torrent (its content identity, file layout, total size, tracker tiers, and web seeds). Relationship: one queue item is described by one Torrent Metadata; the metadata is the source the download uses to reach the tracker and know what to retrieve.
- **Active Download**: a running download for a single torrent. Attributes: the torrent it belongs to, its current progress, and the tracker/peer sources it is using. Relationship: many Active Downloads can exist at once, bounded by FR-006; each is independent of the others (FR-004).
- **Download Concurrency Limit**: the configured maximum number of torrents that may download at the same time. Relationship: governs how many Active Downloads may exist concurrently; when saturated, further torrents wait in "Queued".
- **Waiting Queue**: the ordered list of "Queued" torrents awaiting a free slot. Relationship: the next one is promoted to active when a slot frees up (FR-007), oldest first.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of valid torrents that are added and whose content is read begin downloading automatically, with no additional user action.
- **SC-002**: A user can have at least two torrents downloading at the same time, and no torrent's failure, removal, or completion stops the others.
- **SC-003**: The number of simultaneous downloads never exceeds the configured limit; with the default limit, the application remains responsive even when the user adds many torrents at once.
- **SC-004**: 100% of completed torrents show 100% progress and reach a "Finished" state; a newly finished torrent is not downloaded again.
- **SC-005**: A user can see each active torrent's progress advance from 0% toward 100%, and a torrent that cannot be reached ends in a clear "Failed" state with an explanation, without the rest of the queue breaking.
- **SC-006**: When more torrents are waiting than the limit allows, the next waiting torrent (oldest first) starts automatically as soon as a slot frees up, with no user action.

## Assumptions

- **Auto-launch is triggered by the add action.** A torrent auto-downloads when it is added and its content is correctly read. Torrents restored from storage after a restart are NOT auto-resumed: they come back "Paused" (the live connection cannot survive a restart), consistent with the existing persistence behaviour, and are started by the existing resume action.
- **"Independently of the other torrents" means per-torrent parallelism.** The unit that is launched in its own lane and runs in parallel is the whole torrent (all of its files together), not individual files within a multi-file torrent; selective per-file downloading is out of scope.
- **The tracker source and content come from the already-parsed metadata.** The download uses the tracker tiers and web seeds and the file layout/size captured when the torrent was added and stored (a prior feature); the application does not re-read the original file and does not need a new UI to start a download.
- **The simultaneous-download limit is configurable with a sensible default.** A default limit bounds how many torrents download at once even with no configuration (a modest default that keeps the application responsive); the user may raise or lower it through a control on the main queue screen, and the chosen value persists across a restart. Only the exact default value is left as a planning decision.
- **Concurrency management is a global cap on active downloads.** "Concurrency is well configured and managed between the different downloads" means a limit on how many torrents download simultaneously (a global active-download cap) plus a fair oldest-first promotion from the waiting queue. A cap on peer connections within a single torrent is out of scope.
- **Depth of "download" is end-to-end.** "Begin downloading the bytes of each file" means retrieving the torrent's data, verifying it against the content captured when the torrent was read, and writing the resulting file(s) to the user's download folder, then marking the torrent "Finished". Establishing the tracker/peer connection is a prerequisite, not the end of the feature.
- **Duplicate content is detected by content identity**, reusing the dedup that already exists; a duplicate is not launched a second time.
- **Tracker reachability is not guaranteed.** The application retries transient tracker/peer failures and only marks a torrent "Failed" after a sustained failure; a torrent with no tracker and no web seed is never launched.
- **The download folder is the existing configured destination** (already exposed by a prior "download folder" capability); a write failure there fails only the affected torrent.
- **v1 torrents only.** Consistent with prior features, only v1 torrents are in scope; v2/hybrid torrents are rejected on add and are never launched.
