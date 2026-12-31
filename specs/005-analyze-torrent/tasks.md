---
description: "Task list for the Analyze Torrent Content feature (005-analyze-torrent)"
---

# Tasks: Analyze Torrent Content

**Input**: [Design documents](./) — plan.md, spec.md, research.md, data-model.md, contracts/metadata-file-format.md, quickstart.md

**Prerequisites**: plan.md (required), spec.md (required for user stories), data-model.md, contracts/metadata-file-format.md

**Tests**: MANDATORY. Constitution VI (Behaviour-Driven Tests, NON-NEGOTIABLE) requires one BDD
suite per main use case in Given/When/Then style, and no other test style. Every new or
changed use case below has exactly one BDD suite, written first and confirmed to FAIL before
the implementation.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing.
The enriched metadata model is shared infrastructure (Foundational); each story adds its behaviour,
its BDD suite(s), and its acceptance validation on top of that model.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)
- Exact file paths are given in every description.

## Path Conventions (this project — Wails3 desktop app, module `torrento`)

- Parser (reused, extended): `internal/torrent/` (`bencode.go`, `torrent.go`, `torrent_test.go`)
- New metadata store: `internal/domain/torrentmeta/` (`metadata.go`, `metadata_test.go`)
- Wails service / orchestration: `app/queueservice.go`
- Startup wiring: `main.go`
- Frontend (no changes expected): `frontend/src/`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Establish a clean, compiling baseline and confirm zero new dependencies.

- [x] T001 Verify the baseline compiles, lints, and has zero new dependencies: run `go build ./...`, `go vet ./...`, and `task lint`; confirm `go.mod` is unchanged and no `bencode-go` (or any other parser) dependency is added (research D1, constitution V — the existing `internal/torrent/bencode.go` decoder is reused).

**Checkpoint**: Baseline green before any change.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The enriched, shared metadata model that ALL user stories depend on. No story can be
implemented or tested until this model exists.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [x] T002 Extend the parser output type and add the file/tracker value types in `internal/torrent/torrent.go`: enrich `ParsedTorrent` so it carries the full v1 metadata and add `TorrentFile` and `Tracker` value types. Fields implemented here (canonical constraints live in `data-model.md`; cite each explicitly, do not restate): `TorrentMetadata.InfoHash` (40-char hex v1 SHA-1, required, dedup key), `TorrentMetadata.Name` (non-empty), `TorrentMetadata.PieceLength` (> 0, required), `TorrentMetadata.Pieces` (raw concatenated SHA-1 bytes), `TorrentMetadata.SingleFile` (bool), `TorrentMetadata.Files` (`[]TorrentFile`), `TorrentMetadata.TotalBytes` (> 0, required), `TorrentMetadata.Trackers` (`[]Tracker`), `TorrentMetadata.WebSeeds`, `TorrentMetadata.Comment`, `TorrentMetadata.CreatedBy`, `TorrentMetadata.CreationDate`, `TorrentMetadata.Private`, `TorrentMetadata.CapturedAt`, plus `TorrentFile.Path` (non-empty segments), `TorrentFile.Length` (> 0), `Tracker.URL` (single announce URL), `Tracker.Tier` (int). Task-specific addition (not a restatement): the fields are plain JSON-serializable Go types so the metadata store (US2) can persist them as-is.

**Checkpoint**: The enriched metadata type compiles; the data model from `data-model.md` is represented.

---

## Phase 3: User Story 1 — Extract complete torrent metadata on add (Priority: P1) 🎯 MVP

**Goal**: When a valid v1 `.torrent` is added, the application parses it and captures the *complete*
metadata — information hash, piece length, pieces, file layout (single- or multi-file), trackers,
and optional fields — into the enriched object from T002. No user interface change.

**Independent Test**: Add a valid single-file and a valid multi-file `.torrent`; assert the captured
object contains every field in `data-model.md` `TorrentMetadata` (name, piece length, pieces,
files/length, trackers, and any optional fields present) — quickstart Scenarios 1 and 2.

