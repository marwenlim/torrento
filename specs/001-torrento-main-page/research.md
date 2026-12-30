# Research: Torrento Main Page (Download Queue)

Phase 0 output. The spec has **no open `[NEEDS CLARIFICATION]` items**; this document
resolves the technical decisions (best practices / patterns / integrations) the plan relies
on. Each entry: **Decision / Rationale / Alternatives considered**.

## 1. BDD testing approach (Go, minimal dependencies)

**Decision:** One BDD scenario suite per main use case, written as Go `testing` functions
structured Given/When/Then via a tiny local runner, using **only the Go standard library**
(plus a ~40-line internal test helper). These are the *only* `_test.go` files in the repo.
Scenarios run against the **pure** `internal/domain/queue` and `internal/torrent` use cases,
**without a running Wails window or browser**.

**Rationale:** Satisfies constitution principle VI ("BDD for every main use case, no other
tests") *and* principle V (minimal dependencies) *and* the user's "no unit tests or e2e"
directive. A stdlib-based Given/When/Then runner has zero new test dependencies and keeps
the suite human-readable.

**Alternatives considered:**
- **Ginkgo + Gomega** — powerful but two heavy dependencies and a separate test binary;
  rejected (violates minimal dependencies).
- **godog / Cucumber** — full Cucumber DSL, heavier, and its `.feature` files are a second
  artifact format; rejected.
- **goconvey (smartystreets)** — a single light dependency that gives a Given/When/Then
  feel; acceptable but still a new dependency, rejected in favour of zero-dep.
- **Frontend unit/e2e tests (Playwright/Vitest)** — explicitly excluded by the user and by
  principle VI; the Svelte layer is thin presentation over tested use cases.

## 2. `.torrent` parsing and info-hash (duplicate detection)

**Decision:** Read a `.torrent` with a **minimal, hand-rolled bencode decoder** (an internal
`internal/torrent/bencode.go`), then compute the **info hash = SHA-1** (stdlib
`crypto/sha1`) of the canonical bencoded bytes of the top-level `info` dictionary. The
file name is read from `info.name` (UTF-8, falling back to `info.name.utf-8`). Deduplicate
by info hash (FR-011), not by file name or path.

**Rationale:** Parsing `.torrent` is not in the Go stdlib, so *some* decoding is required;
keeping it to a small, single-purpose bencode decoder (a handful of structs: dictionary,
list, byte string, integer) plus stdlib SHA-1 honors principle V far better than a
full bittorrent library, and keeps the download engine out of scope (per the spec's
assumption that the engine is provided elsewhere).

**Alternatives considered:**
- **Full bittorrent/peer library** — would bring the download engine into scope and add
  heavy deps; rejected (out of scope + minimal deps).
- **Deduplicate by file name or path** — rejected: identical content under a new name would
  slip through (the spec's duplicate rule is content-based).
- **Correctness note:** the info hash is SHA-1 of the *exact* bencoded `info` value as it
  appears in the file (keys in the order and bytes the file uses); re-serialize from the
  parsed `info` dict only if it reproduces those bytes. Verified against a known-good
  `.torrent` fixture in the BDD suite.

## 3. Wails3 Go↔JS binding + event pattern

**Decision:** Expose the pure use cases through a thin `app/queueservice.go` adapter that
is registered with Wails3, generating `frontend/bindings/<module>/queueservice.ts` and the
event names under `frontend/bindings/events/`. The frontend (Svelte) calls Go **only**
through these generated bindings and **only** through registered events — no other transport
(constitution principle II).

Grounded in the existing generated bindings:
- A Go service method generates a TS function calling `Call.ByID(<id>, ...args)` that
  returns a `CancellablePromise<T>` from `@wailsio/runtime` (see
  `frontend/bindings/changeme/greetservice.ts`). The cancellable promise suits a download
  context (a paused download can cancel an in-flight call).
- Custom events are named constants in `frontend/bindings/events/index.ts` (e.g. `Time`),
  driven by the Wails runtime; the adapter emits a `queue:update` (or `queue:progress`)
  event carrying `{ id, status, progressPercent }` so the UI reflects changes within 1s
  (SC-002) without polling.

**Rationale:** This is the native Wails3 surface (confirmed by the repo's generated files)
and is the only sanctioned frontend→Go path.

**Alternatives considered:**
- **Custom WebSocket / HTTP bridge** — rejected: Wails already provides bindings + events;
  adding a second transport violates principle II.
- **Polling the queue from the UI** — rejected: a push event is simpler and meets SC-002
  without a timer.
- **Exact API confirmation:** the precise Wails3 v3 service-registration and event API is
  confirmed against the official Wails3 docs and the generated `bindings/` output at
  implementation time; the *pattern* above is fixed, only the exact identifiers follow the
  generator.

## 4. Responsive light / pastel Svelte UI

**Decision:** Svelte 5 (runes) + Vite + TypeScript, one main page (`QueuePage.svelte`)
composing `QueueList` + `QueueItemRow` (name, status, progress %) + `AddTorrentButton`
(which triggers the native `.torrent` picker via a Go binding). A single light theme with
pastel accents; layout in flex/grid with relative units and in-container scroll so it
reflows at any window size. Accessibility (sufficient contrast, keyboard-operable, semantic
controls) per principle III, verified manually.

**Rationale:** Directly realizes principles III (simple UX) and IV (responsive design);
uses the project's default stack (principle V).

**Alternatives considered:**
- **A component/UI library (e.g. Skeleton, flowbite)** — rejected for v1: a minimal custom
  theme meets the pastel requirement with zero added dependencies.
- **Dark theme** — out of scope for v1 (documented assumption).
