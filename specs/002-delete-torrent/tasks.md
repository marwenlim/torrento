---

description: "Task list for the Delete Torrent feature"
---

# Tasks: Delete Torrent

**Input**: [Design documents](./)

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: BDD only (per user directive and constitution principle VI — no unit, e2e, or other non-BDD tests).

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- Backend (Go): `internal/domain/queue/`, `app/`, `main.go`
- Frontend (Svelte/TS): `frontend/src/`
- Bindings (generated): `frontend/bindings/`
- Tests (BDD only): `internal/domain/queue/service_test.go`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization and basic structure

No setup tasks required — the project exists from `001-torrento-main-page`. All
infrastructure (Go module, Wails3 app shell, Svelte frontend, Vite build,
quality gate commands) is already in place.

---

## Phase 2: Foundational — Domain Remove + Wails Service + Bindings

**Purpose**: Core backend deletion capability that ALL user stories depend on.
Implements the domain-layer `Remove`/`RemoveBatch` use cases, the Wails service
adapter, the `queue:removed` event, and regenerates frontend bindings.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [x] T001 Add `Remove(id string) error` and `RemoveBatch(ids []string) int` to `internal/domain/queue/service.go`. `Remove` acquires the mutex, finds the item by ID (returns `fmt.Errorf("queue: item %q not found", id)` if absent), removes it from the slice. `RemoveBatch` acquires the mutex once, builds a set of IDs to remove, filters the slice, returns the count of items actually removed. Follow the existing `Pause`/`Resume`/`Retry` pattern. See `contracts/go-queue-binding.md` § "New Domain Methods".
- [x] T002 [P] Add three BDD scenario suites to `internal/domain/queue/service_test.go`: (1) "remove single" — Given an item in the queue, When `Remove` is called, Then the item is gone and `List()` reflects it; also test removing a non-existent ID returns an error. (2) "remove batch" — Given multiple items, When `RemoveBatch` is called with a subset, Then only those are removed and the return count matches. (3) "remove downloading stops" — Given a `StatusDownloading` item, When `Remove` is called, Then the item is removed from the queue. Use the existing `mustPass`/`mustEq` BDD helpers and the `Given/When/Then` comment style.
- [x] T003 [P] Add `QueueService.Remove(id string) error` and `QueueService.RemoveBatch(ids []string) int` to `app/queueservice.go`. `Remove` wraps `s.queue.Remove(id)` and on success emits a `queue:removed` event. `RemoveBatch` wraps `s.queue.RemoveBatch(ids)` and on success (count > 0) emits a `queue:removed` event. Add a `QueueRemoved struct { IDs []string \`json:"ids"\` }` type. Add an `emitRemoved(ids []string)` helper. See `contracts/go-queue-binding.md` § "New Wails Service Methods" and § "New Event".
- [x] T004 Register the `queue:removed` event in `main.go` via `application.RegisterEvent[app.QueueRemoved]("queue:removed")` in the `init()` function, alongside the existing `queue:update` registration.
- [x] T005 Regenerate Wails bindings by running `wails3 generate bindings -clean=true` from the project root. Verify that `frontend/bindings/torrento/app/queueservice.ts` now exports `Remove` and `RemoveBatch`.
- [x] T006 Update `frontend/src/lib/wails/index.ts` to re-export `Remove` and `RemoveBatch` from `../../../bindings/torrento/app/queueservice.js`, add a `QueueRemovedPayload` interface (`{ ids: string[] }`), and add an `onQueueRemoved` subscription helper using `Events.On("queue:removed", ...)`. Follow the existing `onQueueUpdate` pattern.

**Checkpoint**: Domain deletion is implemented, tested (BDD), and exposed to the
frontend via regenerated bindings. User story implementation can now begin.

---

## Phase 3: User Story 1 — Delete a Single Torrent (Priority: P1) 🎯 MVP

**Goal**: The user can click a trash-bin icon on any queue row, confirm in a
dialog, and the torrent is removed from the queue. Downloaded files on disk are
untouched. This is the core delete capability.

**Independent Test**: Add a torrent to the queue, click the trash-bin icon on its
row, confirm in the dialog, and verify the row disappears. The downloaded file
(if any) remains on disk.

### Implementation for User Story 1

