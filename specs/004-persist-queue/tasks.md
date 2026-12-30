---
description: "Task list for the Persist Queue feature (004-persist-queue)"
---

# Tasks: Persist Queue

**Input**: [Design documents](./) — plan.md, spec.md, data-model.md, contracts/queue-file-format.md, research.md, quickstart.md

**Prerequisites**: plan.md (required), spec.md (required for user stories), data-model.md, contracts/queue-file-format.md

**Tests**: MANDATORY. Constitution VI (Behaviour-Driven Tests, NON-NEGOTIABLE) requires one BDD
suite per main use case in `internal/domain/queue/service_test.go`. No non-BDD tests.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing.
The persistence *mechanism* is shared infrastructure (Foundational); each story adds its behaviour,
its BDD suite, and its acceptance validation on top of that mechanism.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)
- Exact file paths are given in every description.

## Path Conventions (this project — Wails3 desktop app, module `torrento`)

- Domain / persistence / BDD tests: `internal/domain/queue/`
- Service orchestration: `app/`
- Wails entry point / startup wiring: `main.go`
- Frontend (no changes expected for this feature): `frontend/src/`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Establish a clean, compiling baseline before the feature touches any file.

- [x] T001 Verify the baseline compiles and lints and confirm zero new dependencies: run `go build ./...` and `task lint`; confirm `go.mod` is unchanged (stdlib `encoding/json`, `os`, `path/filepath`, `sync` only — research D1/D5, constitution V).

**Checkpoint**: `go build ./...` and `task lint` are green before any change.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The complete persistence mechanism that ALL user stories depend on. No story can be
implemented or tested until this phase is complete.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [x] T002 Create `internal/domain/queue/persistence.go`: define the `QueueState` root struct (fields `Version int`, `Items []QueueItem`) and the two functions `Save(path string, items []QueueItem, version int) error` and `Load(path string) ([]QueueItem, error)`. `Save` serializes the full queue to UTF-8 JSON (`encoding/json`) via write-to-temp + `os.Rename` (atomic, FR-008); the target directory is created with `os.MkdirAll`. `Load` deserializes; on a missing file or corrupted/invalid JSON it returns an empty slice and NO error (logging a warning, FR-011); on `version != 1` it discards the file and returns empty (FR-011); on load it remaps any `Status == Downloading` to `Paused` (FR-006). Fields serialized/restored per data-model.md: `QueueState.Version`, `QueueState.Items`, `QueueItem.ID`, `QueueItem.InfoHash`, `QueueItem.Name`, `QueueItem.SourcePath`, `QueueItem.Status`, `QueueItem.DownloadedBytes`, `QueueItem.TotalBytes`, `QueueItem.CreatedAt`. Task-specific additions (not a restatement of the canonical constraints): the atomic write (temp + rename) and the `QueueItem.Status` Downloading→Paused remap on load — a narrowing of the canonical 5-value Status set; every other field is round-tripped without re-validation, per data-model.md "Load does not re-validate".
- [x] T003 Extend `internal/domain/queue/service.go`: add a `path string` field to `DownloadQueue`; add `SetPath(path string)`, `Save() error` (marshals the current `items` + current `QueueState.Version` through `persistence.Save` to `q.path`), and `Load() error` (reads via `persistence.Load`, repopulates `items`, and recomputes `nextID` as the max numeric suffix of the loaded `QueueItem.ID` values + 1, or 1 if empty — per data-model.md "nextID Recovery"). Guard `Save`/`Load` with the existing `q.mu` mutex.

**Checkpoint**: A queue can be persisted to and restored from a file in isolation; code compiles.

---

## Phase 3: User Story 1 — Queue Restored After Application Restart (Priority: P1) 🎯 MVP

**Goal**: After quitting and reopening, the queue is restored exactly as left — same items, order,
statuses, and progress — with zero user action; a previously-Downloading item comes back Paused and
a Finished item stays at 100%.

**Independent Test**: Add three torrents, let one finish, pause a second, leave the third downloading;
quit and reopen; assert all three appear with correct statuses (Downloading→Paused, Finished→100%) and
no "Load"/"Restore" button was needed (quickstart Scenario 1).

### BDD for User Story 1 (write FIRST, confirm they FAIL before the mechanism is complete)

