# Implementation Plan: Launch Torrent Download

**Branch**: `006-launch-download` | **Date**: 2026-12-31 | **Spec**: [spec.md](./spec.md)

**Note**: This plan is filled in by the `/speckit.plan` command; its definition describes the execution workflow.

## Summary

When a torrent is added and its content is read, the application **automatically
launches a download**: it contacts the torrent's tracker(s), connects to peers,
retrieves and verifies the pieces, assembles the file(s) into the download folder,
and drives the queue item from `Queued` → `Downloading` → `Finished` (or `Failed`).
Each torrent downloads **independently in its own lane** (parallel goroutine), and a
**configurable global cap** bounds how many download at once, with the oldest waiting
torrent promoted as each slot frees. Pausing/quit keeps the partial data on disk so a
resume continues from where it left off.

**Key technical approach**: this feature builds the **download engine** that the prior
features deliberately left as a "future feature." The repository already ships a
zero-dependency bencode codec (`internal/torrent/bencode.go`) and parsed metadata
(`internal/domain/torrentmeta/`, feature 005) plus a queue state machine
(`internal/domain/queue/`). This feature **adds two new pure-domain packages and one
adapter layer, with no new external dependency**, consistent with the project's
established zero-dependency direction (feature 005, research D1):

- **`internal/bittorrent/`** (NEW) — a minimal **v1 BitTorrent client**: tracker
  announce (HTTP + UDP, BEP-0003/0015), peer TCP handshake + exchange (BEP-0010),
  piece fetch/verify (SHA-1 against `info.pieces`), and file assembly into the
  download folder with `.part` + atomic rename. Network I/O sits behind small
  interfaces so the logic is BDD-testable without real sockets.
- **`internal/domain/download/`** (NEW) — a `DownloadManager` that owns the
  configurable global cap, the oldest-first waiting queue, and the set of active
  downloads, launching/stopping them independently and promoting the next waiting
  torrent when a slot frees.
- **`internal/domain/settings/`** (NEW) — a tiny store for the persistent
  `maxActiveDownloads` cap, mirroring the `torrentmeta` JSON-in-config-dir mechanism.
- **`app/queueservice.go`** (EXTENDED) — wires add→`Launch`, pause→`Stop`+free-slot,
  resume→re-launch (with a `.part` re-check), delete→`Stop`; feeds live progress into
  the existing `queue:update` event.
- **Frontend** (small addition) — a cap control on the main queue screen plus the
  `GetMaxActiveDownloads`/`SetMaxActiveDownloads` bindings; progress display already
  exists (the `queue:update` payload carries `ProgressPercent`).

**Central decision (flagged for confirmation):** the engine is built **zero-dependency**
(stdlib `net`/`net/http` + the existing bencode codec). This keeps Constitution V
satisfied with **no amendment**. The realistic alternative — adopting a BitTorrent
library such as `github.com/anacrolix/torrent` — would cut effort drastically but
**violates V and requires a constitution amendment**. See [research.md D1](./research.md);
this plan proceeds on the zero-dependency baseline.

## Technical Context

**Language/Version**: Go 1.26 (module `torrento`, `go 1.26.0`); frontend Svelte v5 +
TypeScript via Wails3.

**Primary Dependencies**: **None new (zero-dependency baseline).** The Go standard
library (`net`, `net/http`, `crypto/sha1`, `sync`, `context`) plus the existing
`internal/torrent/bencode.go` codec cover tracker announce and the bencoded peer
protocol. **This is a flagged decision** (research D1): a BitTorrent library would be a
major dependency requiring a Constitution V amendment.

**Storage**:
- `settings.json` (NEW, config dir) — `maxActiveDownloads`, mirroring `metadata.json`.
- `queue.json` (UNCHANGED, v1) — no schema change; the cap lives in `settings.json`.
- **Download output** — a `.part` file per active torrent in the user's download folder,
  atomically renamed to the final name(s) on completion (resume via `.part` re-check).

**Testing**: Go `testing`, one BDD suite (Given/When/Then) per main use case, per
constitution VI. Network I/O is abstracted behind interfaces so the concurrency,
orchestration, and protocol-logic suites run against in-memory doubles — no real sockets,
no flakiness.

**Target Platform**: macOS (primary dev target), cross-platform desktop via Wails3.

**Project Type**: desktop-app (Wails3 shell + Go service layer + Svelte/TS frontend).

**Performance Goals**: the global cap (default a modest **5**) keeps the app responsive
even with many torrents (SC-003); each active download fetches its pieces in parallel
across its peers so a single torrent still completes promptly. No hard latency/throughput
target beyond "stays responsive under the default cap."

**Constraints**:
- No new direct dependency (constitution V); domain packages stay free of Wails/UI types
  and are testable without a running window (constitution II).
- v1 torrents only (FR-009/edge cases); no tracker + no web seed ⇒ not launched, left
  `Queued` with a clear indication.
- Resume reuses already-received data via a `.part` re-check (FR-021); on restart,
  `Downloading` → `Paused` (FR-015).
- Per-connection cap within a single torrent is **out of scope**; concurrency = the
  global active-download cap only (research D5).

**Scale/Scope**: single-user desktop; the cap bounds concurrent downloads, the waiting
queue is otherwise unbounded (memory-bounded by queue size), and typical torrents are
small-to-large (multi-GB). This is the largest feature in the project; the tasks will be
extensive and are naturally ordered tracker → peer → pieces → assembly → scheduler
(research D3).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-checked after Phase 1 design — all gates
still pass under the zero-dependency baseline.*