- [x] T007 [P] [US1] Add a trash-bin SVG icon button to `frontend/src/components/QueueItemRow.svelte`. The button is always visible (FR-015: any status). Use an inline SVG (standard trash/delete glyph — a lid + can shape). Add an `onDelete: () => void` callback prop via `$props()`. Set `aria-label="Delete {item.Name}"` (FR-013). Style the button to match the existing `.btn-action` pattern but with a red hover state to distinguish it from Pause/Resume/Retry. See `contracts/ui-delete-contract.md` § "QueueItemRow.svelte".
- [x] T008 [P] [US1] Create `frontend/src/components/ConfirmDeleteDialog.svelte` — a modal confirmation dialog. Props: `open: boolean`, `count: number`, `onConfirm: () => void`, `onCancel: () => void`. Render a centered modal overlay with a backdrop. Message: "Delete {count} torrent(s) from the queue?" (singular when count=1, plural otherwise). Warning text: "This will not delete the downloaded files from your disk." (FR-005). Two buttons: "Delete" (primary, red background) and "Cancel" (secondary). Backdrop click triggers `onCancel`. Style to match the app's light/pastel theme. See `contracts/ui-delete-contract.md` § "ConfirmDeleteDialog.svelte".
- [x] T009 [US1] Wire up the single-delete flow in `frontend/src/pages/QueuePage.svelte`. Add `deleteDialog` state: `{ open: boolean; ids: string[] }`. Pass `onDelete` callback to `QueueList` → `QueueItemRow` that sets `deleteDialog = { open: true, ids: [item.ID] }`. Render `ConfirmDeleteDialog` when `deleteDialog.open` is true. On confirm: call `Remove(item.ID)` for single delete, then filter the item from the local `items` array and set `deleteDialog.open = false`. Subscribe to `onQueueRemoved` to remove items from the local list by ID. On cancel: just close the dialog. Clear any selection that references the removed ID.

**Checkpoint**: At this point, a user can delete a single torrent via the
trash-bin icon + confirmation dialog. This is the MVP.

---

## Phase 4: User Story 2 — Delete Multiple Torrents via Checkboxes (Priority: P2)

**Goal**: The user can check one or more rows via checkboxes, then click a
"Delete Selected" button to confirm and batch-remove them. Selection is cleared
after the operation.

**Independent Test**: Add multiple torrents, check two or more checkboxes, click
"Delete Selected", confirm, and verify all checked rows are removed while
unchecked rows remain.

### Implementation for User Story 2

- [x] T010 [US2] Add a checkbox and `checked`/`onToggle` props to `frontend/src/components/QueueItemRow.svelte`. The checkbox is on the left side of the row (before the name). Use a standard HTML `<input type="checkbox">` styled to match the theme. Bind `checked` and call `onToggle` on change. The checkbox is always visible (FR-002).
- [x] T011 [US2] Add `selection: Set<string>` and `onToggle: (id: string) => void` props to `frontend/src/components/QueueList.svelte`. Forward `checked={selection.has(item.ID)}` and `onToggle={() => onToggle(item.ID)}` to each `QueueItemRow`.
- [x] T012 [US2] Add multi-delete to `frontend/src/pages/QueuePage.svelte`. Add `selection` state: `$state(new Set<string>())`. Add a `toggleSelection(id)` function that adds/removes the ID from the set. Add a "Delete Selected" button in the header toolbar (next to "Add"), enabled only when `selection.size > 0` (FR-010). On click: set `deleteDialog = { open: true, ids: [...selection] }`. On confirm: call `RemoveBatch(ids)`, then clear the selection set (FR-011). Pass `selection` and `toggleSelection` to `QueueList`.

**Checkpoint**: At this point, both single-delete (US1) and multi-delete (US2)
are functional. "Delete Selected" is disabled when no checkboxes are checked.

---

## Phase 5: User Story 3 — Confirmation Dialog Content & Accessibility (Priority: P3)

**Goal**: The confirmation dialog is a fully accessible modal — Escape key
dismisses, focus is trapped within the dialog, and the count is displayed for
multi-delete.

**Independent Test**: Open the dialog, verify the message text shows the count,
press Escape to close (no deletion), Tab through to verify both buttons are
keyboard-reachable.

### Implementation for User Story 3

- [x] T013 [US3] Enhance `frontend/src/components/ConfirmDeleteDialog.svelte`. (1) Add an `onkeydown` handler on the modal container: Escape triggers `onCancel` (FR-012). (2) Add a focus trap — when the dialog opens, focus the "Cancel" button; Tab/Shift+Tab cycle between "Delete" and "Cancel" buttons (FR-013). (3) Verify the count-aware message already works from T008: "Delete 1 torrent" vs "Delete 3 torrents" (FR-006). (4) Ensure `aria-label` and `role="dialog"` attributes are set on the modal container.

**Checkpoint**: All three user stories are independently functional. The dialog
is accessible and handles multi-item counts correctly.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Quality gates and validation

