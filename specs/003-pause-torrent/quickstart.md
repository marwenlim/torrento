# Quickstart: Pause Torrent

**Feature**: [spec.md](./spec.md) | **Date**: 2026-12-30

This feature is a **frontend-only** change to `frontend/src/components/QueueItemRow.svelte`
(the text "Pause"/"Resume" buttons become inline-SVG "||"/"▶" icons). No Go code
and no new BDD suite change, so validation is manual (UI) plus the unchanged BDD
and quality gates.

## Prerequisites

- The `001-torrento-main-page` and `002-delete-torrent` features are complete and
  running (the download queue is visible, items can be added, and the text
  Pause/Resume buttons currently work).
- Go 1.26+, Node 18+, and the `wails3` CLI installed.

## Run the App

```bash
wails3 dev -config ./build/config.yml -port 9245
```

This starts the Wails dev server and opens the desktop window.

## Validation Scenarios

### 1. Pause a downloading torrent (US1, FR-001/002/003)

1. Add a `.torrent` file via the "Add" button and let it start downloading
   (status badge reads `Downloading`).
2. Verify the row shows a "||" (pause) icon button — **not** the word "Pause".
3. Click the "||" button.
4. Verify **no confirmation dialog** appears and the status badge immediately
   changes to `Paused`.
5. Verify the progress bar **does not reset** (downloaded % is retained — FR-003).

### 2. Resume a paused torrent (US2, FR-004/005)

1. From the paused state in scenario 1, verify the "||" has been replaced by a
   "▶" (play) icon button — **not** the word "Resume".
2. Click the "▶" button.
3. Verify no dialog appears and the status badge changes back to `Downloading`.
4. Verify progress resumes from where it left off (not 0%).

### 3. State-aware button visibility (US3, FR-006)

1. For a `Downloading` item: verify only "||" is visible, "▶" hidden.
2. For a `Paused` item: verify only "▶" is visible, "||" hidden.
3. For `Finished`, `Failed`, and `Queued` items: verify **neither** icon is
   visible.

### 4. Rapid double-click is a no-op (FR-009)

1. Click "||" twice in quick succession.
2. Verify the torrent is paused exactly once, no error toast/dialog appears, and
   the row now shows "▶".
3. Click "▶" twice in quick succession; verify the torrent resumes once with no
   error.

### 5. Pausing one torrent leaves others unaffected (FR-012, SC-007)

1. Add 3+ `.torrent` files and let several download.
2. Click "||" on one `Downloading` row.
3. Verify the other downloading rows keep advancing and are unaffected.

### 6. Restart behavior (FR-011 — out of scope)

1. Pause a torrent, then close and relaunch the app.
2. Per FR-011 the queue may be empty/lost on restart — this is **expected** and
   is **not** a defect. No persistence is expected.

### 7. Keyboard accessibility (FR-008)

1. Tab to a "||" or "▶" button; verify it is focusable and announces
   "Pause {name}" / "Resume {name}".
2. Activate with Enter or Space; verify the transition occurs.

## Run BDD Tests

No new BDD suite is added (the `Pause` / `Resume` use cases are unchanged). Run
the existing suites to confirm nothing regressed:

```bash
go test ./internal/domain/... -v
```

Expected: all suites pass, including the existing `TestPauseResume`
(`Downloading → Paused → Downloading`, progress retained).

## Run Quality Gates

```bash
gofmt -l .
go vet ./...
cd frontend && npx svelte-check --tsconfig ./tsconfig.json
cd frontend && npx tsc --noEmit --project ./tsconfig.json
```

All four must pass with no output (or "0 errors"). The change is frontend-only,
so `gofmt` / `go vet` are expected to be unaffected; `svelte-check` / `tsc`
validate the modified `QueueItemRow.svelte`.

## Notes

- See [contracts/ui-pause-icon-contract.md](./contracts/ui-pause-icon-contract.md)
  for the exact element, glyph, and accessibility contract.
- See [data-model.md](./data-model.md) — no data model change; this feature is
  presentational.
