# Implementation Plan: Analyze Torrent Content

**Branch**: `005-analyze-torrent` | **Date**: 2026-12-31 | **Spec**: [spec.md](./spec.md)

**Note**: This plan is filled in by the `/speckit.plan` command; its definition describes the execution workflow.

## Summary

When the user adds a `.torrent` file, the application parses it per the BitTorrent
(v1, BEP-0003) specification, captures the **complete** metadata needed for a future
download feature to connect to trackers and download the files — information hash,
piece length, the pieces, the file layout, tracker URL(s), and optional fields —
persists that metadata keyed to the torrent, and removes it when the torrent is
deleted. No new user interface is added.

**Key technical approach**: the repository already ships a **zero-dependency bencode
decoder** (`internal/torrent/bencode.go`, fully tested) and `AddTorrent` already calls
`ParseTorrent`. This feature therefore **extends the existing parser and persistence**
rather than adding any dependency:

- Extend `torrent.ParsedTorrent` to carry the full v1 metadata (piece length, pieces,
  file layout, trackers, optional fields) and enforce v1-only (reject `info.metainfo`).
- Add a small domain **metadata store** that persists the parsed metadata keyed by
  information hash, mirroring the feature-004 JSON-in-config-dir mechanism.
- Orchestrate in the app layer: on add → store metadata + add queue item; on delete →
  remove queue item + remove metadata.
- The frontend `QueueItem` binding is **unchanged** — the metadata is consumed
  internally, so no UI or binding work is required.

## Technical Context

**Language/Version**: Go 1.26 (module `torrento`, `go 1.26.0` in `go.mod`); frontend Svelte v5 + TypeScript via Wails3 (unchanged).

**Primary Dependencies**: Wails v3.2.0 (application shell, existing). **No new dependency** — the existing zero-dependency bencode decoder in `internal/torrent/bencode.go` is reused; bencode-go is **not** added (see research D1, constitution V).

**Storage**: JSON file in the OS config directory (`os.UserConfigDir()/torrento/`), reusing the feature-004 persistence mechanism. The parsed metadata is stored alongside the persisted queue, keyed by information hash.

**Testing**: Go `testing` package, one BDD suite per main use case (Given/When/Then in comments), per constitution VI. No non-BDD tests.

**Target Platform**: macOS (primary dev target), cross-platform desktop via Wails3.

**Project Type**: desktop-app (Wails3 shell + Go service layer + Svelte/TS frontend).

**Performance Goals**: Parsing a typical `.torrent` (a few KB to a few hundred KB of
encoded metadata) completes in under 1 second (SC-005). The existing real-torrent BDD
suite already exercises a ~750 MB single-file torrent; the added fields are cheap.

**Constraints**:
- No new direct dependency (constitution V); the domain stays free of Wails/UI types and is testable without a running window (constitution II).
- The frontend binding for `QueueItem` must not change (metadata is internal; no new UI per spec).
- Invalid / non-bencode / missing-info input is rejected without partial side effects (FR-008); v2/hybrid torrents (`info.metainfo` present) are rejected as out of scope (FR-011).

**Scale/Scope**: single-user desktop; a modest number of concurrent torrents. Metadata sizes are small (pieces scale with torrent size but typical torrents are small).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-checked after Phase 1 design — all gates still pass (no new dependency, domain stays UI-free, every new use case has a BDD suite).*

| # | Principle | Gate | Status |
|---|-----------|------|--------|
| I | Clean Code | `gofmt` + `go vet` clean; single-purpose functions; no magic values; errors handled at boundaries | PASS — parser/store changes follow existing style; new fields are named; parse errors propagate to a user-facing `AddError` |
| II | Clean Architecture | domain/use-case layer free of UI/framework types, testable without Wails; frontend reaches Go only via bindings | PASS — the new metadata store and parser live in pure packages (stdlib only); the `torrentmeta` store persists the enriched `torrent.ParsedTorrent` directly (a pure stdlib leaf the domain may import; no adapter mapping needed); `QueueItem` binding unchanged |
| III | Simple UX | each screen one obvious action; explicit states; immediate feedback | N/A — no UI change this feature |
| IV | Responsive Design | layout reflows at any window size | N/A — no UI change this feature |
| V | Minimal Dependencies | add a dependency only when its absence costs more than its presence; no new framework without an amendment | PASS — **reuse the existing bencode decoder; do NOT add bencode-go** (research D1). No new dependency at all |
| VI | Behaviour-Driven Tests (NON-NEGOTIABLE) | one BDD suite per main use case; no other test style | PASS — new/updated BDD suites for complete-parse, persist-metadata, remove-metadata; existing parse/reject suites retained |

**Result**: No violations. **Complexity Tracking not required.**

## Project Structure

### Documentation (this feature)

```text
specs/005-analyze-torrent/
├── plan.md                 # This file
├── research.md             # Phase 0 output
├── data-model.md           # Phase 1 output
├── quickstart.md           # Phase 1 output
├── contracts/
│   └── metadata-file-format.md   # Phase 1 output — persisted metadata JSON contract
└── tasks.md                # Phase 2 output (/speckit.tasks — NOT created here)
```

### Source Code (repository root)

```text
internal/
├── torrent/
│   ├── bencode.go          # UNCHANGED — zero-dep bencode decoder/encoder (reused)
│   ├── torrent.go          # EXTENDED — ParsedTorrent gains piece length, pieces, file
│   │                       #   layout, trackers, optional fields; enforce v1-only
│   └── torrent_test.go     # EXTENDED — BDD suites for complete parse + v1-only rejection
└── domain/
    └── torrentmeta/        # NEW — metadata store keyed by info hash (JSON, config dir)
        ├── metadata.go     #   Store (Save/Get/Remove) over torrent.ParsedTorrent (the TorrentMetadata shape)
        └── metadata_test.go#   BDD suites: persist + remove + retrieve
app/
└── queueservice.go         # EXTENDED — on add: store metadata; on delete: remove metadata;
                            #   add GetTorrentMetadata accessor for the future download feature
internal/domain/queue/      # UNCHANGED shape — QueueItem stays lean; persistence (feat 004)
main.go                     # UNCHANGED — Load/Save wiring already in place
frontend/                   # UNCHANGED — no new UI, binding unchanged
```

**Structure Decision**: The existing layout (Wails `app/` service layer over pure
`internal/domain/` and `internal/torrent/`) is kept. Two small additions: (1) the
`torrent` parser is enriched in place (it is the natural home of parse output and its
BDD tests already live here), and (2) a new `internal/domain/torrentmeta/` package holds
the metadata store — a distinct concern from queue state, persisted with the same
JSON-in-config-dir mechanism as feature 004. No framework types enter the domain, and the
frontend binding is untouched.

## Complexity Tracking

> No Constitution Check violations, so no justifications are required.
