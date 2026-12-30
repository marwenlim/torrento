---

description: "Task list for the Pause Torrent feature"
---

# Tasks: Pause Torrent

**Input**: [Design documents](./)

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: BDD only (per constitution principle VI). **No new BDD suite is required for this feature** — the `Pause`/`Resume` use cases are unchanged at the domain layer and are already covered by `TestPauseResume` in `internal/domain/queue/service_test.go` (research.md D1, D4). The only validation is the existing BDD suite (run in Polish) plus manual quickstart validation. No unit/e2e tests.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- Backend (Go): `internal/domain/queue/`, `app/`, `main.go` — **unchanged for this feature**
- Frontend (Svelte/TS): `frontend/src/` — **the only layer changed**
- Bindings (generated): `frontend/bindings/` — **unchanged** (Pause/Resume already generated)
- Tests (BDD only): `internal/domain/queue/service_test.go` — **unchanged**

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization and basic structure

No setup tasks required — the project exists from `001-torrento-main-page`. All
infrastructure (Go module, Wails3 app shell, Svelte frontend, Vite build,
quality gate commands) is already in place. This feature is a **frontend-only**
change; no new dependencies, no new project.

---

## Phase 2: Foundational — Reused Pause/Resume Surface (No New Work)

**Purpose**: Confirm that the Pause/Resume capability the feature reuses already
exists end-to-end, so the user-story work is purely presentational. There is no
new domain method, Wails service method, binding, or BDD suite to build.

**⚠️ CRITICAL**: This phase is a read-only verification; it gates the user-story
phases only to prevent accidental backend/binding churn.

- [x] T001 Verify (read-only) that the reused surface exists and needs no new Go/binding/BDD work: the `Pause`/`Resume` bindings in `frontend/src/lib/wails/index.ts`; `QueueService.Pause`/`QueueService.Resume` in `app/queueservice.go`; domain `DownloadQueue.Pause`/`DownloadQueue.Resume` in `internal/domain/queue/service.go`; the status-driven `{#if item.Status}` branching with existing `onPause()`/`onResume()` handlers in `frontend/src/components/QueueItemRow.svelte`; and the `queue:update` event wiring in `frontend/src/pages/QueuePage.svelte`. See `research.md` D1 and D4, and `contracts/ui-pause-icon-contract.md` § "Go Queue Binding Contract (UNCHANGED — reused)".
- [x] T002 [P] Establish a clean baseline before editing: run `gofmt -l .`, `go vet ./...`, `cd frontend && npx svelte-check --tsconfig ./tsconfig.json`, and `npx tsc --noEmit --project ./tsconfig.json` (all pass), and confirm `go.mod` and `frontend/package.json` are unchanged (no new dependencies — principle V).

**Checkpoint**: The reused Pause/Resume surface is confirmed; no backend or
binding change is needed. User-story work (frontend only) can begin.

---

## Phase 3: User Story 1 — Pause a Downloading Torrent via "||" Icon (Priority: P1) 🎯 MVP

**Goal**: A `Downloading` row shows an inline-SVG "||" (pause) icon button (not the
word "Pause"). Clicking it pauses the download with no confirmation, the status
badge becomes "Paused", and the downloaded progress is retained.

**Independent Test**: Add a torrent, let it start downloading (status `Downloading`),
click the "||" button, and verify no dialog appears, the status badge becomes
"Paused" immediately, and the progress bar does not reset to 0%.

### Implementation for User Story 1

- [x] T003 [US1] In `frontend/src/components/QueueItemRow.svelte`, in the `Downloading` branch, replace the text `Pause` button with an inline-SVG "||" (two vertical bars) button that calls the existing `onPause()` handler (→ `Pause(item.ID)`). Set `aria-label="Pause {item.Name}"` (FR-008); the inner `<svg>` is `aria-hidden="true"`. No confirmation dialog (FR-002). Add the icon-button CSS reusing the existing `.btn-delete`/`.icon-delete` inline-SVG pattern so it reflows with the row (principle IV). Leave the `Failed` branch (text `Retry`) and the trash-bin delete button untouched. Cite `data-model.md > QueueItem.Status` (selects which icon shows) and `data-model.md > QueueItem.Name` (aria-label). See `contracts/ui-pause-icon-contract.md` § "QueueItemRow.svelte" and § "Icon glyphs".

