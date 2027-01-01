---
description: "Task list for the Launch Torrent Download feature (006-launch-download)"
---

# Tasks: Launch Torrent Download

**Input**: [Design documents](./) — plan.md, spec.md, research.md, data-model.md, contracts/settings-file-format.md, contracts/download-ui-contract.md, contracts/bittorrent-v1-protocol.md, quickstart.md

**Prerequisites**: plan.md (required), spec.md (required for user stories), data-model.md, contracts/

**Tests**: MANDATORY. Constitution VI (Behaviour-Driven Tests, NON-NEGOTIABLE) requires one BDD
suite per main use case in Given/When/Then style, and no other test style. Network I/O is
hidden behind the interfaces in `contracts/bittorrent-v1-protocol.md §4` (research D8), so
every suite below runs against in-memory doubles — fast and flake-free. Each new or changed
use case has exactly one BDD suite, written first and confirmed to FAIL before its
implementation.

**Organization**: Tasks are grouped by user story to enable independent implementation and
testing. The engine plumbing and the `DownloadManager` skeleton are shared infrastructure
(Foundational); each story adds its behaviour, its BDD suite(s), and its acceptance
validation on top.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)
- Exact file paths are given in every description.

## Path Conventions (this project — Wails3 desktop app, module `torrento`)

- New engine: `internal/bittorrent/` (`ports.go`, `tracker.go`, `peer.go`, `client.go`,
  `pieces.go`, `allocator.go`, and matching `*_test.go`)
- New concurrency scheduler: `internal/domain/download/` (`manager.go`, `manager_test.go`)
- New settings store: `internal/domain/settings/` (`settings.go`, `settings_test.go`)
- Reused: `internal/torrent/` (bencode codec + `ParsedTorrent`), `internal/domain/queue/`
  (state machine + persistence — **unchanged** shape/contract)
- Wails service / orchestration: `app/queueservice.go`
- Startup wiring: `main.go`
- Frontend: `frontend/src/pages/QueuePage.svelte`, `frontend/src/components/ConcurrencyControl.svelte`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Establish a clean, compiling baseline and confirm zero new dependencies.

- [X] T001 [P] Verify the baseline compiles, lints, and has zero new dependencies: run `go build ./...`, `go vet ./...`, `gofmt -l .`, and `task lint`; confirm `go.mod` is unchanged and **no** BitTorrent library (e.g. `github.com/anacrolix/torrent`) is added (research D1, constitution V — the engine is built from the standard library plus the existing `internal/torrent` bencode codec).

**Checkpoint**: Baseline green before any change.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The shared engine plumbing and the `DownloadManager` skeleton that ALL user
stories depend on. No story can be implemented or tested until these exist.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [X] T002 [P] Create `internal/bittorrent/ports.go`: define the network-abstraction interfaces `Announcer` (`Announce(Tracker, event) ([]Peer, error)`), `PeerConn` (handshake + request/piece stream), `PieceWriter` (allocate `.part`, write a piece, verify, finalize), and `PieceSource` (produce a piece for a request), exactly as specified in `contracts/bittorrent-v1-protocol.md §4` (research D8), so the real adapters and the BDD in-memory doubles both compile against them. No story depends on any one adapter yet.
- [X] T003 [P] Create `internal/bittorrent/pieces.go`: piece-index math and SHA-1 verification of a single piece against `info.pieces` (pure `crypto/sha1`, no network). Cite the canonical `data-model.md` `ActiveDownload.Metadata.Pieces` (the per-piece SHA-1 hashes) and `TorrentMetadata.PieceLength`. Task-specific addition (narrows the canonical "verify" rule): a piece is "have" only when its SHA-1 equals the matching 20-byte slice; a mismatch is not a "have" and must be re-requested (FR-020).
- [X] T004 Create `internal/domain/download/manager.go`: the `DownloadManager` skeleton — a `cap` field (initial value the literal `5`, the provisional default; the canonical `DefaultMaxActiveDownloads` constant and its `settings.json` wiring come later in T021/T022, per `data-model.md` `Settings.MaxActiveDownloads`), an `active` set, and a `waiting` list; `Launch(id)` starts one goroutine per torrent via the `internal/bittorrent` engine interfaces (T002) and `Stop(id)` cancels that torrent's context and frees its slot. No cap enforcement or promotion yet. Cite the canonical `data-model.md` `DownloadManager.cap`, `DownloadManager.active`, `DownloadManager.waiting`. Depends on T002.