- [x] T014 Run quality gates: `gofmt -l .`, `go vet ./...`, `cd frontend && npx svelte-check --tsconfig ./tsconfig.json`, `cd frontend && npx tsc --noEmit --project ./tsconfig.json`. All four must pass with no output.
- [x] T015 Run BDD tests: `go test ./internal/domain/... -v`. All suites (including the new remove-single, remove-batch, remove-downloading-stops) must pass.
- [x] T016 Run quickstart.md validation: manually verify the 5 scenarios in `specs/002-delete-torrent/quickstart.md` (single delete, multi-delete, deleting a downloading torrent, cancel via Escape, keyboard accessibility).

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No tasks — project exists from 001-torrento-main-page
- **Foundational (Phase 2)**: No dependencies — can start immediately. **BLOCKS all user stories.**
- **User Story 1 (Phase 3)**: Depends on Phase 2 completion
- **User Story 2 (Phase 4)**: Depends on Phase 2 completion + Phase 3 (shares `ConfirmDeleteDialog`, `QueueItemRow` base)
- **User Story 3 (Phase 5)**: Depends on Phase 3 (enhances the dialog created in US1)
- **Polish (Phase 6)**: Depends on all desired user stories being complete

### User Story Dependencies

- **US1 (P1)**: Can start after Phase 2 — No dependencies on other stories
- **US2 (P2)**: Can start after Phase 3 — Builds on US1's `ConfirmDeleteDialog` and `QueueItemRow` trash icon; adds checkboxes and "Delete Selected"
- **US3 (P3)**: Can start after Phase 3 — Enhances the dialog created in US1

### Within Each User Story

- Models/domain before services before frontend
- Core implementation before integration
- Story complete before moving to next priority

### Parallel Opportunities

- **Phase 2**: T002 (BDD tests) and T003 (service layer) can run in parallel — both depend only on T001 but modify different files (`service_test.go` vs `queueservice.go`)
- **Phase 3**: T007 (`QueueItemRow.svelte`) and T008 (`ConfirmDeleteDialog.svelte`) can run in parallel — different files, no interdependency
- **Phase 4**: Tasks are sequential (T010 → T011 → T012) due to prop-passing chain
- **Phase 5**: Single task (T013)

---

## Parallel Example: User Story 1

```bash
# Launch these two tasks together (different files, no interdependency):
Task T007: "Add trash-bin SVG icon + onDelete prop to frontend/src/components/QueueItemRow.svelte"
Task T008: "Create frontend/src/components/ConfirmDeleteDialog.svelte"

# Then sequence the wiring:
Task T009: "Wire up single-delete flow in frontend/src/pages/QueuePage.svelte" (depends on T007 + T008)
```

---

## Parallel Example: Phase 2

```bash
# After T001 completes, launch these together:
Task T002: "Add BDD suites to internal/domain/queue/service_test.go"
Task T003: "Add QueueService.Remove/RemoveBatch to app/queueservice.go"

# Then sequence:
Task T004: "Register queue:removed event in main.go" (depends on T003)
Task T005: "Regenerate bindings" (depends on T003 + T004)
Task T006: "Update frontend/src/lib/wails/index.ts" (depends on T005)
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 2: Foundational (domain + service + bindings) — **CRITICAL, blocks all stories**
2. Complete Phase 3: User Story 1 (single delete via trash-bin icon + dialog)
3. **STOP and VALIDATE**: Test US1 independently — add a torrent, click trash icon,
   confirm, verify row disappears
4. Deploy/demo if ready

### Incremental Delivery

1. Complete Phase 2 → Foundation ready
2. Add User Story 1 → Test independently → Deploy/Demo (**MVP!**)
3. Add User Story 2 → Test independently → Deploy/Demo
4. Add User Story 3 → Test independently → Deploy/Demo
5. Complete Phase 6: Run all quality gates + quickstart validation

### Parallel Team Strategy

With multiple developers:

1. One developer completes Phase 2 (Foundational)
2. Once Phase 2 is done:
   - Developer A: US1 → US3 (dialog work)
   - Developer B: US2 (checkboxes, multi-delete) — can start after US1 since it
     builds on the same `QueueItemRow` and `ConfirmDeleteDialog`
3. Stories complete and integrate at the `QueuePage.svelte` level

---

## Notes

- [P] tasks = different files, no dependencies on incomplete tasks
- [Story] label maps task to specific user story for traceability
- Each user story should be independently completable and testable
- BDD tests (T002) must be written before or alongside the domain implementation (T001) and must FAIL before implementation is complete
- Commit after each task or logical group
- Stop at any checkpoint to validate story independently
- Avoid: vague tasks, same file conflicts, cross-story dependencies that break independence
- Per constitution principle V: no new dependencies (dialog is a Svelte component, icon is inline SVG)
- Per constitution principle VI: BDD only — no unit, e2e, or other test styles
