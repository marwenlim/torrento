# Research: Pause Torrent

**Feature**: [spec.md](./spec.md) | **Date**: 2026-12-30

**Outcome**: No unresolved `NEEDS CLARIFICATION` items remain (the two open
questions were resolved in the 2026-12-30 clarification session — see
`spec.md > Clarifications`). The feature is a frontend-only icon-button change;
the decisions below document the (deliberately small) surface.

## Decisions

### D1: Frontend-only change — reuse the existing Pause / Resume use cases

**Decision**: Implement entirely in `frontend/src/components/QueueItemRow.svelte`.
Do **not** add or change any Go code, Wails service method, generated binding, or
BDD test.

**Rationale**: `DownloadQueue.Pause` / `Resume` (domain), `QueueService.Pause` /
`Resume` (Wails adapter, emitting `queue:update`), and the generated `Pause` /
`Resume` bindings **already exist** and are exercised by the existing
`TestPauseResume` BDD suite. The only gap between the current UI and the spec is
the *appearance* of the button (text "Pause"/"Resume" vs. "||"/"▶" glyphs). The
click handlers (`Pause(item.ID)` / `Resume(item.ID)`) are already wired. Per
constitution principle I ("fewest abstractions"), the minimal correct change
touches exactly one file.

**Alternatives considered**:
- Adding a new `TogglePauseResume(id)` binding — rejected: the two distinct
  transitions already exist and are separately tested; a combined toggle would
  duplicate existing use cases and force a new BDD suite (principle VI).
- A new domain method — rejected: none is needed; the transitions exist.

### D2: "||" and "▶" as inline SVG (no icon library)

**Decision**: Render the pause glyph (two vertical bars) and the play glyph
(right-pointing triangle) as inline SVG inside `QueueItemRow.svelte`, exactly
like the existing trash-bin delete icon in the same file. No icon library.

**Rationale**: Zero new dependencies (constitution principle V). A single inline
SVG per state is simpler than adding a library. The user explicitly asked for
"the appearance of a pause '||' (not letters)" — an SVG glyph satisfies this
directly. Mirrors the established pattern in this component (consistency).

**Alternatives considered**:
- An icon library (e.g., `@lucide/svelte`) — rejected under principle V.
- Unicode glyphs (⏸ / ▶) as text — rejected: the user asked for the *appearance*
  of "||", and a Unicode glyph is fragile across fonts/webview rendering; an
  inline SVG is deterministic and matches the existing delete-icon approach.
- A text label — explicitly rejected by the user and by FR-001 / FR-004.

### D3: State-aware visibility via existing status branching

**Decision**: Keep the existing `{#if item.Status === "Downloading"} ... {:else
if item.Status === "Paused"} ... {:else if item.Status === "Failed"}{/if}`
structure; only the `Downloading` and `Paused` branches change their rendered
button from text to icon. No new branching for `Finished` / `Failed` / `Queued`
(neither icon shown — FR-006).

**Rationale**: The current component already gates each button on `item.Status`,
so US3 (state-aware visibility) is satisfied by the existing control flow. The
`queue:update` event (already subscribed in `QueuePage.svelte`) flips
`item.Status` in the UI, so after a pause the "||" is replaced by "▶" and vice
versa. The double-click no-op (FR-009) falls out naturally: after the first
pause the status flips to `Paused`, the "||" disappears, and any stray second
`Pause` call returns a domain error that is swallowed by the existing
`.catch(console.error)` (no user-facing error).

**Alternatives considered**:
- A single toggle button with a derived icon — rejected: the spec and US3
  describe two distinct icons with distinct visibility rules per state; keeping
  the two-branch structure is the most direct mapping and reuses existing code.

### D4: No new BDD suite required

**Decision**: Do **not** add a new BDD scenario suite. The `Pause` / `Resume`
use cases are unchanged at the domain layer; the existing `TestPauseResume`
covers `Downloading → Paused → Downloading` with progress retention.

**Rationale**: Constitution principle VI requires a BDD suite for every *new or
changed main use case*. This feature changes only the presentation layer; the
use case is unchanged, so no new/updated suite is mandated. UI behavior is
validated manually via `quickstart.md` (consistent with how `001`/`002` verify
UI flows).

**Alternatives considered**:
- A new BDD suite for "icon click" — rejected: a click is a UI event, not a
  domain use case; testing it would require a UI/e2e harness, which principle VI
  and the project's BDD-only policy exclude.

### D5: Persistence is out of scope (2026-12-30 clarification)

**Decision**: Do not persist the `Paused` state (or the queue) across app
restarts. The queue is in-session memory; it may be lost on restart.

**Rationale**: Resolved in the 2026-12-30 clarification — the user chose to defer
persistence ("assume the list can for now be lost on app restart"). Recorded as
FR-011 (out of scope) and the corresponding Assumption in `spec.md`. No
implementation work results.

**Alternatives considered**:
- Persist status to disk on pause — deferred to a future feature (FR-011).
- Persist the whole queue — also deferred; out of scope.

### D6: Per-torrent independence (2026-12-30 clarification)

**Decision**: Each "||"/"▶" click targets a single torrent via its own
`Pause(item.ID)` / `Resume(item.ID)` call; other torrents are unaffected.

**Rationale**: Resolved in the 2026-12-30 clarification (FR-012). This is
already the behavior of the existing per-row handlers; no new work. The app does
not enforce a single-download-at-a-time model.

**Alternatives considered**:
- A global "pause all / resume all" — rejected by the clarification and by
  FR-007 (no batch mechanism).
