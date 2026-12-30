package queue

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// FormatVersion is the on-disk format version. On load, a mismatch is discarded
// and an empty queue is used (FR-011; no migration is performed).
const FormatVersion = 1

// QueueState is the JSON root written to and read from the on-disk queue file.
// It wraps the ordered list of queue items together with a format version.
//
// Fields serialized/restored per data-model.md:
//
//	QueueState.Version    — must equal FormatVersion or the file is discarded.
//	QueueState.Items      — may be empty (nil or []).
//	QueueItem.ID          — non-empty stable handle.
//	QueueItem.InfoHash    — non-empty 32-char hex content fingerprint.
//	QueueItem.Name        — non-empty display name.
//	QueueItem.SourcePath  — path to the selected .torrent file.
//	QueueItem.Status      — one of the five defined statuses.
//	QueueItem.DownloadedBytes — >= 0.
//	QueueItem.TotalBytes  — > 0.
//	QueueItem.CreatedAt   — RFC 3339 timestamp.
//
// Load does not re-validate individual item fields; it trusts the saved data
// (data-model.md "Load does not re-validate").
type QueueState struct {
	Version int         `json:"version"`
	Items   []QueueItem `json:"items"`
}

// Save persists the given items to path as UTF-8 JSON using a crash-safe
// write-to-temp + atomic rename (FR-008). It creates the target directory if
// needed. A failed write is returned to the caller but never leaves a partially
// written target file: the live file is either the previous good content or the
// new content, never a partial write.
func Save(path string, items []QueueItem, version int) error {
	// A nil slice would marshal to null; use an empty slice so an empty queue
	// writes {"version":N,"items":[]}, not null (Story 3).
	if items == nil {
		items = []QueueItem{}
	}

	data, err := json.Marshal(QueueState{Version: version, Items: items})
	if err != nil {
		return fmt.Errorf("queue: marshal: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("queue: mkdir: %w", err)
	}

	// Write to a temp file in the SAME directory so the rename is atomic
	// (same filesystem). The live target is only replaced by a successful
	// rename, so an interrupted write cannot corrupt it.
	tmp, err := os.CreateTemp(dir, ".queue-*.tmp")
	if err != nil {
		return fmt.Errorf("queue: create temp: %w", err)
	}
	tmpName := tmp.Name()
	// Remove the temp on any early return; a no-op after a successful rename.
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("queue: write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("queue: sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("queue: close temp: %w", err)
	}

	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("queue: rename: %w", err)
	}
	return nil
}

// Load reads and deserializes the queue file at path. It returns an empty
// queue (nil slice, nil error) when the file is missing, empty, or corrupted
// (FR-011), and discards the file (empty queue, no error) when the stored
// version does not match FormatVersion (FR-011, no migration). On a successful
// load, any item whose status is Downloading is remapped to Paused because the
// P2P connection cannot survive a restart (FR-006); Paused, Finished, and
// Failed statuses are preserved with their progress (FR-007).
func Load(path string) ([]QueueItem, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		// Missing or unreadable -> empty queue, never a crash (FR-011).
		return nil, nil
	}
	if len(data) == 0 {
		return nil, nil
	}

	var state QueueState
	if err := json.Unmarshal(data, &state); err != nil {
		// Corrupted -> empty queue, never a crash (FR-011).
		return nil, nil
	}
	if state.Version != FormatVersion {
		// Version mismatch -> discard, no migration (FR-011).
		return nil, nil
	}

	items := state.Items
	for i := range items {
		if items[i].Status == StatusDownloading {
			items[i].Status = StatusPaused // connection lost on restart (FR-006)
		}
	}
	return items, nil
}
