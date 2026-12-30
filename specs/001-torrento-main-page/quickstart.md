# Quickstart: Validating the Torrento Main Page

Phase 1 output. Runnable scenarios that prove the feature works end-to-end. This is a
**validation / run guide** — not implementation code. See `data-model.md` and `contracts/`
for the details it references.

## Prerequisites

- Go ≥ 1.26 (see `go.mod`)
- Node 18+ and the Wails3 toolchain (the `wails3` CLI)
- A sample `.torrent` file (any valid one) for the manual run
- A second copy of the same torrent under a *different* file name, to exercise duplicate
  detection

## Build & launch (development)

```bash
# from the repo root, with a browser open for the HMR dev server
wails3 dev
```

Expected: the torrento window opens on the main page with an empty queue and a visible
**Add** control.

## Mechanical quality gates (must be green)

```bash
gofmt -l .            # no output = formatted
go vet ./...          # no problems
cd frontend && npx svelte-check   # no errors
cd frontend && npx tsc --noEmit   # no errors
```

## Run the BDD suites (the ONLY tests — principle VI / user directive)

```bash
go test ./internal/domain/... -v
```

Expected: one Given/When/Then scenario suite per main use case — **add** (happy, duplicate,
invalid), **pause/resume**, **retry**, **list/progress**, **finish-stays** — all passing,
run without a Wails window. No unit or e2e tests exist.

## End-to-end manual scenario (maps to FR / SC)

1. **Empty state (FR-001, FR-010, SC-004):** launch — see the empty-state message and the
   **Add** control.
2. **Add (FR-005, FR-006, SC-001):** click **Add**, pick the sample `.torrent` — within 10s
   a row appears `Queued` at 0%.
3. **Progress (FR-008, SC-002):** watch the row rise toward 100%; each status/progress
   change is reflected within ~1s (driven by the `queue:update` event, not polling).
4. **Finish stays (FR-004, SC-003):** at 100% the row shows `Finished` and remains in the
   list.
5. **Save-only (FR-015):** confirm the completed file is in the chosen download folder and
   that the app did **not** auto-open, auto-run, or reveal it.
6. **Pause/resume (FR-013):** pause a `Downloading` item → `Paused` at last %; resume →
   `Downloading`, progress retained.
7. **Retry (FR-014):** from a `Failed` item, retry → `Queued`.
8. **Duplicate (FR-011):** add the *second copy* (same content, new file name) → the app
   reports "already in the queue" and adds nothing.
9. **Invalid (FR-012):** pick an unreadable/non-torrent file → a clear, non-technical
   message; nothing is added.
10. **Cancel (FR-007):** open **Add**, cancel the dialog → the queue is unchanged.
11. **Responsive (FR-009, IV; SC-005):** resize the window from smallest to largest — the
    layout reflows, nothing clips or overflows the page.
12. **Theme (FR-009):** confirm the light/pastel theme is applied throughout.

## Pass criteria

All gates green, all BDD suites passing, and manual steps 1–12 behave as described. That
demonstrates the feature meets FR-001…FR-015 and SC-001…SC-005.
