# Feature Specification: Analyze Torrent Content

**Feature Branch**: `005-analyze-torrent`

**Created**: 2026-12-30

**Status**: Draft

**Input**: User description: "analyzing the torrent content — When a torrent is added, I need to analyze the content and create an object that contains all its information (metadata, pieces…) using the BitTorrent specification, using an existing library to simplify the implementation (e.g. bencode-go). This information should be stored in the storage when a torrent is added and deleted when the torrent is deleted. The list of data to be extracted from the file should be enough to make later (in another feature) the connection to the trackers and download the file(s) behind the torrent URL."

## Clarifications

### Session 2026-12-30

- Q: Should this feature support only v1 torrents, or also v2/hybrid torrents, when parsing and capturing their metadata? → A: v1 torrents only; v2/hybrid torrents are out of scope and deferred to a later feature.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Extract complete torrent metadata when a torrent is added (Priority: P1)

When the user adds a torrent, the application reads the selected `.torrent` file,
parses it according to the BitTorrent specification, and builds a complete metadata
object for that torrent — its identity, file layout, piece information, and the
trackers it should contact. The parsed metadata is captured as part of adding the
torrent, so that a future feature can use it to connect to trackers and download the
files.

**Why this priority**: This is the core of the feature. Without a correctly parsed,
complete metadata object, neither the future download feature nor any display of the
torrent's files can work. It is the single most valuable and foundational slice.

**Independent Test**: Add any valid single-file or multi-file `.torrent` and confirm
the application captures the torrent's name, total size, individual file list, piece
information, and tracker URL(s), and that the captured object contains every field a
download would need. Deliverable: a valid torrent yields a complete, usable metadata
object with no manual step.

**Acceptance Scenarios**:

1. **Given** a valid single-file `.torrent` on the user's device, **When** the user adds it, **Then** the application produces a metadata object containing the torrent's name, total size, piece length, pieces, and tracker URL(s).
2. **Given** a valid multi-file `.torrent`, **When** the user adds it, **Then** the application produces a metadata object that includes the ordered list of files (each with its name and size) and the total size of all files combined.
3. **Given** a torrent whose metadata is captured, **When** the fields are inspected, **Then** the object includes the information hash, piece length, the pieces, the file layout, and the tracker URL(s) — i.e. everything needed to connect to trackers and download the files.
4. **Given** a torrent with optional metadata present (a comment, the creating client, a creation date, web-seed URLs, or a "private" flag), **When** the application parses it, **Then** those fields are also captured when present.

---

### User Story 2 - Persist the parsed metadata and remove it on deletion (Priority: P2)

The captured metadata for each torrent is stored in the application's storage so it
survives a restart and is available to the future download feature. When a torrent is
removed from the queue, its stored metadata is removed too, so nothing is left behind.

**Why this priority**: Persistence and cleanup make the captured metadata durable and
keep storage consistent with the queue. It builds on the existing delete and persist
behaviour and is the second slice of value after the metadata can be captured.

**Independent Test**: Add a torrent, restart the application, and confirm the torrent's
metadata is still present; then delete the torrent and confirm its stored metadata is
gone. Deliverable: metadata outlives a restart and disappears on deletion.

**Acceptance Scenarios**:

1. **Given** a torrent whose metadata has been captured, **When** the application is restarted, **Then** the torrent's metadata is available again from storage.
2. **Given** a torrent that is deleted from the queue, **When** the deletion completes, **Then** the torrent's stored metadata is also removed and not retrievable.
3. **Given** many torrents added over time, **When** the application runs, **Then** each torrent's metadata is stored keyed to that torrent so it can be retrieved for that torrent specifically.

---

### User Story 3 - Reject invalid or unparseable torrent files (Priority: P3)

If the selected file is not a valid `.torrent` (corrupt, not in the expected encoded
format, or missing the required torrent information), the application must not add it
and must tell the user, leaving the queue unchanged.

**Why this priority**: Graceful failure prevents corrupt input from polluting the queue
or storage and keeps the user informed. It protects the integrity of the captured data
but is a defensive concern that comes after the happy path.

**Independent Test**: Attempt to add a corrupt or non-`.torrent` file and confirm the
application reports a clear problem, does not add the item, and leaves the existing
queue and storage untouched. Deliverable: invalid input is rejected without side
effects.

**Acceptance Scenarios**:

1. **Given** a file that is not a valid `.torrent` (corrupt or not in the expected format), **When** the user tries to add it, **Then** the application shows a clear error and the queue is unchanged.
2. **Given** a `.torrent`-shaped file that is missing the required torrent information, **When** the user tries to add it, **Then** the application rejects it and shows a clear message rather than adding an incomplete item.
3. **Given** a rejected torrent, **When** the queue and storage are inspected, **Then** no partial metadata has been stored for it.

---

### Edge Cases

