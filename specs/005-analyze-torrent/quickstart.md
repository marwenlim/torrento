# Quickstart: Analyze Torrent Content (005-analyze-torrent)

Phase 1 output. A **validation / run guide** only — it proves the feature works
end-to-end and points to the contracts and data model. Implementation lives in
`tasks.md` and the implementation phase; this file has no full code, no
model/service/controller bodies, and no complete test suites.

## Prerequisites

- Go 1.26+ and the Wails3 toolchain already used by the project.
- The existing zero-dependency bencode decoder in `internal/torrent/bencode.go`
  (reused; **no new dependency** — see [research.md D1](./research.md)).
- At least one valid v1 `.torrent` file for the manual scenarios.

## Quality gates (must pass)

```sh
gofmt -l .                       # no output = clean
go vet ./...                     # clean
go test ./internal/torrent/ ./internal/domain/torrentmeta/ -v   # BDD suites
task lint                        # gofmt + go vet + svelte-check + tsc (unchanged frontend)
```

## Automated validation (BDD suites, constitution VI)

Each main use case has exactly one BDD suite (Given/When/Then). Run with the gates above.

| Use case | Suite (location) | Proves |
|----------|------------------|--------|
| Complete parse, single-file | `TestParseCompleteSingleFile` (`internal/torrent/torrent_test.go`) | FR-002/FR-007: name, piece length, pieces, total, trackers captured |
| Complete parse, multi-file | `TestParseCompleteMultiFile` | FR-002/FR-007: file list with paths + per-file lengths |
| Optional fields captured | `TestParseOptionalFields` | FR-003: comment/created-by/creation-date/url-list/private |
| v1-only rejection | `TestRejectUnsupportedVersion` | FR-011: an `info.metainfo` torrent is rejected as "unsupported version" |
| Invalid input rejected | `TestParseInvalid` (existing) + new | FR-008: non-bencode / missing info / bad pieces ⇒ error, no side effects |
| Persist + retrieve | `TestMetadataStoreSaveGet` (`internal/domain/torrentmeta/metadata_test.go`) | FR-005/FR-010: metadata stored and fetchable by info hash |
| Remove on delete | `TestMetadataStoreRemove` | FR-006: deleting a torrent removes its metadata |

## Manual scenarios

### Scenario 1 — Add a valid torrent, metadata is captured

1. Launch the app (`task run` or `task dev`).
2. Add a valid single-file `.torrent`.
3. **Expected**: the item appears in the queue as before (no UI change); the metadata is
   written to `~/Library/Application Support/torrento/` (macOS) — see
   [contracts/metadata-file-format.md](./contracts/metadata-file-format.md).
4. Inspect the file: it contains `infoHash`, `name`, `pieceLength`, `pieces`
   (base64), `totalBytes`, and `trackers`.

### Scenario 2 — Multi-file torrent

1. Add a multi-file `.torrent`.
2. **Expected**: the stored metadata lists each file with its path segments and length,
   plus `totalBytes` (sum). `singleFile` is `false`.

### Scenario 3 — Restart survives (metadata persists)

1. Add a torrent, quit the app, relaunch.
2. **Expected**: the queue and its metadata are restored (feature 004 + this feature); the
   stored metadata is present and fetchable by info hash.

### Scenario 4 — Delete removes metadata

1. Add a torrent (note its `infoHash` in the metadata file).
2. Delete it.
3. **Expected**: the queue item is gone **and** the metadata entry for that `infoHash`
   is removed from the store (FR-006). No orphaned metadata remains.

### Scenario 5 — Invalid file is rejected with no side effects

1. Try to add a file that is not a valid `.torrent` (e.g. a text file renamed `.torrent`).
2. **Expected**: a clear error is shown; the queue is unchanged; no metadata entry is
   written (FR-008).

### Scenario 6 — v2 / hybrid torrent is out of scope

1. Try to add a v2 or hybrid `.torrent` (one whose `info` dict has `metainfo`).
2. **Expected**: it is rejected as an unsupported version (FR-011); no metadata is stored.

### Scenario 7 — No trackers is allowed

1. Add a tracker-less torrent (no `announce`/`announce-list`/`url-list`).
2. **Expected**: it is accepted; the stored metadata has empty `trackers`/`webSeeds`
   (recorded as having no known source, not rejected).

## Expected outcomes summary

- SC-001: every valid v1 `.torrent` added yields complete metadata, no error.
- SC-002: stored metadata contains all fields needed to reach trackers and download.
- SC-003: invalid inputs rejected, queue and store unchanged.
- SC-004: deleting a torrent removes its metadata; no orphans.
- SC-005: a typical `.torrent` parses in under 1 second.

## Domain-level verification results (T013 / T015)

The GUI cannot run in a headless environment, so the behaviours the GUI depends on
were verified at the domain level. The GUI run of Scenarios 1–7 is the user's manual
acceptance step.

| Scenario | Domain-level result |
|----------|---------------------|
| 1 single-file | PASS — `TestParseCompleteSingleFile` |
| 2 multi-file | PASS — `TestParseCompleteMultiFile` |
| 3 restart survives | PASS — store round-trip verified (a fresh `NewStore` recovered persisted metadata) |
| 4 delete removes | PASS — `TestMetadataStoreRemove` |
| 5 invalid rejected | PASS — `TestParseInvalid` (non-bencode, missing info, bad piece length, pieces % 20) |
| 6 v2/hybrid out of scope | PASS — `TestRejectUnsupportedVersion` |
| 7 tracker-less accepted | PASS — verified: a torrent with no `announce`/`announce-list`/`url-list` parses with empty `trackers`/`webSeeds` |

**SC-005 (performance):** `TestParseRealTorrent` parses a real ~750 MB torrent in
**< 10 ms** (observed 0.00 s), well under the 1-second budget. No dedicated performance
test is kept, to honour constitution VI (BDD suites only); the timing is recorded here.
