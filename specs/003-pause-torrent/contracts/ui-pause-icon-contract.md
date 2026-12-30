# UI Pause Icon Contract: Pause Torrent

**Feature**: [spec.md](../spec.md) | **Date**: 2026-12-30

## Go Queue Binding Contract (UNCHANGED — reused)

No new or changed Go binding. The frontend reuses the **existing** generated
bindings, which are already re-exported through `frontend/src/lib/wails/index.ts`:

```ts
import { Pause, Resume } from "../../../bindings/torrento/app/queueservice.js";
// already re-exported — no change needed for this feature
```

- `Pause(id: string): Promise<void>` — transitions `Downloading → Paused`, emits
  `queue:update`. **Already exists.**
- `Resume(id: string): Promise<void>` — transitions `Paused → Downloading`, emits
  `queue:update`. **Already exists.**

No `wails3 dev` / `wails3 build` binding regeneration is required because the
Wails service surface is unchanged. The existing `queue:update` event
(`{ id, status, progressPercent }`) continues to drive the UI refresh.

## Component: QueueItemRow.svelte (modified — presentation only)

**New elements**:
- In the `Downloading` branch, replace the text `Pause` button with an **inline
  SVG "||" (pause) icon button** — two vertical bars — calling `Pause(item.ID)`.
- In the `Paused` branch, replace the text `Resume` button with an **inline SVG
  "▶" (play) icon button** — a right-pointing triangle — calling `Resume(item.ID)`.
- Both icon buttons keep the existing class pattern (e.g. `btn-action`, plus an
  `icon` modifier consistent with the existing trash-bin `btn-delete` /
  `icon-delete` styling) so they reflow with the row (principle IV).

**Unchanged**:
- The `Failed` branch (text `Retry` button) is left as-is — out of scope.
- The trash-bin delete icon button is left as-is (feature `002`).
- The `checkbox` / `onToggle` block (feature `002` multi-select delete) is
  **not** used for pause; no checkbox is added for pause (FR-007).
- The `{#if}` / `{:else if}` state branching is unchanged; only the rendered
  button inside the `Downloading` and `Paused` branches changes from text to SVG.

**Icon glyphs** (inline SVG, no library — principle V):
- `||` pause: two vertical bars. A minimal, standard two-`<rect>` / two-line
  pause glyph.
- `▶` play: a single right-pointing triangle (`<polygon>` / `<path>`).

## Behavior Contract

- **Visibility (US3, FR-001/004/006)**:
  - `Status === "Downloading"` → show `||`, hide `▶`.
  - `Status === "Paused"` → show `▶`, hide `||`.
  - `Status ∈ {Queued, Failed, Finished}` → show neither.
- **Click (FR-002/005)**: clicking `||` / `▶` calls the binding directly;
  **no** confirmation dialog, no additional step.
- **No-op (FR-009)**: a stray second click on an already-paused / already-
  downloading item produces no user-visible error (the domain error is swallowed
  by the existing `.catch(console.error)`); the icon has already swapped.
- **Independence (FR-012)**: each click targets only its own `item.ID`; other
  rows are unaffected.
- **Persistence (FR-011)**: out of scope — the paused state may be lost on
  restart. No persistence code is added.

## Accessibility (FR-008)

- The `||` button carries `aria-label="Pause {item.Name}"`.
- The `▶` button carries `aria-label="Resume {item.Name}"`.
- The `<svg>` inside each button is `aria-hidden="true"` (the label lives on the
  button).
- Buttons remain native `<button>` elements — keyboard-reachable via Tab and
  activatable with Enter/Space (no change from the existing buttons).

## No Other Files Changed

- `QueuePage.svelte`, `QueueList.svelte`, `App.svelte`, `ConfirmDeleteDialog.svelte`,
  `AddTorrentButton.svelte` — **unchanged**.
- `frontend/src/lib/wails/index.ts` — **unchanged** (bindings already re-exported).
- All Go files (`internal/**`, `app/**`, `main.go`) — **unchanged**.
- `internal/domain/queue/service_test.go` — **unchanged** (`TestPauseResume`
  already covers the use case).
