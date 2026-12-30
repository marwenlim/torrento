---

description: "Task list for Torrento main page (download queue)"
---

# Tasks: Torrento Main Page (Download Queue)

**Input**: [Design documents](./) (plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md)

**Tests**: **BDD only.** Per constitution principle VI (NON-NEGOTIABLE) and the user
directive, the *only* automated tests are one BDD (Given/When/Then) scenario suite per main
use case, at the Go use-case layer. **No unit tests, no e2e tests** are created. BDD suites
are written FIRST and must FAIL before their implementation. Each *main use case* has **one**
BDD suite (constitution VI); the per-scenario tasks below (e.g. T016/T017/T018) are
scenarios *within* that one suite file (`service_test.go`), not separate suites.

**Organization**: Tasks are grouped by user story (P1 → P3) so each story is independently
implementable and testable. Story labels: `[US1]` View the queue, `[US2]` Add via `.torrent`
picker, `[US3]` Watch progress + keep finished.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: Which user story the task belongs to (setup/foundational/polish have none)
- Each task names its exact file path
- `(data-model.md Entity.field)` / `(contracts/...)` are citations to the canonical design

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization and the mechanical quality gates.

- [X] T001 Create the project structure per plan.md: `internal/domain/queue/`,
  `internal/torrent/`, `app/`, `frontend/src/pages/`, `frontend/src/components/`,
  `frontend/src/lib/wails/`
- [X] T002 Rename the Go module `changeme` → `torrento` in `go.mod` and update import paths,
  so Wails bindings generate under `frontend/bindings/torrento/` (not `changeme/`)
- [X] T003 [P] Wire the mechanical quality gates — `gofmt -l`, `go vet ./...`,
  `npx svelte-check`, `npx tsc --noEmit` — into `Taskfile.yml` (`lint` target) and the
  `frontend/package.json` scripts, per plan.md and the constitution gates

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core infrastructure that MUST be complete before any user story. No story work
begins until this phase is complete.

- [X] T004 [P] Define the `Status` enum and the `QueueItem` model in
  `internal/domain/queue/item.go` — status enum per `data-model.md QueueItem.status`
  (FR-003: Queued/Downloading/Paused/Failed/Finished); fields
  `data-model.md QueueItem.infoHash` (non-empty content fingerprint / dedup key),
  `data-model.md QueueItem.name` (non-empty), `data-model.md QueueItem.downloadedBytes`
  (≥0), `data-model.md QueueItem.totalBytes` (>0), and derived
  `data-model.md QueueItem.progressPercent` (0–100, `floor(downloaded/total*100)` clamped)
- [X] T005 Implement the in-session `DownloadQueue` container and `List()` in
  `internal/domain/queue/service.go` — `data-model.md DownloadQueue` (ordered collection;
  Finished/Paused/Failed retained)
- [X] T006 [P] Implement the minimal, zero-dependency bencode decoder in
  `internal/torrent/bencode.go` (dictionary/list/byte-string/integer) per research.md §2
- [X] T007 [P] Establish the light/pastel theme tokens (CSS custom properties) in
  `frontend/src/lib/theme.css` per FR-009 — shared by all UI stories
- [X] T008 Implement the Wails `queueservice` adapter skeleton, register the `queue:update`
  event, and wire it in `app/queueservice.go` + `main.go`; regenerate `frontend/bindings/`
  per `contracts/go-queue-binding.md` (depends T002 for the `torrento/` binding path)

**Checkpoint**: Foundation ready — user-story implementation can now begin.

---

## Phase 3: User Story 1 - View the Download Queue (Priority: P1) 🎯 MVP

**Goal**: The main page renders the queue — one row per item showing name, status, and
downloaded % — with a friendly empty state; finished items remain.

**Independent Test**: Seed the queue with items in each status, open the main page, and
verify every row shows name + status + progress % and that a finished item remains; an empty
queue shows the empty state.

### BDD tests for User Story 1 (write FIRST, must FAIL; the ONLY tests — no unit/e2e) ⚠️

- [X] T009 [P] [US1] BDD suite "list & progress" — Given items in each status, When `List()`,
  Then each item reports name, status, and the derived progress % — in
  `internal/domain/queue/service_test.go` (cite `data-model.md QueueItem.progressPercent`)
- [X] T010 [P] [US1] BDD suite "finished stays" — Given a Finished (100%) item, When `List()`,
  Then it remains in the queue — in `internal/domain/queue/service_test.go` (cite
  `data-model.md QueueItem.status` Finished ⟺ 100%)

### Implementation for User Story 1

- [X] T011 [US1] Implement the main page `frontend/src/pages/QueuePage.svelte` and
  `frontend/src/components/QueueList.svelte` that render rows from `List()` (depends T005, T008)
- [X] T012 [P] [US1] Implement `frontend/src/components/QueueItemRow.svelte` showing name,
  status badge, and progress % (depends T004)
