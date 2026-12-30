# Research: Delete Torrent

**Feature**: [spec.md](./spec.md) | **Date**: 2026-12-30

## Decisions

### D1: Domain-layer removal pattern

**Decision**: Add `Remove(id string) error` and `RemoveBatch(ids []string) int` to
`DownloadQueue`. `Remove` finds the item by ID and deletes it from the slice.
`RemoveBatch` removes all matching IDs in a single lock acquisition and returns the
count of items actually removed.

**Rationale**: Matches the existing pattern of `Pause`, `Resume`, `Retry` — each
takes an ID, acquires the lock, finds the item, and performs the transition.
`RemoveBatch` avoids N lock acquisitions for multi-delete. Both are pure domain
methods with no Wails or Svelte imports (principle II).

**Alternatives considered**:
- A `RemoveByHash` variant — rejected because IDs are the stable frontend-facing
  handle and the spec says "remove the selected torrent(s) from the queue" by
  selection, not by content.
- A `ClearAll` use case — out of scope; the spec does not mention a "delete all"
  action.

### D2: Stopping an active download on removal

**Decision**: `Remove` and `RemoveBatch` call the domain queue directly; the Wails
service layer is responsible for stopping any active download. Since the download
engine is out of scope (assumed to exist), the service layer calls
`queue.Remove` / `queue.RemoveBatch` and emits a `queue:removed` event carrying
the list of removed IDs. The download engine (future work) will listen for
`queue:removed` and stop its internal download for each ID.

**Rationale**: Keeps the domain layer free of download-engine types (principle II).
The event-driven pattern matches the existing `queue:update` event. No coupling
between the domain and a non-existent download engine.

**Alternatives considered**:
- Calling `download.Stop(id)` from the domain — rejected because it would leak a
  download-engine type into the domain layer.
- A callback/strategy interface in the domain — over-engineered (YAGNI); the
  event mechanism already decouples the layers.

### D3: Confirmation dialog as a Svelte component

**Decision**: A new `ConfirmDeleteDialog.svelte` component rendered as a modal
overlay within the webview. No modal library, no native OS dialog. The dialog
receives `open`, `count`, and `onConfirm`/`onCancel` props. Escape key and
backdrop click both trigger cancel.

**Rationale**: Svelte 5 supports `onkeydown` for Escape and a fixed-position
overlay for the modal. This keeps the dependency count at zero (principle V).
The existing app already uses a toast for non-blocking feedback; the dialog is a
blocking confirmation, which is a distinct UX pattern.

**Alternatives considered**:
- Native OS confirmation dialog via Wails `dialogMgr` — rejected because the spec
  says "dialog box" within the app UI, and the constitution principle III
  mandates webview-native feedback for consistency.
- A third-party modal library — rejected under principle V (no new dependencies).

### D4: Trash-bin icon as inline SVG

**Decision**: The trash-bin icon is an inline SVG (a standard trash/delete glyph)
embedded directly in `QueueItemRow.svelte`. No icon library.

**Rationale**: Zero dependencies (principle V). A single SVG path is simpler than
adding a library. The user explicitly asked for "the appearance of a trash bin
(not letters)" — an SVG glyph satisfies this directly.

**Alternatives considered**:
- An icon library (e.g., `@lucide/svelte`) — rejected under principle V.
- A text label "Delete" — explicitly rejected by the user.

### D5: Selection state ownership

**Decision**: Checkbox selection state lives in `QueuePage.svelte` as a
`Set<string>` of selected item IDs. `QueueItemRow` receives `checked` and
`onToggle` as props. The "Delete Selected" button is rendered in the toolbar of
`QueuePage.svelte` and is enabled only when the selection set is non-empty.

**Rationale**: Keeps selection state in the page component that owns the item
list. `QueueItemRow` stays a presentational component. The "Delete Selected"
button naturally belongs in the toolbar where "Add" lives, satisfying SC-005
(discoverable, no navigation).

**Alternatives considered**:
- Selection state in `QueueList.svelte` — would make the list component
  stateful and harder to test.
- A store or context — over-engineered for a single-page app.

### D6: BDD test scenarios for delete

**Decision**: Three BDD scenario suites in `service_test.go`:
1. "remove single" — Given an item in the queue, When Remove is called, Then the
   item is gone and List reflects it.
2. "remove batch" — Given multiple items, When RemoveBatch is called with a
   subset, Then only those are removed and the count matches.
3. "remove downloading stops" — Given a Downloading item, When Remove is called,
   Then the item is removed (the service layer would stop the download; the domain
   just removes).

**Rationale**: One suite per new use case (principle VI). Each covers the happy
path and the key error path (removing a non-existent ID returns an error). No
unit or e2e tests.

**Alternatives considered**:
- A single combined suite — rejected because principle VI mandates one suite per
  main use case.
- Frontend interaction tests — excluded by user directive and principle VI.