**Checkpoint**: A `Downloading` row can be paused with a single "||" click, no
dialog, progress retained. This is the MVP.

---

## Phase 4: User Story 2 — Resume a Paused Torrent via "▶" Icon (Priority: P2)

**Goal**: A `Paused` row shows an inline-SVG "▶" (play) icon button (not the word
"Resume"). Clicking it resumes the download from the last progress point with no
confirmation, and the status badge becomes "Downloading".

**Independent Test**: From a paused torrent, click the "▶" button and verify no
dialog appears, the status badge becomes "Downloading", and progress resumes from
where it left off (not 0%).

### Implementation for User Story 2

- [x] T004 [US2] In `frontend/src/components/QueueItemRow.svelte`, in the `Paused` branch, replace the text `Resume` button with an inline-SVG "▶" (right-pointing triangle) button that calls the existing `onResume()` handler (→ `Resume(item.ID)`). Set `aria-label="Resume {item.Name}"` (FR-008); the inner `<svg>` is `aria-hidden="true"`. No confirmation dialog (FR-005). Reuse the icon-button CSS established in T003. Cite `data-model.md > QueueItem.Status` and `data-model.md > QueueItem.Name`. See `contracts/ui-pause-icon-contract.md` § "QueueItemRow.svelte".

**Checkpoint**: A paused torrent can be resumed with a single "▶" click, no
dialog, progress retained. US1 and US2 are both functional.

---

## Phase 5: User Story 3 — State-Aware Button Visibility (Priority: P3)

**Goal**: Each row shows exactly the correct control for its status: "||" only for
`Downloading`, "▶" only for `Paused`, and neither for `Queued`/`Failed`/`Finished`.
Rapid double-clicks are a no-op (no user-visible error).

**Independent Test**: For each status (`Downloading`, `Paused`, `Finished`,
`Failed`, `Queued`), verify the correct button (or no button) is displayed;
double-click "||"/"▶" and verify no error is shown and the state changes once.

### Implementation for User Story 3

- [x] T005 [US3] In `frontend/src/components/QueueItemRow.svelte`, verify/enforce the existing `{#if item.Status}` branching so that exactly one of {`||`, `▶`} is visible per row (FR-006), neither is shown for `Queued`/`Failed`/`Finished`, and the double-click no-op holds — a stray second `Pause`/`Resume` call returns a domain error swallowed by the existing `.catch(console.error)` (FR-009). Confirm progress is retained across the toggle (FR-003) and that per-torrent independence (FR-012) holds (each click targets only its own `item.ID`). Cite `data-model.md > QueueItem.Status`. See `contracts/ui-pause-icon-contract.md` § "Behavior Contract".

**Checkpoint**: All three user stories are independently functional. Each row
surfaces the single correct control for its state.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Quality gates and validation. No new BDD suite is authored (the
`Pause`/`Resume` use case is unchanged — principle VI is satisfied by the existing
`TestPauseResume` suite).

- [x] T006 [P] Run frontend quality gates: `cd frontend && npx svelte-check --tsconfig ./tsconfig.json` and `npx tsc --noEmit --project ./tsconfig.json` — both must pass with 0 errors (validates the modified `QueueItemRow.svelte`).
- [x] T007 [P] Run Go quality gates: `gofmt -l .` and `go vet ./...` — confirm no Go files were touched (expected: unaffected).
- [x] T008 [P] Run the existing BDD suite: `go test ./internal/domain/... -v` — confirm `TestPauseResume` still passes; no new suite is added (research.md D4).
- [ ] T009 Run quickstart.md validation: manually verify the 7 scenarios in `specs/003-pause-torrent/quickstart.md` (pause via "||", resume via "▶", state-aware visibility, double-click no-op, per-torrent independence, restart = out of scope, keyboard accessibility). _(Manual GUI step — requires a running desktop app; not executable in a headless/CI context. All programmatic gates that back these scenarios pass: T006/T007/T008._)
- [x] T010 [P] Confirm scope guardrails: `go.mod` and `frontend/package.json` are unchanged (no new dependencies — principle V), and no persistence code was added — the paused state may be lost on restart, per FR-011 (2026-12-30 clarification, out of scope).