- **Single-file vs. multi-file torrents**: both forms appear in the wild; the application handles each, extracting a single length for the former and a file list for the latter.
- **Missing piece length or pieces**: a torrent without the data needed to verify downloaded content is treated as unparseable and rejected (Story 3).
- **No tracker and no web seed**: a torrent that names neither a tracker nor a web seed is still parsed, but the application records that it has no known source to contact; the future download feature decides how to handle it.
- **A torrent with the same content already in the queue**: duplicate content is not added twice; the metadata parsed for the existing torrent is the one kept.
- **Very large metadata**: torrents with many pieces produce large metadata; parsing and storage must remain bounded and not degrade the application.
- **Storage not yet written when deletion races**: removing a torrent whose metadata has not finished storing must not error or leave a dangling reference.
- **Restart with no stored metadata**: on first launch or after a cleared store, the application simply starts with no metadata and no error.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: When a torrent is added, the application MUST parse the selected `.torrent` file according to the BitTorrent specification and produce a metadata object for that torrent.
- **FR-002**: The parsed metadata MUST include, at minimum, the information hash, the piece length, the pieces, the file layout (a single-file length or an ordered multi-file list with per-file names and sizes), the total size, and the tracker URL(s).
- **FR-003**: The parsed metadata MUST also capture the optional standard fields when present: a comment, the creating client, the creation date, web-seed URL(s), and the "private" flag.
- **FR-004**: The captured metadata MUST be complete enough that a future feature can use it alone to connect to the torrent's trackers and download the file(s) it describes, without re-reading the original `.torrent` file.
- **FR-005**: The application MUST persist the captured metadata to the application's storage when the torrent is added, so it survives a restart.
- **FR-006**: When a torrent is deleted from the queue, the application MUST also remove its stored metadata, leaving nothing behind.
- **FR-007**: The application MUST handle both single-file and multi-file torrents.
- **FR-008**: If the selected file is not a valid `.torrent` (corrupt, not in the expected encoded format, missing the required torrent information, or missing the piece data needed to verify content), the application MUST NOT add it, MUST NOT store any metadata for it, MUST leave the existing queue and storage unchanged, and MUST inform the user of the problem.
- **FR-009**: The application MUST treat torrent content as unique by its information hash: adding a torrent whose content is already present MUST NOT create a duplicate.
- **FR-010**: The parsed metadata MUST be retrievable and associated with its torrent (by the torrent's stable identity), so the future download feature can fetch it on demand.
- **FR-011**: The application MUST parse v1 `.torrent` files only; v2 and hybrid torrents are out of scope for this feature and are deferred to a later feature.

### Key Entities

- **Torrent File**: the user-selected input; a `.torrent` file that encodes the torrent's metadata in the BitTorrent (encoded dictionary) format.
- **Torrent Metadata**: the object produced by parsing a Torrent File. Attributes: information hash (the unique content identity), piece length, pieces (the per-piece hashes used to verify downloaded data), file layout (a single-file length, or an ordered list of files each with a relative path and size), total size, tracker URL(s), and optional fields (comment, creating client, creation date, web-seed URL(s), private flag). Relationship: one Torrent File yields one Torrent Metadata; the metadata is stored and retrieved by the torrent's identity.
- **Download Queue Item**: the existing entry in the user's download list; it now carries, or references, the Torrent Metadata captured for it. Relationship: each item has at most one Torrent Metadata; deleting the item removes the metadata (FR-006).
- **Persistent Store**: the application's storage location for captured metadata, reused from the existing persistence approach. Relationship: holds one Torrent Metadata per active torrent, keyed to that torrent.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of valid `.torrent` files added are parsed and their complete metadata captured without error.
- **SC-002**: For every parsed torrent, the captured metadata contains all fields required to connect to trackers and download the files (information hash, piece length, pieces, file layout, total size, tracker URL(s)); a future feature can begin a download from the stored metadata alone.
- **SC-003**: 100% of invalid or unparseable `.torrent` files are rejected with a clear message and leave the queue and storage unchanged (no partial metadata stored).
- **SC-004**: 100% of deleted torrents have their stored metadata removed; no orphaned metadata remains after deletion.
- **SC-005**: Parsing a typical `.torrent` (a few kilobytes to a few hundred kilobytes of encoded metadata) completes in under 1 second, and metadata remains available after a restart.

## Assumptions

- **"The storage" means the application's existing local persistence.** Captured metadata is stored with the same approach the application already uses for its download list (feature "persist-queue"), so the two stay in sync. The exact format and location are a planning decision, not a user-facing one.
- **The parsed metadata is consumed internally by a future download feature.** This feature's job is to capture, store, and retrieve the metadata; it does not itself contact trackers or download files. No new user interface is required by this feature; the torrent's name and size may continue to display as before.
- **Parsing uses the BitTorrent (encoded dictionary / "bencode") format for v1 torrents** as defined by BEP-0003 (single-file and multi-file layouts) with the standard tracker extensions; v2 and hybrid torrents (BEP-0052 / BEP-0053) are out of scope and deferred to a later feature. A mature, maintained parsing library may be used to implement this; the choice is a planning detail.
- **A torrent that names neither a tracker nor a web seed is still parsed** but recorded as having no known source; rejecting it is left to the future download feature.
- **Duplicate detection by information hash already exists** from the main-page and delete-torrent features; this feature supplies the information hash that the existing dedup relies on, without changing dedup behaviour.
- **Metadata completeness defaults to "capture all parsed fields."** The application stores the full parsed metadata (a superset of what any future download needs), which satisfies "all its information" and FR-004 simultaneously.
- **Standard metadata sizes** are expected; extremely large metadata is a known edge case (FR/edge cases) that must not degrade the application, but no specific maximum is imposed in this specification.