**Checkpoint**: Engine plumbing + manager skeleton compile; the data model from `data-model.md`
is represented. User story implementation can now begin.

---

## Phase 3: User Story 1 — Automatically begin downloading a newly added torrent (Priority: P1) 🎯 MVP

**Goal**: When a valid v1 `.torrent` is added and read, the application **automatically**
launches a download — connect to the tracker, reach peers, retrieve and verify the pieces,
assemble the file(s) into the download folder — driving the queue item
`Queued → Downloading → Finished` (or `Failed`), with live progress, and no second user
action. This is the end-to-end engine.

**Independent Test**: Add a valid v1 `.torrent` (with a reachable tracker, via the
doubles in BDD and via a public tracker manually) and, with no further action, observe the
row move to `Downloading`, progress advance to 100%, the file(s) appear in the download
folder, and the row reach `Finished` — quickstart Scenarios 1 and 4.

### BDD for User Story 1 (write FIRST, confirm they FAIL before the behaviour is complete)

- [X] T005 [US1] Add BDD suites to `internal/bittorrent/tracker_test.go` (Given/When/Then): `TestTrackerAnnounceHTTP` (a BEP-0003 HTTP announce builds the right bencoded query and parses a compact-peers response), `TestTrackerAnnounceUDP` (a BEP-0015 connect→announce round-trip via a `Announcer` double echoes the transaction id and returns peers), and `TestTrackerTiersAndBackoff` (a failing tier falls through to the next; a transient failure backs off and a sustained one returns failure). One suite per use case (constitution VI); all in `tracker_test.go`, so sequential.
- [X] T006 [US1] Add BDD suites to `internal/bittorrent/peer_test.go` (Given/When/Then): `TestPeerHandshakeAndBitfield` (a `PeerConn` double exchanges the `pstr`/`info_hash`/`peer_id` handshake and a BEP-0010 extended `bitfield`, and the engine records which pieces the peer has). One suite per use case.
- [X] T007 [US1] Add BDD suites to `internal/bittorrent/pieces_test.go` (Given/When/Then): `TestPieceVerify` (a piece whose SHA-1 matches `info.pieces` is accepted as "have"; a corrupted piece is rejected and re-requested, FR-020). One suite per use case. Depends on T003.
- [X] T008 [US1] Add BDD suites to `internal/bittorrent/allocator_test.go` (Given/When/Then): `TestAllocateAndAssemble` (writing pieces to a `.part` and finalizing atomically renames it to the final `info.name` for a single-file torrent and to the `info.files[]` layout for a multi-file torrent, FR-002/FR-019). Cite the canonical `data-model.md` "Allocator / `.part` file" rows (Location, Completion). One suite per use case.
- [X] T009 [US1] Add a BDD suite to `internal/domain/download/manager_test.go` (Given/When/Then): `TestLaunchAuto` (a launched torrent drives `Queued → Downloading → Finished` end-to-end through the engine doubles, with progress advancing 0→100, FR-001/FR-002/FR-003/SC-001). One suite per use case.

### Implementation for User Story 1