**Checkpoint**: All quality gates pass and the feature is validated end-to-end.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No tasks — project exists from `001-torrento-main-page`.
- **Foundational (Phase 2)**: No dependencies — read-only verification + baseline. Gating is light (no backend work to build).
- **User Story 1 (Phase 3)**: Depends on Phase 2 — can start immediately after.
- **User Story 2 (Phase 4)**: Depends on Phase 3 (shares the icon-button CSS established in T003, same file).
- **User Story 3 (Phase 5)**: Depends on Phase 3 + Phase 4 (verifies the branching both stories build, same file).
- **Polish (Phase 6)**: Depends on all user stories being complete.

### User Story Dependencies

- **US1 (P1)**: Can start after Phase 2 — no dependencies on other stories.
- **US2 (P2)**: Can start after Phase 3 — reuses the icon-button styling from US1 (same file).
- **US3 (P3)**: Can start after Phase 4 — verifies the combined state branching of US1 + US2.

### Within Each User Story

- Core implementation (icon button) before integration (CSS/accessibility checks).
- Story complete before moving to the next priority.

### Parallel Opportunities

- **Phase 2**: T002 (baseline gates) is independent of T001 (read-only verification) — can run in parallel.
- **Phase 6**: T006, T007, T008, T010 are independent — run in parallel; T009 (manual quickstart) is the final validation after the gates pass.
- **User stories cannot run in parallel** — US1, US2, and US3 all modify the single file `frontend/src/components/QueueItemRow.svelte`, so they are strictly sequential (T003 → T004 → T005). This is the one deliberate constraint for this feature.

---

## Parallel Example: User Story 1

```bash
# US1 is a single task (the whole story is one edit to one file):
Task T003: "Replace text 'Pause' with inline-SVG '||' button in frontend/src/components/QueueItemRow.svelte (wire to Pause(item.ID), aria-label, no dialog, icon CSS)"

# Then sequence US2 and US3 (same file, so not parallel):
Task T004: "Replace text 'Resume' with inline-SVG '▶' button in QueueItemRow.svelte" (depends on T003)
Task T005: "Verify state-aware visibility + double-click no-op in QueueItemRow.svelte" (depends on T003 + T004)
```

---

## Parallel Example: Phase 6

```bash
# Run these gate checks together (independent):
Task T006: "Frontend gates: svelte-check + tsc"
Task T007: "Go gates: gofmt + go vet"
Task T008: "Existing BDD suite: go test ./internal/domain/... -v"
Task T010: "Confirm no new deps + no persistence code (FR-011 out of scope)"

# Then the final manual validation:
Task T009: "Run quickstart.md scenarios 1-7"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 2: Foundational (verify reused surface + clean baseline).
2. Complete Phase 3: User Story 1 (pause via "||" icon).
3. **STOP and VALIDATE**: Test US1 independently — add a torrent, let it download,
   click "||", verify status → Paused, progress retained, no dialog.
4. Deploy/demo if ready.

### Incremental Delivery

1. Complete Phase 2 → reused surface confirmed.
2. Add User Story 1 → Test independently → Deploy/Demo (**MVP!**)
3. Add User Story 2 → Test independently → Deploy/Demo
4. Add User Story 3 → Test independently → Deploy/Demo
5. Complete Phase 6: run all quality gates + quickstart validation.

### Parallel Team Strategy

Not applicable to parallelism — this feature is a single-file frontend change
(`QueueItemRow.svelte`), so US1 → US2 → US3 are sequential. One developer can
deliver the whole feature; the gate checks in Phase 6 can be fanned out.

---

## Notes

- [P] tasks = different files / no dependencies on incomplete tasks.
- [Story] label maps each task to its user story for traceability.
- Each user story is independently completable and testable via its checkpoint.
- No BDD test-authoring tasks: the `Pause`/`Resume` use case is unchanged, so
  principle VI is satisfied by the existing `TestPauseResume` suite (research.md D4).
- No new dependencies: the "||" and "▶" icons are inline SVG, mirroring the
  existing trash-bin delete icon (principle V).
- Persistence is explicitly out of scope: the paused state may be lost on app
  restart (FR-011, deferred per the 2026-12-30 clarification).
- Commit after each task or logical group; stop at any checkpoint to validate the
  story independently.
