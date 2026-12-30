# Contract: Go Queue Service ↔ Svelte Frontend (Wails3)

Phase 1 output. This is the **external interface** the app exposes to its own frontend:
the Go queue service, surfaced as Wails3-generated bindings plus a registered event. Per
constitution principle II, this is the **only** path from the frontend to Go.

> Exact identifiers (method numbers, event constant names) are produced by the Wails3
> generator; the *pattern* below is fixed. Confirm the precise v3 API against the generated
> `frontend/bindings/` output and the official Wails3 docs at implementation time.

## Transport

- **Calls:** each Go service method generates a TS function in
  `frontend/bindings/<module>/queueservice.ts` that calls
  `Call.ByID(<id>, ...args)` and returns a `CancellablePromise<T>` (from
  `@wailsio/runtime`). The cancellable promise allows a paused download to cancel an
  in-flight call.
- **Events:** custom events are named constants in `frontend/bindings/events/index.ts`
  (as the existing `Time` constant shows), driven by the Wails runtime. The adapter emits;
  the UI subscribes.

## Methods (the contract surface)

| Operation | Signature (shape) | Returns | Maps to |
|-----------|-------------------|---------|---------|
| Add a download | `AddTorrent(path: string)` | `CancellablePromise<QueueItem>` | FR-005, FR-006 |
| Cancel the picker | *(handled in the UI; no-op call)* | — | FR-007 |
| Pause | `Pause(id: string)` | `CancellablePromise<void>` | FR-013 |
| Resume | `Resume(id: string)` | `CancellablePromise<void>` | FR-013 |
| Retry | `Retry(id: string)` | `CancellablePromise<void>` | FR-014 |
| List the queue | `List()` | `CancellablePromise<QueueItem[]>` | FR-001, FR-002 |
| Set download folder | `SetDownloadFolder(path: string)` | `CancellablePromise<void>` | FR-015 |
| Get download folder | `GetDownloadFolder()` | `CancellablePromise<string>` | FR-015 |

`QueueItem` (the returned shape) carries: `id`, `name`, `status`
(`Queued|Downloading|Paused|Failed|Finished`), `downloadedBytes`, `totalBytes`,
`progressPercent`. See `../data-model.md`.

## Errors (structured, user-facing)

Failures return an error the UI renders as a clear, non-technical message:

| Code | Meaning | Shown for |
|------|---------|-----------|
| `duplicate` | `infoHash` already in the queue | FR-011 |
| `unreadable` | the `.torrent` cannot be read/parsed | FR-012 |

## Event: `queue:update`

Emitted by the Go adapter whenever an item's status or progress changes, so the UI reflects
a change within 1s (SC-002) **without polling**.

- **Name (constant):** `QueueUpdate` (registered under `frontend/bindings/events/`).
- **Payload:** `{ id: string, status: Status, progressPercent: number }`.
- **Contract:** every status/progress transition (Queued→Downloading, →Paused, →Failed,
  →Finished, and progress ticks) emits exactly one `queue:update` for that item.

## Invariants the frontend may rely on

- No two items share an `infoHash` (FR-011).
- `Finished` items are never removed (FR-004).
- The app never auto-opens/auto-runs/reveals a completed file (FR-015).