- [X] T013 [P] [US1] Implement the empty state per `contracts/ui-queue-contract.md` (FR-010)
  in `frontend/src/components/QueueList.svelte`
- [X] T014 [US1] Wire the UI to call `List()` and subscribe to the `queue:update` event via the
  generated binding in `frontend/src/lib/wails/` (depends T008)
- [X] T015 [US1] Apply the light/pastel theme and responsive layout to the main page
  (FR-009, principle IV) in `frontend/src/pages/QueuePage.svelte` (depends T007)

**Checkpoint**: User Story 1 is fully functional and testable on its own (MVP).

---

## Phase 4: User Story 2 - Add a Download via the .torrent File Picker (Priority: P2)

**Goal**: The user clicks **Add**, a native `.torrent` picker opens, a valid file is queued at
0%, cancel is a no-op, and duplicate/invalid picks are reported.

**Independent Test**: Click Add → picker; select a valid `.torrent` → new Queued/0% row;
cancel → no change; a duplicate (same content, new name) → "already in the queue"; an invalid
file → a clear message.

### BDD tests for User Story 2 (write FIRST, must FAIL; no unit/e2e) ⚠️

- [X] T016 [P] [US2] BDD suite "add happy" — Given a valid `.torrent` not in the queue, When
  `AddTorrent(path)`, Then a Queued/0% item appears — in
  `internal/domain/queue/service_test.go` (cite `data-model.md QueueItem.status` Queued,
  `data-model.md QueueItem.progressPercent` 0)
- [X] T017 [P] [US2] BDD suite "duplicate" — Given a `.torrent` whose `infoHash` is already
  present, When `AddTorrent`, Then it is rejected as `duplicate` and no second item is added —
  in `internal/domain/queue/service_test.go` (cite `data-model.md QueueItem.infoHash` and the
  invariant "no two items share an infoHash")
- [X] T018 [P] [US2] BDD suite "invalid" — Given an unreadable/invalid `.torrent`, When
  `AddTorrent`, Then it is rejected as `unreadable` and not added — in
  `internal/domain/queue/service_test.go`
- [X] T018b [P] [US2] BDD scenario "cancel" — Given the picker open, When the user cancels,
  Then no item is added and the queue is unchanged — in
  `internal/domain/queue/service_test.go` (FR-007)

### Implementation for User Story 2

- [X] T019 [US2] Implement the torrent parser `internal/torrent/torrent.go` extracting the file
  name and info hash (SHA-1 of the bencoded `info` dict) (depends T006; produces
  `data-model.md QueueItem.name`, `data-model.md QueueItem.infoHash`)
- [X] T020 [US2] Implement the `AddTorrent` use case in `internal/domain/queue/service.go` —
  dedup by `data-model.md QueueItem.infoHash`, `unreadable`/`duplicate` handling, enqueue as
  `data-model.md QueueItem.status` Queued with `data-model.md QueueItem.progressPercent` 0
  (depends T005, T019)
- [X] T021 [P] [US2] Implement `frontend/src/components/AddTorrentButton.svelte` that opens the
  native `.torrent` picker via the Wails binding (depends T008)
- [X] T022 [US2] Implement duplicate/invalid messaging per `contracts/ui-queue-contract.md`
  (FR-011, FR-012) in `frontend/src/pages/QueuePage.svelte` (depends T020, T021)
- [X] T023 [US2] Wire the `AddTorrent` Go binding (returns `QueueItem`; `duplicate`/`unreadable`
  errors) in `app/queueservice.go` and regenerate `frontend/bindings/` (depends T020,
  `contracts/go-queue-binding.md`)

**Checkpoint**: User Stories 1 AND 2 work independently.

---

## Phase 5: User Story 3 - Watch Downloads Progress and Keep Finished Items (Priority: P3)

**Goal**: A downloading row's % rises live; finished rows remain at 100%; the user can
pause/resume and retry; the completed file is saved with no auto-open/run/reveal.

**Independent Test**: Start an item downloading, watch % rise via `queue:update`, reach 100%
→ Finished and retained; pause → Paused (retain %), resume → Downloading; Failed → retry → Queued.

### BDD tests for User Story 3 (write FIRST, must FAIL; no unit/e2e) ⚠️

- [X] T024 [P] [US3] BDD suite "progress + finish-stays" — Given a Downloading item, When bytes
  advance to 100%, Then `data-model.md QueueItem.progressPercent` updates and
  `data-model.md QueueItem.status` becomes Finished and the item remains — in
  `internal/domain/queue/service_test.go` (the finish-stays assertion is the same as T010;
  share that scenario, do not re-assert it here)
- [X] T025 [P] [US3] BDD suite "pause/resume" — Given a Downloading item, When Pause then
  Resume, Then `data-model.md QueueItem.status` goes Downloading→Paused (retaining
  `data-model.md QueueItem.progressPercent`)→Downloading — in
  `internal/domain/queue/service_test.go`
