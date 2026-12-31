# Data Model: Analyze Torrent Content (005-analyze-torrent)

Phase 1 output. Canonical definitions of the metadata captured from a v1 `.torrent`
file and how it is stored/retrieved/removed. Field constraints are derived from the
functional requirements in [spec.md](./spec.md).

## Entities

### TorrentMetadata

The complete, persisted metadata captured when a v1 `.torrent` is added. This is the
object the future "connect to trackers and download" feature consumes (FR-004, FR-010).

**Implementation note:** the parser's `torrent.ParsedTorrent` (enriched by T002) *is* this
`TorrentMetadata` shape; the `torrentmeta` store persists it directly — no separate type, no
adapter mapping.

| Field | Type | Constraint | Source / FR |
|-------|------|-----------|-------------|
| `InfoHash` | string | Required; non-empty; 40 hex chars (v1 SHA-1 of the bencoded `info` dict). The stable identity / dedup key. | FR-002, FR-009 |
| `Name` | string | Required; non-empty (`info.name`, or `info.name.utf-8`). | FR-002 |
| `PieceLength` | int64 | Required; `> 0` (`info "piece length"`). Absence ⇒ invalid torrent (rejected). | FR-002, FR-008 |
| `Pieces` | []byte | The concatenated per-piece SHA-1 hashes (`info.pieces`); length a multiple of 20. Empty only if the torrent is single-piece with none. | FR-002 |
| `SingleFile` | bool | `true` when the torrent carries `info.length` (not `info.files`). | FR-002, FR-007 |
| `Files` | []TorrentFile | Present for multi-file torrents; each entry validated. For a single-file torrent this is empty (see `SingleFile`). | FR-002, FR-007 |
| `TotalBytes` | int64 | Required; `> 0` (single-file `info.length`, or sum of multi-file lengths). | FR-002, FR-008 |
| `Trackers` | []Tracker | `announce` (single) and/or `announce-list` (tiers). May be empty (no tracker ⇒ flagged, not rejected). | FR-002, FR-003 |
| `WebSeeds` | []string | `info`/top-level `url-list`. Optional. | FR-003 |
| `Comment` | string | Optional; captured when present. | FR-003 |
| `CreatedBy` | string | Optional; `created by`. | FR-003 |
| `CreationDate` | int64 | Optional; `creation date` (Unix seconds). | FR-003 |
| `Private` | bool | Optional; `private` flag, default `false` when absent. | FR-003 |
| `CapturedAt` | time.Time | When this metadata was captured (mirrors `QueueItem.CreatedAt`). | FR-005 |

### TorrentFile

One file within a multi-file torrent.

| Field | Type | Constraint | Source / FR |
|-------|------|-----------|-------------|
| `Path` | []string | Relative path segments from `info.files[].path`; non-empty. | FR-002, FR-007 |
| `Length` | int64 | `> 0` (`info.files[].length`). | FR-002 |

### Tracker

A tracker source, preserving tier ordering.

| Field | Type | Constraint | Source / FR |
|-------|------|-----------|-------------|
| `URL` | string | A single announce URL (`announce`, or one URL from an `announce-list` tier). | FR-002 |
| `Tier` | int | Tier index from `announce-list` (0 for the single `announce`). Optional/derived. | FR-002 |

### Persistent Metadata Store (conceptual)

- **Key**: `InfoHash` (string). One `TorrentMetadata` per active torrent (FR-010).
- **Backing**: JSON file `metadata.json` in the OS config directory (`os.UserConfigDir()/torrento/`),
  mirroring feature 004 (which uses `queue.json`); see [contracts/metadata-file-format.md](./contracts/metadata-file-format.md).
- **Operations**: `Save(TorrentMetadata)`, `Get(InfoHash) (TorrentMetadata, found bool)`,
  `Remove(InfoHash)`.

## Relationships

- A parsed `TorrentMetadata` is **created on add** and **removed on delete** — a 1:1
  lifecycle with the `QueueItem` that references the same `InfoHash` (FR-005, FR-006).
- The metadata store is keyed by `InfoHash`, the same value used for dedup
  (`QueueItem.InfoHash`, FR-009).
- `TorrentMetadata.Files[]` → 0..n `TorrentFile` (multi-file only).
- `TorrentMetadata.Trackers[]` → 0..n `Tracker`.

## Validation rules (from requirements)

- **FR-008 / invalid input**: a non-bencode file, a missing `info` dict, a missing/zero
  `PieceLength`, a missing `Name`, or a `TotalBytes <= 0` are all rejected; the add is
  all-or-nothing (no metadata stored, no queue item added).
- **FR-011 / v1-only**: an `info` dict containing `metainfo` (BEP-0052) is treated as
  v2/hybrid and rejected as "unsupported version."
- **FR-002 / pieces integrity**: `len(Pieces) % 20 == 0` (SHA-1 size); a non-multiple is
  an invalid torrent and is rejected.
- **FR-003 / optionality**: `Comment`, `CreatedBy`, `CreationDate`, `WebSeeds`, `Private`
  are absent-by-default and must not be required.
- **No tracker**: an empty `Trackers` + empty `WebSeeds` is a valid torrent that is
  recorded as having no known source (not rejected).

## State transitions

`TorrentMetadata` is **immutable once created**: captured on add (FR-005) and removed on
delete (FR-006). It has no lifecycle/status field of its own; the associated `QueueItem`
owns the download status (Queued/Downloading/Paused/Failed/Finished). No transition table
applies beyond created → removed.