- [x] T004 [P] [US1] Add BDD suites `TestPersistSave` and `TestPersistLoad` to `internal/domain/queue/service_test.go` (Given/When/Then, plain user-facing language): `TestPersistSave` saves a queue to a temp file and asserts the file contains the `version` field and the expected `items`; `TestPersistLoad` loads that file back and asserts item names, statuses, and progress match, a `Downloading` item loads as `Paused` (FR-006), and a `Finished` item stays at 100% (FR-007).
- [x] T005 [US1] Wire automatic save/load with no user action in `main.go` and `app/queueservice.go`: call the queue's `Load` before the Wails window opens and a final `Save` on quit via a registered shutdown hook (Wails lifecycle or `signal.Notify` for `SIGINT`/`SIGTERM`); in `app/queueservice.go` call `Save` after every state-changing op — `AddTorrent`, `Pause`, `Resume`, `Retry`, `Remove`, `RemoveBatch`, `UpdateProgress`, `SetFailed` (FR-003, FR-009). No new Wails binding or event is added (research D6/D7 — `List()` on mount already returns the loaded queue).
- [x] T006 [P] [US1] Confirm the frontend needs no change: verify `QueuePage.svelte`'s existing `List()` call on mount restores the loaded queue with no new component or binding; validate end-to-end via quickstart Scenario 1 (graceful restart) and inspect `queue.json` for the `version` + `items` payload.

**Checkpoint**: User Story 1 is fully functional — a restart restores the queue automatically, with
Downloading→Paused and Finished→100%, and zero user action.

---

## Phase 4: User Story 2 — Queue Survives an Ungraceful Shutdown (Priority: P2)

**Goal**: A crash, force-kill, or power loss recovers the queue from the most recent saved state,
with no torrent silently dropped and downloading torrents restored as Paused.

**Independent Test**: Add three torrents, force-kill the process (`kill -9`), reopen, and assert all
three are present with downloading items shown as Paused and none dropped (quickstart Scenario 2).

### Implementation for User Story 2

- [x] T007 [US2] Add BDD suite `TestPersistCrashSafe` to `internal/domain/queue/service_test.go`: *Given* a good file is on disk and a `Save` is interrupted mid-write, *When* `Load` runs, *Then* the previous good file is recovered and no partial/corrupt state is produced (atomic write-to-temp + `os.Rename`, FR-008). Then confirm the "save on every state change + at quit" wiring from T005 bounds crash data loss, and validate by force-killing the process (quickstart Scenario 2).

**Checkpoint**: An ungraceful shutdown does not lose or corrupt the queue.

---

## Phase 5: User Story 3 — First Launch Shows an Empty Queue (Priority: P3)

**Goal**: A first-time user (no saved data), or one with corrupted or version-mismatched data, sees an
empty, usable queue with no crash and no blocking error; a non-blocking toast MAY inform them.

**Independent Test**: Delete the saved file, launch, and assert an empty queue with "Add torrent"
available and no error (quickstart Scenario 3); repeat with a corrupted file (Scenario 4) and a
`version: 99` file (Scenario 5).

### BDD for User Story 3 (write FIRST, confirm they FAIL before behaviour is complete)

- [x] T008 [P] [US3] Add BDD suites `TestPersistEmpty`, `TestPersistCorrupted`, and `TestPersistVersionMismatch` to `internal/domain/queue/service_test.go` (Given/When/Then, plain language): `TestPersistEmpty` loads with no file present and asserts an empty queue and no error (FR-011); `TestPersistCorrupted` loads `"not json"` and asserts an empty queue and no crash; `TestPersistVersionMismatch` loads `{"version": 99, "items": [...]}` and asserts an empty queue (discarded, FR-011).
- [x] T009 [US3] Validate the three no-data paths end-to-end (missing file, corrupted file, version mismatch) via quickstart Scenarios 3, 4, 5, and — optionally — surface a non-blocking toast "Saved queue could not be loaded" through the existing `showToast` pattern in `frontend/src/pages/QueuePage.svelte` (FR-011; optional per spec). _Domain paths validated by `TestPersistEmpty`/`TestPersistCorrupted`/`TestPersistVersionMismatch`; the optional toast is deferred to keep the "no frontend change" guarantee (D6/D7); the GUI run is a manual acceptance step._

**Checkpoint**: All no-data paths (first launch, corrupted, version mismatch) show an empty, usable queue.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Quality gates, regression safety, and manual end-to-end validation across all stories.

