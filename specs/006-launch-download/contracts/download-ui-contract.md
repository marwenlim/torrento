# Contract: Download UI (frontend ↔ Go)

**Branch**: `006-launch-download` | **Date**: 2026-12-31

The interface this feature exposes to the frontend, over the Wails-generated bindings and
registered events. It is the **only** new frontend↔Go surface (per
[research.md D9](../research.md)): a cap control plus two new bindings. **No new event is
required** — the existing `queue:update` payload already carries `ProgressPercent`, and
`QueueItemRow` already renders the progress bar and the five statuses.

## New Wails bindings (`app/QueueService`, regenerated in `frontend/bindings`)

| Method | Signature (Go) | Purpose / FR |
|--------|----------------|--------------|
| `GetMaxActiveDownloads` | `func (s *QueueService) GetMaxActiveDownloads() int` | Return the current global cap; the UI shows it on load. (FR-008) |
| `SetMaxActiveDownloads` | `func (s *QueueService) SetMaxActiveDownloads(n int) error` | Raise/lower the cap at runtime; persists via `settings.json`; the `DownloadManager` promotes or stops to match. Rejects `n < 1`. (FR-008) |

- The frontend calls `GetMaxActiveDownloads()` on mount (like `GetDownloadFolder`) and
  `SetMaxActiveDownloads(n)` when the user changes the control.
- The cap value is the `Settings.MaxActiveDownloads` from
  [settings-file-format.md](./settings-file-format.md).

## Reused bindings / events (unchanged)

| Surface | Used for | FR |
|---------|----------|----|
| `AddTorrent()` | Adding a torrent — now also auto-launches the download (FR-001). Signature unchanged. | FR-001 |
| `Pause(id)` / `Resume(id)` / `Retry(id)` | Still work; pause stops + frees a slot, resume re-launches with a `.part` re-check. | FR-011, FR-016, FR-021 |
| `Remove(id)` / `RemoveBatch(ids)` | Stop + release the slot(s) for removed torrents. | FR-011 |
| `queue:update` event | Carries `{id, status, progressPercent}` — drives live progress (FR-003) and status changes; the frontend already consumes it. | FR-002, FR-003 |
| `queue:removed` event | Removes finished/deleted rows; unchanged. | FR-011 |

## New UI element

- **`ConcurrencyControl`** on the main queue screen, placed near the existing
  download-folder bar: a compact control (stepper or number input) to raise/lower the
  cap. It shows the current value and writes it on change.
- **Progress + status**: unchanged — `QueueItemRow` already renders the bar and the
  `Queued/Downloading/Paused/Finished/Failed` badges.
- **No-source indication** (FR-009): a non-blocking toast on add when a torrent has no
  tracker and no web seed; **no new status, no new `QueueItem` field, no binding**
  (see [research.md D6](../research.md)).

## Behavioural contract for the frontend

1. On mount: read the queue (`List`) **and** the cap (`GetMaxActiveDownloads`); render the
   control with the current value.
2. On cap change: call `SetMaxActiveDownloads(n)`; on success update the control's display;
   on error (e.g. `n < 1`) keep the previous value and show a toast.
3. Live updates: keep consuming `queue:update` / `queue:removed` exactly as today — no new
   subscription is needed for progress or for the cap effect (the cap's effect on which
   torrents are active surfaces through the existing status/progress updates).

## Invariants

- **Two new bindings only**; no other binding or event is added (research D9).
- **`queue.json` is unchanged** (v1): no-source uses a toast, not a status or field
  (D6), so the queue contract and generated queue binding do not change.
- **Responsive**: the control joins the existing flex `folder-bar` and reflows at any
  window size (constitution IV).
