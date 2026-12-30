# Contract: Main Page UI (Queue)

Phase 1 output. The user-facing contract for the torrento main page. It describes **what
the user sees and does**, not how it is built (implementation lives in `tasks.md`).

## Layout

- One screen (`QueuePage.svelte`).
- A single, obvious primary action: an **"Add"** control (top of the page, always visible).
- A **queue list** below it: one row per `QueueItem`.
- Empty queue: a friendly, labelled empty state with the "Add" control still visible
  (FR-010) — never a blank page.

## Row (per `QueueItem`)

Each row shows, left to right:

1. **File name** (FR-002) — truncated with an ellipsis when long; the full name is
   available on hover/tooltip without breaking layout (edge case: very long name).
2. **Status** (FR-003) — one badge: `Queued` · `Downloading` · `Paused` · `Failed` ·
   `Finished`.
3. **Progress** (FR-002, FR-008) — the percentage of bytes downloaded (0–100%), updating in
   place as the `queue:update` event arrives. `Finished` shows 100%.

Row actions (context-appropriate): **Pause/Resume** (Downloading↔Paused, FR-013); **Retry**
(Failed, FR-014).

## States

| State | What the user sees |
|-------|--------------------|
| Empty | Empty-state message + "Add" (FR-010) |
| Loading | A row in `Queued` at 0% (FR-006) |
| Progress | A `Downloading` row whose % rises (FR-008) |
| Paused | A `Paused` row at its last % (FR-013) |
| Failed | A `Failed` row at its last % with **Retry** (FR-014) |
| Finished | A `Finished` row at 100%, retained (FR-004) |
| Add: duplicate | Message "already in the queue" (FR-011) |
| Add: invalid | Clear, non-technical error message (FR-012) |
| Add: cancel | No change (FR-007) |

## Add flow

1. User clicks **Add** (FR-005).
2. A **native file dialog** opens, filtered to `.torrent` files.
3. Selecting a valid `.torrent` adds a `Queued` row at 0% (FR-006); the user is told if it
   is a duplicate (FR-011) or invalid (FR-012); cancelling changes nothing (FR-007).
4. On finish, the file is saved to the user-chosen folder; the app does **not**
   auto-open/run/reveal it (FR-015).

## Theme & responsiveness

- **Theme (FR-009):** modern **light** theme with fun **pastel** colors; a single theme for
  v1 (dark theme out of scope).
- **Accessibility (principle III):** sufficient color contrast, keyboard-operable, semantic
  controls; verified manually.
- **Responsive (principle IV):** the layout reflows to any window size — no clipping or
  page-level overflow; wide content scrolls inside its own container; verified at the
  smallest and largest expected window sizes.