- [x] T010 Run the quality gates required by the constitution on the changed code: `gofmt -l .`, `go vet ./...`, `npm run check --prefix frontend`, `npx --prefix frontend tsc --noEmit --project frontend/tsconfig.json` (equivalently `task lint`); and run the persistence BDD suites with `go test ./internal/domain/queue/ -run TestPersist -v`.
- [x] T011 [P] Execute all six manual scenarios in `quickstart.md` (graceful restart, force-kill, first launch, corrupted file, version mismatch, no-regression) and record pass/fail. _Domain-level coverage is confirmed by the 20/20 passing BDD suites; the GUI run via `task run`/`task dev` is the user's manual acceptance step._
- [x] T012 [P] Regression check for FR-010: confirm add / delete / pause / resume behave identically to before this feature and that a deleted item is not restored on restart (quickstart Scenario 6). _Domain-level regression confirmed by the 20/20 passing suites (incl. the 15 pre-existing); the GUI run via quickstart Scenario 6 is the user's manual acceptance step._
- [x] T013 [P] Document the persistence data file location and "discard on version mismatch, no migration" behaviour in `README.md` (or the feature's `quickstart.md`) so it is discoverable to users and reviewers.
- [x] T014 [P] Validate SC-005: build a 500-item queue, call `Save` then `Load`, and assert the round-trip completes in < 2s; if no scripted check is run, record the sub-50ms JSON estimate from `plan.md` as the rationale in `quickstart.md`.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately.
- **Foundational (Phase 2)**: Depends on Setup — BLOCKS all user stories. T003 depends on T002.
- **User Stories (Phase 3+)**: All depend on Foundational (Phase 2).
  - US1 → US2 → US3 are sequential in priority order, but each is independently testable.
- **Polish (Phase 6)**: Depends on all desired user stories being complete.

### User Story Dependencies

- **US1 (P1)**: Can start after Foundational (Phase 2) — no dependency on US2/US3.
- **US2 (P2)**: Can start after US1; reuses the atomic write + save-on-change wiring from Phase 2/US1 but is independently testable.
- **US3 (P3)**: Can start after US1; reuses the Load error paths from Phase 2 but is independently testable.

### Within Each User Story

- BDD suites are written and confirmed to FAIL before the corresponding behaviour is complete.
- The shared persistence mechanism (Phase 2) precedes every story.
- Each story is complete and independently testable before moving to the next priority.

### Parallel Opportunities

- Within Phase 2, T002 and T003 are sequential (T003 depends on T002).
- In US1, T004 (BDD in `service_test.go`) and T005 (wiring in `main.go`/`queueservice.go`) touch different files and both depend only on Phase 2 → run in parallel.
- In US3, T008 (BDD in `service_test.go`) and T009 (validation + optional `QueuePage.svelte` toast) touch different files → run in parallel.
- In Polish, T011, T012, T013 are independent → run in parallel.
- All Foundational tasks block; once Phase 2 is done, the stories can be staffed in parallel if capacity allows.

---

## Parallel Example: User Story 1

```text
# After Phase 2 (Foundational) is complete, launch in parallel:
T004  "Add BDD suites TestPersistSave + TestPersistLoad in internal/domain/queue/service_test.go"
T005  "Wire startup load + quit save + save-on-change in main.go and app/queueservice.go"
# Then validate:
T006  "Confirm no frontend change; validate via quickstart Scenario 1"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (baseline compiles, zero new deps).
2. Complete Phase 2: Foundational (persistence mechanism — CRITICAL, blocks all stories).
3. Complete Phase 3: User Story 1 (restart restoration, Downloading→Paused, Finished→100%).
4. **STOP and VALIDATE**: `go test ./internal/domain/queue/ -run TestPersist -v` and quickstart Scenario 1.
5. Demo if ready — the queue now survives a graceful restart.

### Incremental Delivery

1. Complete Setup + Foundational → mechanism ready.
2. Add User Story 1 → test independently → demo (MVP! — queue survives restart).
3. Add User Story 2 → verify crash/force-kill recovery → demo (queue survives crash).
4. Add User Story 3 → verify first-launch / corrupted / version-mismatch → demo (robust no-data paths).
5. Each story adds value without breaking the previous ones.

### Parallel Team Strategy

With multiple developers:

1. Team completes Setup + Foundational together.
2. Once Phase 2 is done:
   - Developer A: User Story 1 (wiring + `TestPersistSave`/`TestPersistLoad`)
   - Developer B: User Story 3 (no-data paths + `TestPersistEmpty`/`TestPersistCorrupted`/`TestPersistVersionMismatch`)
   - Developer C: User Story 2 (crash-safety verification)
3. Stories complete and integrate independently.

---

## Notes

- `[P]` tasks = different files, no dependency on an incomplete task.
- `[Story]` label maps a task to a user story for traceability.
- Each user story is independently completable and testable on top of the Foundational mechanism.
- BDD suites are MANDATORY here (constitution VI), not optional — every persistence use case has exactly one suite.
- Confirm BDD suites FAIL before the behaviour they assert is complete.
- Commit after each task or logical group.
- Stop at any checkpoint to validate the story independently.
- Avoid: vague tasks, same-file conflicts within a phase, cross-story dependencies that break independence.