### BDD for User Story 1 (write FIRST, confirm they FAIL before the extraction is complete)

- [x] T003 [US1] Add BDD suites to `internal/torrent/torrent_test.go` (Given/When/Then, plain language): `TestParseCompleteSingleFile` (a single-file torrent yields name, piece length, pieces, total bytes, and trackers with `SingleFile` true), `TestParseCompleteMultiFile` (a multi-file torrent yields the ordered file list with per-file paths and lengths plus the summed total), and `TestParseOptionalFields` (a torrent carrying comment / created by / creation date / url-list / private captures each). One suite per use case (constitution VI); all three live in `torrent_test.go`, so they run sequentially.

### Implementation for User Story 1

- [x] T004 [US1] Extend `internal/torrent/torrent.go` `ParseTorrent` to extract the full v1 metadata into the enriched `ParsedTorrent` from T002: piece length, `pieces`, the file layout (`files[]` with `path` segments + `length`, or single-file `length`), `announce`/`announce-list` (as `[]Tracker`), `url-list` (web seeds), and the optional fields (comment, created by, creation date, private). Reuse the existing `bencode.go` decoder — no new dependency. Task-specific addition to the canonical `TorrentMetadata.Pieces` rule (from `data-model.md`): reject a torrent whose pieces length is not a multiple of 20 (SHA-1 size) — a narrowing not fully spelled out in the canonical constraint.
- [x] T005 [US1] Wire the enriched metadata into `app/queueservice.go` `AddTorrent` so the captured object carries the full metadata from T004; keep the frontend `QueueItem` binding unchanged (the metadata is internal — no new UI). Confirm the item still appears in the queue as before.

**Checkpoint**: A valid torrent yields a complete, usable metadata object (US1 independent test).

---

## Phase 4: User Story 2 — Persist the parsed metadata and remove it on deletion (Priority: P2)

**Goal**: The captured metadata is stored (keyed by information hash) so it survives a restart and
is fetchable on demand, and it is removed when the torrent is deleted — nothing left behind.

**Independent Test**: Add a torrent, restart the app, and assert its metadata is present and
fetchable by info hash; then delete the torrent and assert its metadata is gone — quickstart
Scenarios 3 and 4.

### BDD for User Story 2 (write FIRST, confirm they FAIL before the store is complete)

- [x] T006 [US2] Add BDD suites to `internal/domain/torrentmeta/metadata_test.go` (Given/When/Then): `TestMetadataStoreSaveGet` (saving a `TorrentMetadata` then loading it back by info hash returns an equal object; a missing key returns not-found, not an error) and `TestMetadataStoreRemove` (removing a stored info hash makes it not-found, and removing an absent key is a no-op). One suite per use case (constitution VI).

### Implementation for User Story 2

- [x] T007 [US2] Create `internal/domain/torrentmeta/metadata.go`: a `Store` with `Save`, `Get(infoHash)`, and `Remove(infoHash)` over a JSON file named `metadata.json` in the OS config directory (`os.UserConfigDir()/torrento/`), mirroring the feature-004 mechanism (write-to-temp + atomic `os.Rename`, `os.MkdirAll`, version field, graceful empty-on-missing/corrupt/mismatch per `contracts/metadata-file-format.md`). The stored value is the enriched `torrent.ParsedTorrent` (the `TorrentMetadata` shape), persisted as-is — no separate type or adapter. Cite the canonical persisted shape from `data-model.md` `TorrentMetadata.*` and `TorrentFile.*`/`Tracker.*`. Task-specific additions: the file carries a `version` (mismatch discards, no migration) and the store is keyed by `TorrentMetadata.InfoHash`.
- [x] T008 [US2] Wire save-on-add and remove-on-delete into `app/queueservice.go`: after a successful add (FR-005), store the captured metadata by info hash; in `Remove`/`RemoveBatch` (FR-006), remove the metadata for each removed info hash. A failed parse must NOT store (deferred to US3/T011). Persist on quit is already handled by feature 004's `main.go` wiring.

