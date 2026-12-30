# Contract: Queue File Format

**Branch**: `004-persist-queue` | **Date**: 2026-12-30

This contract defines the on-disk JSON format for the persisted download queue. It is the interface between the Go persistence layer and the file system.

## File

- **Path**: `<os-user-config-dir>/torrento/queue.json`
  - macOS: `~/Library/Application Support/torrento/queue.json`
  - Windows: `%APPDATA%/torrento/queue.json`
  - Linux: `~/.config/torrento/queue.json`
- **Encoding**: UTF-8 JSON
- **Human-inspectable**: Yes (FR-005)

## Schema

```json
{
  "version": 1,
  "items": [
    {
      "ID": "item-1",
      "InfoHash": "abc123...",
      "Name": "ubuntu-24.04.iso",
      "SourcePath": "/home/user/Downloads/ubuntu.torrent",
      "Status": "Paused",
      "DownloadedBytes": 524288000,
      "TotalBytes": 1048576000,
      "CreatedAt": "2026-12-30T10:30:00Z"
    }
  ]
}
```

### Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `version` | integer | Yes | Format version. Current: `1`. If this does not match the current application's expected version, the file is discarded and an empty queue is used (FR-011). |
| `items` | array of objects | Yes (may be empty) | The ordered list of queue items. |
| `items[].ID` | string | Yes | Stable item handle, e.g., `item-1`. |
| `items[].InfoHash` | string | Yes | 32-char hex SHA-1 content fingerprint. |
| `items[].Name` | string | Yes | Display name. |
| `items[].SourcePath` | string | Yes | Path to the `.torrent` file. |
| `items[].Status` | string | Yes | One of: `Queued`, `Downloading`, `Paused`, `Failed`, `Finished`. |
| `items[].DownloadedBytes` | integer | Yes | Bytes downloaded so far (≥ 0). |
| `items[].TotalBytes` | integer | Yes | Total download size (> 0). |
| `items[].CreatedAt` | string | Yes | RFC 3339 timestamp. |

## Write Contract (Save)

- **Trigger**: Called after every state-changing operation (AddTorrent, Pause, Resume, Retry, Remove, RemoveBatch, UpdateProgress, SetFailed) and on application quit.
- **Algorithm**:
  1. Serialize the current `QueueState` (version + items) to JSON.
  2. Write to a temporary file in the same directory as the target file.
  3. Rename the temp file to the target path (atomic on POSIX and NTFS).
- **Error handling**: If the write fails, the error is logged but does not crash the application. The in-memory queue continues to operate normally. The next save attempt will retry.
- **Concurrency**: The save is guarded by the `DownloadQueue` mutex, so only one save can happen at a time. If a save is in progress when a state change occurs, the state change is applied to the in-memory queue and the next save will reflect it.

## Read Contract (Load)

- **Trigger**: Called once on application startup, before the window opens.
- **Algorithm**:
  1. Resolve the file path via `os.UserConfigDir()`.
  2. If the file does not exist, return an empty queue (no error — this is the normal first-launch case).
  3. Read and parse the JSON.
  4. If parsing fails (corrupted, unreadable), return an empty queue and log a warning. The application does not crash (FR-011).
  5. If `version != 1`, return an empty queue and discard the file. No migration (FR-011, clarification).
  6. For each item with `Status == "Downloading"`, change it to `Paused` (FR-006).
  7. Recompute `nextID` as `max(item IDs) + 1`, or `1` if empty.
  8. Return the populated queue.
- **Error handling**: All error paths result in an empty queue, not a crash. The application may optionally show a non-blocking toast notification ("Saved queue could not be loaded").

## Versioning

- **Current version**: `1`
- **Version increment policy**: When the JSON schema changes (fields added, removed, or renamed), increment `version` and update the expected version in the `Load` check. No migration code is written — old files are discarded.
- **No migration**: This is a deliberate choice for the current development stage (clarification 2026-12-30). When the application is mature enough that users have significant data, a migration mechanism may be added in a future feature.