- [X] T026 [P] [US3] BDD suite "retry failed" — Given a Failed item, When Retry, Then
  `data-model.md QueueItem.status` becomes Queued — in `internal/domain/queue/service_test.go`

### Implementation for User Story 3

- [X] T027 [US3] Implement pause/resume/retry and the status transitions in
  `internal/domain/queue/service.go` per `data-model.md` state transitions
  (`data-model.md QueueItem.status`, `data-model.md QueueItem.downloadedBytes`,
  `data-model.md QueueItem.totalBytes`) (depends T005)
- [X] T028 [US3] Emit `queue:update` on every status/progress transition in
  `app/queueservice.go` per `contracts/go-queue-binding.md` (depends T027, T008)
- [X] T029 [US3] Make the UI reflect live progress from `queue:update` and show Pause/Resume/
  Retry actions plus Finished retention in `frontend/src/components/QueueItemRow.svelte`
  (depends T012, T028)
- [X] T030 [US3] Implement save-only on finish — `SetDownloadFolder`/`GetDownloadFolder` and
  writing the finished file with no auto-open/auto-run/reveal — in `app/queueservice.go` /
  `internal/domain/queue/service.go` (FR-015; cite `data-model.md DownloadFolder`)
- [X] T030b [P] [US3] Add a "choose download folder" control (native folder picker, persisted
  via `SetDownloadFolder`) in `frontend/src/pages/QueuePage.svelte`; default to the system
  Downloads folder until chosen (FR-015)

**Checkpoint**: All user stories are independently functional.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Improvements that cut across all user stories.

- [X] T031 [P] Responsive + accessibility pass across `frontend/src/components/` — sufficient
  contrast, keyboard-operable, semantic controls, and reflow at min/max window sizes (FR-009,
  principles III/IV)
- [X] T032 [P] Remove the example `greetservice.go` and `frontend/bindings/changeme/` example
  bindings (principle I: no dead code)
- [X] T033 Run the end-to-end validation in `quickstart.md` — all gates green, all BDD suites
  passing, and manual steps 1–12 behaving as described
- [X] T034 [P] Final gate check — `gofmt -l`, `go vet ./...`, `npx svelte-check`,
  `npx tsc --noEmit` all clean (constitution VI gates)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately
- **Foundational (Phase 2)**: Depends on Setup — BLOCKS all user stories
- **User Stories (Phases 3–5)**: All depend on Foundational; proceed in priority order
  P1 → P2 → P3 (or in parallel if staffed)
- **Polish (Phase 6)**: Depends on the desired user stories being complete

### User Story Dependencies

- **US1 (P1)**: After Foundational — no dependency on other stories (the MVP)
- **US2 (P2)**: After Foundational — reuses `AddTorrent` plumbing; independently testable
- **US3 (P3)**: After Foundational — reuses the queue + event plumbing; independently testable

### Within Each User Story

- BDD suites (if any) are written and FAIL before implementation
- Models before services before UI; core implementation before integration
- A story must be complete before moving to the next priority

### Parallel Opportunities

- T003 (Phase 1) is parallel to T001/T002
- T004, T006, T007 (Phase 2) are parallel to one another; T008 depends on T002
- Bindings regenerate after each Go API change (T008 → T023 → T028); this is intentional
- Per story, the BDD suites (T009/T010, T016/T017/T018, T024/T025/T026) are parallel
- T012 and T013 (US1), T021 (US2), T031/T032/T034 (polish) are parallel

---

## Parallel Example: User Story 1

```text
# Launch the BDD suites for US1 together (both in service_test.go, distinct scenarios):
Task: "BDD suite 'list & progress' in internal/domain/queue/service_test.go"
Task: "BDD suite 'finished stays' in internal/domain/queue/service_test.go"

# After the suites are written, build the UI:
Task: "QueueItemRow.svelte in frontend/src/components/QueueItemRow.svelte"
Task: "Empty state in frontend/src/components/QueueList.svelte"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (CRITICAL — blocks all stories)
3. Complete Phase 3: User Story 1
4. **STOP and VALIDATE**: run `go test ./internal/domain/...` and `wails3 dev`; confirm the
   queue view renders
5. Deploy/demo if ready

### Incremental Delivery

1. Setup + Foundational → foundation ready
2. Add US1 → validate independently (MVP!)
3. Add US2 → validate independently
4. Add US3 → validate independently
5. Polish → full acceptance

---

## Notes

- `[P]` = different files, no dependency on an incomplete task
- `[US#]` maps a task to a user story for traceability
- **Tests: BDD only** — one Given/When/Then suite per main use case; no unit/e2e
  (constitution VI + user directive). Every constrained `data-model.md` field
  (`QueueItem.infoHash/name/status/downloadedBytes/totalBytes/progressPercent`,
  `DownloadQueue`, `DownloadFolder`) is cited in at least one implementing task.
- Each user story is independently completable and testable; stop at any checkpoint to
  validate that story on its own