**Checkpoint**: Metadata outlives a restart and disappears on deletion (US2 independent test).

---

## Phase 5: User Story 3 — Reject invalid or unparseable torrent files (Priority: P3)

**Goal**: A file that is not a valid v1 `.torrent` (corrupt, not bencoded, missing the info dict,
bad pieces, or v2/hybrid) is rejected with a clear message and leaves the queue and store
unchanged — no partial metadata stored.

**Independent Test**: Try to add a non-`.torrent` file, a `.torrent` missing the info dict, and a
v2/hybrid torrent (`info.metainfo` present); assert each is rejected and no metadata is stored —
quickstart Scenarios 5, 6, and the invalid-input cases.

### BDD for User Story 3 (write FIRST, confirm they FAIL before the rejection is complete)

- [x] T009 [US3] Add BDD suites to `internal/torrent/torrent_test.go` (Given/When/Then): `TestRejectUnsupportedVersion` (a torrent whose `info` dict has `metainfo` is rejected as an unsupported version, FR-011) and a strengthened/added `TestParseInvalid` covering non-bencode, missing `info`, zero/absent piece length, and a pieces length that is not a multiple of 20 — each yields an error (FR-008). One suite per use case (constitution VI).

### Implementation for User Story 3

- [x] T010 [US3] Implement rejection in `internal/torrent/torrent.go`: reject non-bencode input, a missing `info` dict, a missing/zero `piece length`, and a pieces length not a multiple of 20, and reject v2/hybrid via the presence of `info.metainfo` (research D3, FR-011), returning a structured error; ensure a rejected torrent produces no partial extraction. These narrow the canonical `data-model.md` `TorrentMetadata` "required" fields (`TorrentMetadata.PieceLength` > 0, `TorrentMetadata.TotalBytes` > 0) and the pieces multiple-of-20 rule into hard rejections.
- [x] T011 [US3] Surface the rejection in `app/queueservice.go`: map the parser error to the user-facing `AddError` (extend the existing `Code: "unreadable"`, adding an `"unsupported version"` code for v2/hybrid), and confirm that on any failure neither the queue item nor the metadata store (T008) is touched — the add is all-or-nothing (FR-008). Depends on T010 and T008.

**Checkpoint**: Invalid and out-of-scope torrents are rejected without side effects (US3 independent test).

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Quality gates, regression safety, and end-to-end validation across all stories.

- [x] T012 Run the quality gates required by the constitution on the changed code: `gofmt -l .`, `go vet ./...`, and `task lint` (which also runs `svelte-check`/`tsc` on the unchanged frontend), plus `go test ./internal/torrent/ ./internal/domain/torrentmeta/ -v` (all BDD suites green, including the pre-existing `TestParseRealTorrent`/`TestBencodeRoundTrip`).
- [x] T013 [P] Execute the manual scenarios in `quickstart.md` (Scenarios 1–7: single-file, multi-file, restart survival, delete-removes-metadata, invalid rejected, v2/hybrid out of scope, tracker-less accepted) and record pass/fail.
- [x] T014 [P] Confirm the frontend needs no change: verify the Wails `QueueItem` binding is unchanged and no new UI was added (metadata is internal); update `README.md` to document that parsed torrent metadata is now persisted in the config directory and removed on deletion.
- [x] T015 [P] Validate SC-005: confirm a typical-to-large torrent parses in under 1 second — the existing `TestParseRealTorrent` (a ~750 MB torrent) already runs in sub-milliseconds; time it once and record the observed duration in `quickstart.md` (or add a light timing check).

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately.
- **Foundational (Phase 2)**: Depends on Setup — BLOCKS all user stories. T002 defines the shared model.
- **User Stories (Phase 3+)**: All depend on Foundational (Phase 2).
  - US1 → US2 → US3 follow the spec's priority order (P1, P2, P3).