| # | Principle | Gate | Status |
|---|-----------|------|--------|
| I | Clean Code | `gofmt` + `go vet` clean; single-purpose functions; no magic values; errors at boundaries | PASS — the engine is split into small, named functions; the cap default and protocol constants are named; network/IO errors propagate or are retried, never ignored |
| II | Clean Architecture | domain free of UI/framework types, testable without Wails; frontend reaches Go only via bindings | PASS — `bittorrent/` and `download/` are pure Go (stdlib only, network behind interfaces); `settings/` mirrors `torrentmeta/`; the app layer wires them and is the only package importing Wails; new bindings (`Get/SetMaxActiveDownloads`) are the sole new frontend↔Go surface |
| III | Simple UX | one obvious primary action; explicit states; immediate feedback | PASS — the Add action and the 5-state row are preserved; the cap control is a single small addition near the download-folder bar; live progress already exists |
| IV | Responsive Design | layout reflows at any window size | PASS — the cap control joins the existing flex `folder-bar` and reflows with it |
| V | Minimal Dependencies | add a dependency only when its absence costs more; no new major library without an amendment | **PASS under the zero-dependency baseline (research D1). FLAGGED:** a BitTorrent library (e.g. `anacrolix/torrent`) is a viable alternative that would VIOLATE V and require an amendment — surfaced for the user to confirm before `/speckit.tasks` |
| VI | Behaviour-Driven Tests (NON-NEGOTIABLE) | one BDD suite per main use case; no other test style | PASS — cap/concurrency, tracker announce, peer handshake, piece verify, assembly, resume, no-source each get a BDD suite; network behind interfaces keeps them deterministic |

**Result**: No violations under the zero-dependency baseline. **Complexity Tracking not
required** — but principle V carries a single flagged decision (library vs. zero-dep) that
is an amendment-level call; it is recorded in [research.md D1](./research.md) and raised
in the completion report.

## Project Structure

### Documentation (this feature)

```text
specs/006-launch-download/
├── plan.md                 # This file
├── research.md             # Phase 0 output
├── data-model.md           # Phase 1 output
├── quickstart.md           # Phase 1 output
├── contracts/
│   ├── settings-file-format.md   # NEW — maxActiveDownloads persistence
│   ├── download-ui-contract.md   # NEW — Get/SetMaxActiveDownloads bindings + queue:update
│   └── bittorrent-v1-protocol.md # NEW — tracker + peer protocol implemented
└── tasks.md                # Phase 2 output (/speckit.tasks — NOT created here)
```

### Source Code (repository root)

```text
internal/
├── bittorrent/             # NEW — minimal v1 BitTorrent client (pure, stdlib + bencode)
│   ├── tracker.go          #   announce over HTTP (BEP-0003) + UDP (BEP-0015); tier + backoff
│   ├── peer.go             #   TCP handshake + extension handshake (BEP-0010); request/piece
│   ├── client.go           #   per-torrent download loop: peers -> pieces -> verify -> assemble
│   ├── pieces.go           #   piece index math + SHA-1 verification against info.pieces
│   ├── allocator.go        #   .part allocation + atomic rename to final file(s)
│   └── *_test.go           #   BDD suites (network behind interfaces)
├── domain/
│   ├── download/           # NEW — DownloadManager: global cap, waiting queue, active set
│   │   ├── manager.go      #   Launch/Stop/Pause/Resume/Promote; oldest-first; independence
│   │   ├── settings.go?    #   (cap type may live in settings/ instead — see data-model)
│   │   └── manager_test.go #   BDD suites for concurrency/promotion/independence
│   ├── settings/           # NEW — maxActiveDownloads store (JSON, config dir, mirrors torrentmeta)
│   │   ├── settings.go
│   │   └── settings_test.go
│   ├── queue/              # UNCHANGED shape/contract — Status, transitions, persistence (feat 004)
│   └── torrentmeta/        # UNCHANGED — metadata store (feat 005); read by the engine
app/
├── queueservice.go         # EXTENDED — add->Launch, pause->Stop+free slot, resume->re-launch,
│                           #   delete->Stop; feed progress into queue:update; cap getters/setters
└── downloadmanager.go?     # (app-side wiring of internal/domain/download + bittorrent)
internal/torrent/           # UNCHANGED — bencode codec + ParsedTorrent (reused by the engine)
main.go                     # EXTENDED — start the DownloadManager on boot; promote paused items
frontend/
├── src/pages/QueuePage.svelte      # EXTENDED — add a cap control + load/show maxActiveDownloads
├── src/components/ConcurrencyControl.svelte  # NEW — small raise/lower control
└── src/lib/wails/index.ts          # REGENERATED bindings: Get/SetMaxActiveDownloads
```

**Structure Decision**: the existing layout (Wails `app/` over pure `internal/domain/` and
`internal/torrent/`) is kept. Three new pure packages are added:
`internal/bittorrent/` (the protocol/engine — kept out of the UI/domain-orchestration
layer so it can be tested without a window), `internal/domain/download/` (the
concurrency scheduler — a distinct concern from queue *state*, like `torrentmeta` is
distinct from queue *items*), and `internal/domain/settings/` (the persistent cap,
mirroring the `torrentmeta` JSON-in-config-dir pattern). No framework types enter the
domain; the only new frontend↔Go surface is the two cap bindings plus the already-defined
`queue:update` progress event.

## Complexity Tracking

> No Constitution Check violations, so no justifications are required.
>
> (For the record: the single flagged decision — BitTorrent library vs. zero-dependency
> engine — is **not** a violation under the chosen baseline; it would become one only if
> the library route is taken, which requires a Constitution V amendment. See
> [research.md D1](./research.md).)
