# Research: Analyze Torrent Content (005-analyze-torrent)

Phase 0 output. All Technical Context unknowns from `plan.md` are resolved below.
Format per artifact: **Decision / Rationale / Alternatives considered**.

## D1 — Reuse the existing bencode decoder; do NOT add bencode-go

- **Decision**: Extend the existing zero-dependency bencode decoder in
  `internal/torrent/bencode.go` and the `torrent.ParseTorrent` entry point. Add **no**
  external dependency.
- **Rationale**:
  - The repository already ships a working, BDD-tested bencode decoder/encoder
    (`bencode.go` + `torrent_test.go`) covering dict/list/bytes/int — the full bencode
    value set. Every field this feature needs (piece length, pieces, `files`,
    `announce`/`announce-list`, `url-list`, `comment`, `created by`, `creation date`,
    `private`) is representable with dict/list/bytes/int; no new decode capability is
    required.
  - Constitution **V (Minimal Dependencies)**: add a dependency only when its absence
    costs more than its presence. The decoder already exists and works, so bencode-go's
    only benefit (a parser we already have) provides no cost saving.
  - The user *suggested* bencode-go "to simplify," but simplification is already achieved
    by the in-repo decoder. Honoring the intent (use a mature parser) without the
    dependency is the better trade-off.
- **Alternatives considered**:
  - *Add bencode-go* — rejected: new direct dependency with no marginal benefit; violates
    constitution V; a new library would also need version-pinning and maintenance tracking.
  - *Hand-roll a richer decoder* — unnecessary: the existing decoder already covers the
    required value types; only the *field extraction* (not the byte grammar) needs work.

## D2 — Where the parsed metadata is stored

- **Decision**: A small domain metadata store `internal/domain/torrentmeta/` that persists
  the parsed metadata keyed by **information hash**, using the same
  JSON-in-config-dir mechanism as feature 004 (`os.UserConfigDir()/torrento/`).
  The app layer maps `torrent.ParsedTorrent` → the domain metadata type and orchestrates
  store-on-add / remove-on-delete. The frontend `QueueItem` binding is unchanged.
- **Rationale**:
  - FR-010 wants the metadata "retrievable and associated with its torrent (by the
    torrent's stable identity)" for a future download feature → a store keyed by info
    hash is the most direct fit.
  - FR-006 wants it "deleted when the torrent is deleted" → a keyed store gives an
    O(1) remove on delete.
  - The spec says the metadata is "consumed internally … no new UI" → keeping it out of
    the bound `QueueItem` keeps the generated TS binding and the queue payload lean.
  - "Reused from the existing persistence approach" is honored: same config dir, same
    JSON style, same load-on-start / save-on-quit wiring already in `main.go`.
- **Alternatives considered**:
  - *Embed the full metadata in the persisted `QueueItem`* — rejected: `QueueItem` is a
    bound type, so `Pieces`/`Files` would leak into the frontend TS binding and bloat the
    queue payload, contradicting "consumed internally, no new UI."
  - *A parallel `Metadata` map inside the existing `queue.json`* — viable and simpler, but
    it couples two concerns (queue state vs. torrent metadata) into one store and one
    file; the dedicated `torrentmeta` store keeps each concern testable and independently
    removable. (Noted as a fallback if `torrentmeta` proves heavier than expected.)

## D3 — v1-only enforcement

- **Decision**: Treat a torrent as **unsupported** (reject on add, FR-011) when its
  `info` dictionary contains a `metainfo` key (the BEP-0052 v2 marker). All other v1
  fields are parsed as today.
- **Rationale**:
  - The clarification (spec Clarifications, 2026-12-30) scoped this feature to **v1 only**;
    v2/hybrid are deferred to a later feature.
  - `metainfo` is the unambiguous, low-cost signal that a v2 component is present
    (pure v2 and hybrids both carry it). Rejecting on its presence cleanly excludes both
    without full v2/hybrid parsing.
  - The existing info-hash path already computes the v1 SHA-1 over the re-encoded `info`
    dict, which remains the canonical identity for v1 torrents.
- **Alternatives considered**:
  - *Accept hybrids (they are v1-downloadable)* — rejected for this feature per the
    explicit v1-only clarification; a later feature can enable hybrid/v2 by relaxing this
    check.
  - *Detect v2 via piece-layer structure (BEP-0053)* — unnecessary and heavier; the
    `metainfo` marker is sufficient and cheaper.

## D4 — Metadata completeness and normalization

- **Decision**: Capture the full v1 metadata set and normalize the file layout so the
  future download feature needs no original-file re-read (FR-004):
  - Required: `info` name (`name`/`name.utf-8`), piece length, pieces (raw concatenated
    SHA-1 bytes), total size, trackers (`announce` + `announce-list` tiers).
  - Optional (captured when present): `comment`, `created by`, `creation date`,
    `url-list` (web seeds), `private`.
  - File layout: single-file (`info.length`) and multi-file (`info.files[]` with
    `path` segments + `length`) both captured; multi-file entries keep their `path`
    segments and per-file length.
  - `pieces` is stored as raw bytes (JSON base64); its length is validated as a multiple
    of 20 (SHA-1 size).
- **Rationale**:
  - "Enough to connect to trackers and download the files" (FR-002/FR-004) needs
    identity + verification (piece length + pieces) + layout (files/length) + reachability
    (trackers/web seeds). Capturing the optional fields costs little and satisfies the
    "all its information" intent.
  - SC-005 (< 1 s for a few hundred KB) is trivially met: parsing is byte-level and
    pieces for typical torrents are small.
- **Alternatives considered**:
  - *Store only the minimum for download* — rejected: the spec asks for "all its
    information"; the extra fields are cheap and avoid a re-parse later.
  - *Normalize single-file into the `files` list* — rejected: keep single-file and
    multi-file distinct (a `SingleFile` flag or presence of `files`) so the future
    downloader can handle allocation without ambiguity.

## D5 — Reject semantics and partial-state safety (FR-008)

- **Decision**: A parse/validation failure produces a user-facing `AddError`
  (extending the existing `Code: "unreadable"` to also cover "unsupported version" for
  v2/hybrid) and stores **no** metadata and adds **no** queue item — the add is all-or-
  nothing.
- **Rationale**: FR-008 requires no partial side effects; the existing `AddTorrent`
  already returns `*AddError` and only touches the queue when parsing succeeds, so
  metadata storage is gated behind a successful parse exactly like the queue add.
- **Alternatives considered**:
  - *Add the item then mark it invalid* — rejected: contradicts FR-008 "no partial
    metadata stored."

## D6 — Test strategy (constitution VI)

- **Decision**: One BDD suite per new/changed main use case, in the existing
  Given/When/Then comment style:
  - Complete parse (single-file, multi-file, optional fields) — `torrent/torrent_test.go`.
  - v1-only rejection (`metainfo` present) — `torrent/torrent_test.go`.
  - Persist + retrieve metadata by info hash — `torrentmeta/metadata_test.go`.
  - Remove metadata on delete — `torrentmeta/metadata_test.go`.
  - Existing suites (parse-real, synthetic, invalid, missing-file, info-hash round-trip)
    are retained.
- **Rationale**: Constitution VI is non-negotiable and permits no other test style; the
  project already uses this exact pattern.
- **Alternatives considered**: none — VI fixes the style.