- **Polish (Phase 6)**: Depends on all desired user stories being complete.

### User Story Dependencies

- **US1 (P1)**: Can start after Foundational (Phase 2). No dependency on US2/US3.
- **US2 (P2)**: Can start after US1; reuses the enriched model (T002) and the add flow (T005) but is independently testable via the store's own BDD suites.
- **US3 (P3)**: Can start after US1; the parser-level rejection (T010) is independently testable, and the no-side-effect guarantee (T011) builds on the store from US2.

### Within Each User Story

- BDD suites are written and confirmed to FAIL before the corresponding implementation.
- Models (T002) precede extraction (T004), extraction precedes wiring (T005), store (T007) precedes
  save/remove wiring (T008).
- Each story is complete and independently testable before moving to the next priority.

### Parallel Opportunities

- Within Phase 2, T002 is a single foundational task.
- Within a story, the BDD-test task and the implementation task are TDD-sequential (test first, fail,
  then implement) and touch different files, so they are **not** parallel.
- In Polish, T013, T014, and T015 are independent → run in parallel.
- Once Phase 2 is done, the three stories can be staffed in parallel if capacity allows (each is
  independently testable); T011 (US3 no-side-effect) depends on T008 (US2 store).

---

## Parallel Example: User Story 1

```text
# After Phase 2 (Foundational) is complete, in TDD order:
T003  "Add BDD suites TestParseCompleteSingleFile / TestParseCompleteMultiFile /
       TestParseOptionalFields in internal/torrent/torrent_test.go"   (must FAIL first)
T004  "Extend internal/torrent/torrent.go ParseTorrent to extract the full v1 metadata"
T005  "Wire the enriched metadata into app/queueservice.go AddTorrent (binding unchanged)"
# Then validate via quickstart Scenarios 1 and 2.
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (baseline green, zero new deps).
2. Complete Phase 2: Foundational (the enriched `ParsedTorrent` + `TorrentFile`/`Tracker` types).
3. Complete Phase 3: User Story 1 (complete extraction + wiring into the add flow).
4. **STOP and VALIDATE**: `go test ./internal/torrent/ -run TestParseComplete -v` and quickstart Scenarios 1–2.
5. Demo if ready — a valid torrent now yields a complete metadata object.

### Incremental Delivery

1. Complete Setup + Foundational → shared model ready.
2. Add User Story 1 → test independently → demo (MVP! — complete metadata captured).
3. Add User Story 2 → verify persist + remove → demo (metadata survives restart, gone on delete).
4. Add User Story 3 → verify rejection + no side effects → demo (invalid/out-of-scope rejected).
5. Each story adds value without breaking the previous ones.

### Parallel Team Strategy

With multiple developers:

1. Team completes Setup + Foundational together.
2. Once Phase 2 is done:
   - Developer A: User Story 1 (extraction + wiring)
   - Developer B: User Story 2 (store + save/remove) — after A's extraction exists
   - Developer C: User Story 3 (rejection + no-side-effect) — after B's store exists for T011
3. Stories complete and integrate independently.

---

## Notes

- `[P]` tasks = different files, no dependency on an incomplete task.
- `[Story]` label maps a task to a user story for traceability.
- Each user story is independently completable and testable on top of the Foundational model.
- FR-009 (dedup by information hash) is satisfied by the existing `DownloadQueue.AddTorrent`
  behaviour; it needs no new task — the new metadata store is keyed by the same hash, so dedup
  extends automatically.
- BDD suites are MANDATORY here (constitution VI) — every use case has exactly one suite; no other test style.
- Confirm BDD suites FAIL before the behaviour they assert is complete.
- Commit after each task or logical group.
- Stop at any checkpoint to validate the story independently.
- Avoid: vague tasks, same-file conflicts within a phase, cross-story dependencies that break independence.