- [X] T010 [US1] Implement `internal/bittorrent/tracker.go`: the `Announcer` over HTTP (`net/http`, BEP-0003) and UDP (`net`, BEP-0015), with tier ordering and retry/backoff, using the existing `internal/torrent` bencode codec (no new dependency). Satisfies T005. Depends on T002.
- [X] T011 [US1] Implement `internal/bittorrent/peer.go`: the `PeerConn` TCP handshake + extended handshake + `bitfield`/`have`/`request`/`piece`/`choke`/`interested` messages, using `net` + the bencode codec. Satisfies T006. Depends on T002.
- [X] T012 [US1] Implement `internal/bittorrent/allocator.go`: `.part` allocation and atomic rename to the final file(s) (single- and multi-file), with a write failure that fails only the owning torrent (FR-019). Satisfies T008. Cite `data-model.md` "Allocator / `.part` file" (Location, Failure). Depends on T002.
- [X] T013 [US1] Implement `internal/bittorrent/client.go`: the per-torrent download loop — announce (T010) → connect peers (T011) → request pieces in parallel → verify via T003 → write via T012 → on all pieces verified, finalize; report progress. Also detect a stall: if no progress for `StallTimeout` (a named constant, default **5 min**), retry with backoff or mark the torrent `Failed` (FR-018); add BDD `TestStallDetection` to `internal/bittorrent/client_test.go` FIRST (TDD). Satisfies T009. Cite the canonical `data-model.md` `ActiveDownload.TorrentID`, `ActiveDownload.InfoHash`, `ActiveDownload.Metadata`, `ActiveDownload.Progress`, `ActiveDownload.context`, `ActiveDownload.partPath`. Depends on T010, T011, T012, T003.
- [X] T014 [US1] Wire auto-launch into `app/queueservice.go` `AddTorrent`: after a successful add, call `manager.Launch(item.ID)`; the manager drives the existing queue transitions (`StartDownload`/`UpdateProgress`/`SetFailed`/finish) and feeds progress into the existing `queue:update` event (FR-001/FR-002/FR-003). The frontend `QueueItem` binding is unchanged (progress already renders). Depends on T004, T013.
- [X] T015 [US1] Add BDD suite `TestResumeFromPart` to `internal/bittorrent/allocator_test.go` (Given/When/Then) FIRST and confirm it FAILS (a resume re-checks the `.part` against `info.pieces`, skips valid pieces, and does not re-download — FR-021/SC-004), then implement the resume/restart re-check: in `internal/bittorrent/` + `app/queueservice.go` `Resume` and `main.go`, on resume re-check the `.part` against `info.pieces` and skip valid pieces (FR-021, research D4); on restart, `Downloading → Paused` then a resume re-checks (FR-015). Cite the canonical `data-model.md` "Allocator / `.part` file" (Resume). Depends on T012, T013.

**Checkpoint**: Adding a valid torrent auto-starts a full download that finishes on its own
(US1 independent test, quickstart Scenarios 1, 4, and 5).

---

## Phase 4: User Story 2 — Download every torrent independently and in parallel (Priority: P2)

**Goal**: Multiple torrents download at once, each in its own lane, so that one torrent's
start, finish, failure, pause, or removal never stops, blocks, or slows the others.

**Independent Test**: With the cap ≥ 2, add two reachable torrents and confirm both
`Downloading` at once (SC-002); make one fail and confirm the other continues (FR-004) —
quickstart Scenario 2.

### BDD for User Story 2 (write FIRST, confirm they FAIL before the behaviour is complete)

