# Quickstart: Delete Torrent

**Feature**: [spec.md](./spec.md) | **Date**: 2026-12-30

## Prerequisites

- The `001-torrento-main-page` feature is complete and running (the download
  queue is visible, the "Add" button works, and items can be added).
- Go 1.26+, Node 18+, and `wails3` CLI installed.

## Run the App

```bash
wails3 dev -config ./build/config.yml -port 9245
```

This starts the Wails dev server and opens the desktop window.

## Validation Scenarios

### 1. Delete a single torrent (US1)

1. Add a `.torrent` file via the "Add" button.
2. Verify the row appears with a trash-bin icon on the right.
3. Click the trash-bin icon.
4. Verify a confirmation dialog appears with:
   - "Delete 1 torrent from the queue?"
   - "This will not delete the downloaded files from your disk."
   - "Delete" and "Cancel" buttons.
5. Click "Cancel" — verify the row is still present.
6. Click the trash-bin icon again, then click "Delete" — verify the row
   disappears.
7. Verify the file (if downloaded) still exists on disk.

### 2. Delete multiple torrents (US2)

1. Add 3+ `.torrent` files.
2. Check the checkboxes on 2 rows.
3. Verify a "Delete Selected" button appears in the toolbar and is enabled.
4. Click "Delete Selected".
5. Verify the dialog shows "Delete 2 torrents from the queue?" with the
   disk warning.
6. Click "Delete" — verify the 2 checked rows are removed and the remaining
   row's checkbox is cleared.
7. Verify the "Delete Selected" button is now disabled (no checkboxes checked).

### 3. Delete a downloading torrent (US1, edge case)

1. Add a `.torrent` file and let it start downloading (status: Downloading).
2. Click the trash-bin icon.
3. Confirm deletion.
4. Verify the row is removed and the download is stopped (no further
   progress events for that item).

### 4. Cancel via Escape (US3)

1. Trigger any delete action.
2. Press the Escape key.
3. Verify the dialog closes and no items are removed.

### 5. Keyboard accessibility (US3)

1. Trigger a delete action.
2. Tab through the dialog — verify both "Delete" and "Cancel" buttons are
   focusable.
3. Press Enter on the focused button.

## Run BDD Tests

```bash
go test ./internal/domain/... -v
```

Expected: all BDD suites pass, including the new "remove single", "remove
batch", and "remove downloading stops" suites.

## Run Quality Gates

```bash
gofmt -l .
go vet ./...
cd frontend && npx svelte-check --tsconfig ./tsconfig.json
cd frontend && npx tsc --noEmit --project ./tsconfig.json
```

All four must pass with no output (or "0 errors").
