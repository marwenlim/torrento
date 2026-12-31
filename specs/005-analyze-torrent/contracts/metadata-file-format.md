# Contract: Persisted Torrent Metadata File Format

Phase 1 output. The on-disk JSON contract for the torrent metadata store
(`internal/domain/torrentmeta/`). This is the **internal storage contract** — it is not
exposed to the frontend (the `QueueItem` binding is unchanged). It mirrors the
feature-004 queue-file format (same config directory, same JSON-in-config-dir mechanism,
atomic write-to-temp + rename).

## Location

- **macOS**: `~/Library/Application Support/torrento/`
- **Windows**: `%APPDATA%\torrento\`
- **Linux**: `~/.config/torrento/`

Resolved via `os.UserConfigDir()`. The metadata store lives in the same directory as the
feature-004 `queue.json`.

**File name:** `torrento/metadata.json` on all platforms, mirroring feature 004's `queue.json`.

## Shape

The store persists the full `TorrentMetadata` set (see
[data-model.md](../data-model.md)) keyed by `InfoHash`. Example (one torrent, indented
for readability — stored compactly, UTF-8):

```json
{
  "version": 1,
  "metadata": {
    "96d8862d1cc2033dbe290c3336f12e1e4dd9d45a": {
      "infoHash": "96d8862d1cc2033dbe290c3336f12e1e4dd9d45a",
      "name": "rimworld_enUS_1_7_5041_rev1065_.dmg",
      "pieceLength": 16384,
      "pieces": "<base64 of the concatenated SHA-1 hashes>",
      "singleFile": true,
      "files": [
        { "path": ["a", "b", "c.txt"], "length": 1234 }
      ],
      "totalBytes": 751189648,
      "trackers": [
        { "url": "udp://tracker.example.com:6969/announce", "tier": 0 }
      ],
      "webSeeds": ["http://seed.example.com/"],
      "comment": "optional comment",
      "createdBy": "qBittorrent/5.0.0",
      "creationDate": 1700000000,
      "private": false,
      "capturedAt": "2026-12-31T10:15:30Z"
    }
  }
}
```

## Field semantics and constraints

| Field | Notes |
|-------|-------|
| `version` | Format version; `1` for this feature. On load, a mismatch discards the file (no migration), same as feature 004. |
| `metadata` | A map keyed by `InfoHash` (40 hex chars). May be empty (`{}`) or absent. |
| `infoHash` | 40-char hex v1 SHA-1; the map key and dedup key (FR-002, FR-009). |
| `name` | Non-empty; from `info.name` or `info.name.utf-8` (FR-002). |
| `pieceLength` | `> 0`; required for a valid v1 torrent (FR-002, FR-008). |
| `pieces` | Raw bytes, JSON base64-encoded; length a multiple of 20 (FR-002). |
| `singleFile` | `true` ⇒ `files` is empty and the torrent uses `info.length`. |
| `files` | Multi-file layout; each entry `path` (segment list) + `length` `> 0` (FR-002, FR-007). |
| `totalBytes` | `> 0` (FR-002). |
| `trackers` | `announce` and/or `announce-list` tiers; may be empty (no tracker ⇒ flagged, not rejected) (FR-002, FR-003). |
| `webSeeds` | `url-list`; optional (FR-003). |
| `comment`, `createdBy`, `creationDate`, `private` | Optional; captured when present (FR-003). |
| `capturedAt` | RFC 3339 timestamp of capture (FR-005). |

## Invariants

- **Atomic write**: written to a temp file in the same directory, then atomically renamed
  over the target, so an interrupted write never corrupts the live file (FR-008-adjacent,
  crash safety; same pattern as feature 004).
- **One entry per `InfoHash`**: the store holds exactly one `TorrentMetadata` per active
  torrent; deleting a torrent removes its entry (FR-006).
- **No frontend exposure**: this file and its types are internal; the Wails binding for
  `QueueItem` is unchanged (spec Assumptions).
- **v1-only**: an `info.metainfo` (BEP-0052) torrent is never written here (rejected as
  unsupported, FR-011).
- **No partial write on failure**: a failed parse adds neither a queue item nor a metadata
  entry (FR-008).

## Load behaviour

- Missing / empty / corrupt file ⇒ empty store, no error (graceful degradation, as
  feature 004).
- `version != 1` ⇒ the file is discarded and the store starts empty (no migration).