- [X] T016 [US2] Add BDD suites to `internal/domain/download/manager_test.go` (Given/When/Then): `TestParallelDownloads` (two launched torrents are active and progressing simultaneously, FR-005/SC-002) and `TestFailureIsolation` (one torrent's failure, removal, or completion leaves the others running, FR-004/FR-017). One suite per use case; both in `manager_test.go`, so sequential.

### Implementation for User Story 2

- [X] T017 [US2] Extend `internal/domain/download/manager.go` so multiple active downloads run concurrently as independent goroutines with a contained failure domain — each `Stop`/failure cancels only that torrent's `context` and frees its slot, never touching the others (FR-004). Cite the canonical `data-model.md` `DownloadManager.active` and `ActiveDownload.context`. Satisfies T016. Depends on T004, T016.
- [X] T018 [US2] Wire contained stop into `app/queueservice.go` `Remove`/`RemoveBatch`/`Pause`: stop only the affected download(s) and free the slot so the others continue (FR-011/FR-017). Satisfies T016. Depends on T017.

**Checkpoint**: Two+ torrents download in parallel and one's failure/removal does not affect
the others (US2 independent test, quickstart Scenario 2).

---

## Phase 5: User Story 3 — Keep the number of simultaneous downloads in check (Priority: P3)

**Goal**: A configurable global cap bounds how many torrents download at once; the oldest
waiting torrent is promoted as each slot frees; the user changes the cap from the main
screen and it persists across restart.

**Independent Test**: Set the cap to 1 and add three torrents — only one `Downloading`, the
rest `Queued` (FR-006/SC-003); when it finishes the oldest waiting starts (FR-007/SC-006);
raising the cap starts the waiters; the new value survives a restart — quickstart Scenario 3.

### BDD for User Story 3 (write FIRST, confirm they FAIL before the behaviour is complete)

- [X] T019 [US3] Add BDD suites to `internal/domain/download/manager_test.go` (Given/When/Then): `TestCapNotExceeded` (`|active| ≤ cap` always; extras stay in `waiting`, FR-006/SC-003), `TestOldestFirstPromotion` (on finish/pause/remove the oldest waiting starts, FR-007/SC-006), `TestSetCapAtRuntime` (raising the cap promotes waiters; lowering it stops the newest actives to match, FR-008), and `TestNoSourceStaysQueued` (a torrent with no tracker and no web seed is not launched and stays `Queued`, FR-009/D6). Cite the canonical `data-model.md` `DownloadManager.cap`, `DownloadManager.waiting`. One suite per use case; sequential in `manager_test.go`.
- [X] T020 [US3] Add BDD suites to `internal/domain/settings/settings_test.go` (Given/When/Then): `TestSettingsDefaultAndRoundTrip` (default `5`; save then load returns it; a missing/corrupt file yields the default; a value `< 1` is rejected). One suite per use case. Cite the canonical `data-model.md` `Settings.MaxActiveDownloads` (≥ 1, default 5) and `Settings.version` (mismatch discards, no migration).

### Implementation for User Story 3

- [X] T021 [US3] Create `internal/domain/settings/settings.go`: a `Store` over `settings.json` in the OS config dir (mirror `internal/domain/torrentmeta` — write-to-temp + atomic rename, graceful empty-on-missing/corrupt/mismatch per `contracts/settings-file-format.md`), with `Load`/`Save`/`GetMaxActiveDownloads`/`SetMaxActiveDownloads` (rejects `< 1`) and defining the constant `DefaultMaxActiveDownloads = 5` here (the canonical home; T004's Phase 2 skeleton uses a literal `5` until T022 wires this store in). Cite the canonical `Settings.MaxActiveDownloads` and `Settings.version`. Satisfies T020.
- [X] T022 [US3] Extend `internal/domain/download/manager.go`: enforce the cap (start only while `|active| < cap`; otherwise enqueue in `waiting`), oldest-first `Promote` on each freed slot (FR-007), and `SetCap(n)` that promotes or stops the newest actives to match (FR-008); read the cap from the `settings` store (T021). Cite the canonical `data-model.md` `DownloadManager.cap` / `DownloadManager.waiting`. Satisfies T019. Depends on T021, T017.
- [X] T023 [US3] Add Wails service methods `GetMaxActiveDownloads()` / `SetMaxActiveDownloads(n int) error` to `app/queueservice.go`, backed by the `settings` store (T021) and `manager.SetCap` (T022); load the cap on startup; and on add, when a torrent has no tracker and no web seed, leave it `Queued` and emit a non-blocking "no source to reach" toast (FR-009) — **no new status and no `QueueItem` field** (research D6). Cite `contracts/download-ui-contract.md`. Depends on T021, T022.
- [X] T024 [US3] Add `frontend/src/components/ConcurrencyControl.svelte` and wire it into `frontend/src/pages/QueuePage.svelte` next to the download-folder bar: read `GetMaxActiveDownloads` on mount and call `SetMaxActiveDownloads(n)` on change (show a toast on a rejected value); regenerate the Wails bindings (`task`/`wails` codegen) so `Get`/`SetMaxActiveDownloads` are available to the frontend. The control reflows with the existing flex `folder-bar` (constitution IV). Satisfies FR-008 UI. Depends on T023.

**Checkpoint**: The cap bounds parallel downloads, promotion is oldest-first, and the cap is
set from the UI and persisted (US3 independent test, quickstart Scenario 3).

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Quality gates, regression safety, and end-to-end validation across all stories.

- [X] T025 Run the constitution quality gates on the changed code: `gofmt -l .`, `go vet ./...`, `task lint` (also `svelte-check`/`tsc` on the frontend), and `go test ./internal/bittorrent/ ./internal/domain/download/ ./internal/domain/settings/ -v` (all BDD suites green, including any pre-existing suites).
- [X] T026 [P] Execute the manual scenarios in `quickstart.md` (Scenarios 1–7: auto-start, parallel/independent, cap + promotion, finish/verify/file-on-disk, pause/resume/restart, no-source, isolated failure) and record pass/fail in `quickstart.md` "Domain-level verification results."
- [X] T027 [P] Confirm zero new dependencies and reconfirm the D1 decision: verify `go.mod` adds no BitTorrent library (constitution V, research D1); if the team instead adopts a library, record the Constitution V amendment first. Update `README.md` to document automatic download, the configurable cap (`settings.json`), and resume-from-partial.
- [X] T028 [P] Validate SC-003 and SC-006 responsiveness: with the default cap (`5`), add many torrents and confirm at most `5` are active and the oldest-waiting starts as each finishes, with the app staying responsive.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately.
- **Foundational (Phase 2)**: Depends on Setup — BLOCKS all user stories. T002/T003/T004 define the shared engine plumbing and the `DownloadManager` skeleton.
- **User Stories (Phase 3+)**: All depend on Foundational (Phase 2).
  - US1 → US2 → US3 follow the spec's priority order (P1, P2, P3).
- **Polish (Phase 6)**: Depends on all desired user stories being complete.

### User Story Dependencies

- **US1 (P1)**: Can start after Foundational (Phase 2). No dependency on US2/US3.
- **US2 (P2)**: Builds on the `DownloadManager` skeleton (T004) from Foundational and the engine (T013) from US1; independently testable via `manager_test.go` with the cap set high.
- **US3 (P3)**: Builds on the concurrency behaviour of US2 (T017) and adds the `settings` store (T021); independently testable with the cap wired to `settings.json`.

### Within Each User Story

- BDD suites are written and confirmed to FAIL before the corresponding implementation.
- Interfaces (T002) precede the engine adapters (T010/T011/T012) and the manager (T004);
  adapters + pieces (T003) precede the client loop (T013); the client loop precedes the
  auto-launch wiring (T014); the manager skeleton precedes the cap/promotion (T022).
- Each story is complete and independently testable before moving to the next priority.

### Parallel Opportunities

- In Phase 2, T002 and T003 are independent (different files) → run in parallel; T004 depends
  on T002.
- Within a story, the BDD-test task and its implementation task are TDD-sequential (test
  first, fail, then implement) and touch different files, so they are **not** parallel; but
  BDD tasks that live in **different test files** can run in parallel (e.g. T005/T006/T007/T008
  in US1 touch different `*_test.go` files).
- In Polish, T026, T027, and T028 are independent → run in parallel.
- Once Phase 2 is done, the three stories can be staffed in parallel if capacity allows,
  though US2/US3 build incrementally on US1's engine and the US2 concurrency behaviour.

---

## Parallel Example: User Story 1

```text
# After Phase 2 (Foundational) is complete, the US1 BDD suites live in different files and can be written together:
T005  "internal/bittorrent/tracker_test.go   — TestTrackerAnnounceHTTP / UDP / TiersAndBackoff"   (must FAIL first)
T006  "internal/bittorrent/peer_test.go      — TestPeerHandshakeAndBitfield"
T007  "internal/bittorrent/pieces_test.go    — TestPieceVerify"
T008  "internal/bittorrent/allocator_test.go — TestAllocateAndAssemble"
T009  "internal/domain/download/manager_test.go — TestLaunchAuto"
# Then implement (adapters are in different files, so T010/T011/T012 can run in parallel):
T010/T011/T012  "tracker.go / peer.go / allocator.go"   (in parallel, all depend on T002)
T013  "internal/bittorrent/client.go — per-torrent loop (depends on T010/T011/T012/T003)"
T014  "app/queueservice.go — auto-launch on add (depends on T004/T013)"
T015  "resume/restart .part re-check (depends on T012/T013)"
# Then validate via quickstart Scenarios 1, 4, and 5.
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (baseline green, zero new deps).
2. Complete Phase 2: Foundational (interfaces, piece verify, `DownloadManager` skeleton).
3. Complete Phase 3: User Story 1 (end-to-end engine + auto-launch + resume).
4. **STOP and VALIDATE**: `go test ./internal/bittorrent/ ./internal/domain/download/ -run 'TestLaunchAuto|TestPieceVerify|TestAllocateAndAssemble|TestTracker|TestPeer' -v` and quickstart Scenarios 1, 4, 5.
5. Demo if ready — adding a valid torrent now auto-downloads it end-to-end.

### Incremental Delivery

1. Complete Setup + Foundational → engine plumbing + manager ready.
2. Add User Story 1 → test independently → demo (MVP! — a torrent auto-downloads).
3. Add User Story 2 → verify parallel + independent → demo (multiple at once, isolated failure).
4. Add User Story 3 → verify cap + promotion + UI → demo (bounded, configurable, persistent).
5. Each story adds value without breaking the previous ones.

### Parallel Team Strategy

With multiple developers:

1. Team completes Setup + Foundational together.
2. Once Phase 2 is done:
   - Developer A: User Story 1 (engine + auto-launch + resume)
   - Developer B: User Story 2 (concurrency + isolation) — after A's engine (T013) exists
   - Developer C: User Story 3 (cap + settings + UI) — after B's concurrency (T017) exists
3. Stories complete and integrate on the shared `DownloadManager`.

---

## Notes

- `[P]` tasks = different files, no dependency on an incomplete task.
- `[Story]` label maps a task to a user story for traceability.
- Each user story is independently completable and testable on top of the Foundational engine.
- FR-012 (dedup by information hash) is satisfied by the existing `DownloadQueue.AddTorrent`
  behaviour; no new task — the auto-launch (T014) simply never reaches a duplicate's
  `Launch` because `AddTorrent` returns the duplicate error first.
- FR-013 (unreadable/invalid not launched) is satisfied by the existing add path: an
  unreadable or invalid torrent fails to read/validate, so `AddTorrent` never returns and
  auto-launch (T014) is never reached — the queue and any active downloads stay untouched.
- FR-016 (pause/resume/retry/delete keep working) is honoured by wiring (T018/T023) onto the
  existing queue actions; no status set change.
- BDD suites are MANDATORY here (constitution VI) — every use case has exactly one suite;
  network I/O is behind the T002 interfaces so no suite needs real sockets.
- Confirm BDD suites FAIL before the behaviour they assert is complete.
- Commit after each task or logical group.
- Stop at any checkpoint to validate the story independently.
- Avoid: vague tasks, same-file conflicts within a phase, cross-story dependencies that break independence.
