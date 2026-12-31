# Contract: Settings File Format (maxActiveDownloads)

**Branch**: `006-launch-download` | **Date**: 2026-12-31

The on-disk JSON contract for the new settings store
(`internal/domain/settings/`). It is an **internal storage contract** — not exposed to the
frontend — and mirrors the feature-005 `metadata.json` contract (same config directory,
same JSON-in-config-dir mechanism, atomic write-to-temp + rename).

## File

- **Path**: `<os-user-config-dir>/torrento/settings.json`
  - macOS: `~/Library/Application Support/torrento/settings.json`
  - Windows: `%APPDATA%\torrento\settings.json`
  - Linux: `~/.config/torrento/settings.json`
- **Encoding**: UTF-8 JSON
- **Human-inspectable**: Yes

## Schema

```json
{
  "version": 1,
  "maxActiveDownloads": 5
}
```

### Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `version` | integer | Yes | Format version. Current: `1`. On load, a mismatch discards the file and defaults are used (no migration), as in features 004/005. |
| `maxActiveDownloads` | integer | No | The global cap on simultaneously active downloads. `≥ 1`. When absent, the default `5` (`DefaultMaxActiveDownloads`) is used (FR-006, FR-008). |

## Write Contract (Save)

- **Trigger**: on every `SetMaxActiveDownloads` (FR-008) and on application quit (same
  wiring as the queue/metadata saves in `main.go`).
- **Algorithm**: serialize `{version, maxActiveDownloads}` to JSON → write to a temp file
  in the same directory → atomic rename over the target.
- **Error handling**: a failed write is logged but does not crash the app; the in-memory
  value continues in use and the next save retries.

## Read Contract (Load)

- **Trigger**: once on startup, before the window opens (alongside the queue/metadata
  loads).
- **Algorithm**:
  1. Resolve the path via `os.UserConfigDir()`.
  2. Missing / empty ⇒ defaults (`maxActiveDownloads = 5`), no error.
  3. Parse; on corrupt ⇒ defaults, log a warning, no crash.
  4. `version != 1` ⇒ discard the file, use defaults (no migration).
  5. Validate `maxActiveDownloads ≥ 1`; an out-of-range value is replaced by the default.

## Invariants

- **Atomic write**: temp file + rename, so an interrupted write never corrupts the live
  file (same pattern as `queue.json` / `metadata.json`).
- **Single scalar**: this file holds app *settings*; the cap is the only setting now, with
  the download folder as a likely future entry (see [research.md D7](../research.md)).
- **Default is authoritative on absence**: a missing key or missing file yields the
  default cap, so the app is always managed even with no configuration (FR-008).
- **No frontend exposure**: this file and its type are internal; the frontend reaches the
  cap only through the `GetMaxActiveDownloads` / `SetMaxActiveDownloads` bindings
  ([download-ui-contract.md](./download-ui-contract.md)).
