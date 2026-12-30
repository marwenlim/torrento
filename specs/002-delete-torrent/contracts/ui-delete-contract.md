# UI Delete Contract: Delete Torrent

**Feature**: [spec.md](../spec.md) | **Date**: 2026-12-30

## Component: QueueItemRow.svelte (modified)

**New props**:

| Prop | Type | Description |
|------|------|-------------|
| checked | boolean | Whether the row's checkbox is checked |
| onToggle | () => void | Called when the checkbox is toggled |

**New elements**:
- A checkbox on the left side of the row (`checked` / `onToggle`).
- A trash-bin icon button on the right side of the row, next to the existing
  Pause/Resume/Retry buttons. The icon is an inline SVG (standard trash/delete
  glyph). Clicking it triggers a single-item delete via the confirmation dialog.
- The trash-bin button is always visible regardless of item status (FR-015:
  any status can be deleted).

## Component: QueueList.svelte (modified)

**New props**:

| Prop | Type | Description |
|------|------|-------------|
| selection | Set<string> | Set of checked item IDs |
| onToggle | (id: string) => void | Called when a row's checkbox is toggled |

Forwards `checked` and `onToggle` to each `QueueItemRow`.

## Component: ConfirmDeleteDialog.svelte (new)

A modal overlay component.

| Prop | Type | Description |
|------|------|-------------|
| open | boolean | Whether the dialog is visible |
| count | number | Number of items being deleted |
| onConfirm | () => void | Called when the user clicks "Delete" |
| onCancel | () => void | Called when the user clicks "Cancel" or presses Escape |

**Behavior**:
- Renders a centered modal with a backdrop.
- Message: "Delete {count} torrent(s) from the queue?" (singular/plural).
- Warning: "This will not delete the downloaded files from your disk."
- Two buttons: "Delete" (primary, red) and "Cancel" (secondary).
- Escape key triggers `onCancel`.
- Backdrop click triggers `onCancel`.
- Focus is trapped within the dialog when open.

## Component: QueuePage.svelte (modified)

**New state**:
- `selection`: `Set<string>` of checked item IDs.
- `deleteDialog`: `{ open: boolean; ids: string[] }` for the confirmation dialog.

**New elements**:
- A "Delete Selected" button in the header toolbar, enabled only when
  `selection.size > 0` (FR-010). Clicking it opens the confirmation dialog
  with `ids = [...selection]`.
- The `ConfirmDeleteDialog` component, rendered when `deleteDialog.open` is true.
- On confirm: call `RemoveBatch(ids)` for multi-delete or `Remove(id)` for
  single-delete, then update the item list and clear the selection.
- Subscribe to `queue:removed` event to remove items from the local list.

## Wails Binding Access (frontend/src/lib/wails/index.ts, modified)

Re-export the new `Remove` and `RemoveBatch` functions from the generated
bindings:

```ts
import { Remove, RemoveBatch } from "../../../bindings/torrento/app/queueservice.js";
export { Remove, RemoveBatch };
```

Add a `queue:removed` event subscription helper:

```ts
export function onQueueRemoved(cb: (data: QueueRemovedPayload) => void): () => void
```

## Accessibility Requirements

- The trash-bin button has `aria-label="Delete {item.Name}"`.
- The checkbox has an associated `aria-label` via the row context.
- The dialog's Confirm and Cancel buttons are keyboard-reachable (Tab/Shift+Tab).
- Escape closes the dialog (FR-012).
