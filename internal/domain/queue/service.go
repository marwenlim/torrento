package queue

import (
	"fmt"
	"sync"
	"time"
)

// DownloadQueue is an in-session ordered collection of QueueItems.
// Finished, Paused, and Failed items are retained (FR-004).
type DownloadQueue struct {
	mu     sync.Mutex
	items  []QueueItem
	nextID int
	path   string // on-disk persistence path; "" disables persistence
}

// NewDownloadQueue creates an empty queue.
func NewDownloadQueue() *DownloadQueue {
	return &DownloadQueue{
		items:  nil,
		nextID: 1,
	}
}

// SetPath sets the on-disk file used for persistence. It is safe to call before
// the first Save/Load. An empty path disables persistence.
func (q *DownloadQueue) SetPath(path string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.path = path
}

// Save serializes the current queue to its persistence path (FR-001, FR-003).
// It is a no-op when no path is set.
func (q *DownloadQueue) Save() error {
	q.mu.Lock()
	items := make([]QueueItem, len(q.items))
	copy(items, q.items)
	path := q.path
	q.mu.Unlock()
	if path == "" {
		return nil
	}
	return Save(path, items, FormatVersion)
}

// Load deserializes the queue from its persistence path and repopulates the
// in-memory state, recomputing nextID so newly added items do not collide with
// loaded ones (FR-004; data-model.md "nextID Recovery"). It is a no-op when no
// path is set.
func (q *DownloadQueue) Load() error {
	q.mu.Lock()
	path := q.path
	q.mu.Unlock()
	if path == "" {
		return nil
	}
	items, err := Load(path)
	if err != nil {
		return err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items = items
	q.nextID = nextIDFrom(items)
	return nil
}

// nextIDFrom computes the next item-number so new IDs (item-<n>) never collide
// with loaded IDs. Returns 1 when the queue is empty.
func nextIDFrom(items []QueueItem) int {
	next := 1
	for i := range items {
		var n int
		if _, err := fmt.Sscanf(items[i].ID, "item-%d", &n); err == nil {
			if n+1 > next {
				next = n + 1
			}
		}
	}
	return next
}

// AddError represents a structured error from the AddTorrent use case.
type AddError struct {
	// Code is "duplicate", "unreadable", or "unsupported version".
	Code string
	// Message is a user-facing description.
	Message string
}

func (e *AddError) Error() string { return e.Message }

// IsDuplicate reports whether the error is a duplicate infoHash rejection.
func (e *AddError) IsDuplicate() bool { return e.Code == "duplicate" }

// IsUnreadable reports whether the error is an unreadable/invalid file rejection.
func (e *AddError) IsUnreadable() bool { return e.Code == "unreadable" }

// IsUnsupportedVersion reports whether the error is a v2/hybrid version rejection.
func (e *AddError) IsUnsupportedVersion() bool { return e.Code == "unsupported version" }

// List returns a copy of all items in the queue.
func (q *DownloadQueue) List() []QueueItem {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]QueueItem, len(q.items))
	copy(out, q.items)
	return out
}

// AddTorrent adds a new item to the queue. It checks for duplicates by infoHash.
// Returns the newly added item, or an *AddError for duplicate/unreadable cases.
func (q *DownloadQueue) AddTorrent(infoHash, name, sourcePath string, totalBytes int64) (*QueueItem, error) {
	if infoHash == "" || name == "" || totalBytes <= 0 {
		return nil, &AddError{Code: "unreadable", Message: "The selected file could not be read as a valid torrent."}
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	// Duplicate check by infoHash (FR-011).
	for i := range q.items {
		if q.items[i].InfoHash == infoHash {
			return nil, &AddError{Code: "duplicate", Message: "This torrent is already in the queue."}
		}
	}

	item := QueueItem{
		ID:              fmt.Sprintf("item-%d", q.nextID),
		InfoHash:        infoHash,
		Name:            name,
		SourcePath:      sourcePath,
		Status:          StatusQueued,
		DownloadedBytes: 0,
		TotalBytes:      totalBytes,
		CreatedAt:       time.Now(),
	}
	q.nextID++
	q.items = append(q.items, item)
	return &q.items[len(q.items)-1], nil
}

// Pause transitions a Downloading item to Paused, retaining progress (FR-013).
func (q *DownloadQueue) Pause(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	item, found := q.findItem(id)
	if !found {
		return fmt.Errorf("queue: item %q not found", id)
	}
	if item.Status != StatusDownloading {
		return fmt.Errorf("queue: cannot pause item in %s state", item.Status)
	}
	item.Status = StatusPaused
	return nil
}

// Resume transitions a Paused item back to Downloading (FR-013).
func (q *DownloadQueue) Resume(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	item, found := q.findItem(id)
	if !found {
		return fmt.Errorf("queue: item %q not found", id)
	}
	if item.Status != StatusPaused {
		return fmt.Errorf("queue: cannot resume item in %s state", item.Status)
	}
	item.Status = StatusDownloading
	return nil
}

// Retry transitions a Failed item to Queued (FR-014).
func (q *DownloadQueue) Retry(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	item, found := q.findItem(id)
	if !found {
		return fmt.Errorf("queue: item %q not found", id)
	}
	if item.Status != StatusFailed {
		return fmt.Errorf("queue: cannot retry item in %s state", item.Status)
	}
	item.Status = StatusQueued
	return nil
}

// UpdateProgress sets the downloaded bytes for an item. If it reaches 100%,
// the status transitions to Finished (FR-004).
func (q *DownloadQueue) UpdateProgress(id string, downloadedBytes int64) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	item, found := q.findItem(id)
	if !found {
		return fmt.Errorf("queue: item %q not found", id)
	}
	if item.Status != StatusDownloading {
		return fmt.Errorf("queue: cannot update progress for item in %s state", item.Status)
	}
	item.DownloadedBytes = downloadedBytes
	if item.DownloadedBytes >= item.TotalBytes {
		item.DownloadedBytes = item.TotalBytes
		item.Status = StatusFinished
	}
	return nil
}

// SetFailed transitions a Downloading item to Failed, retaining progress.
func (q *DownloadQueue) SetFailed(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	item, found := q.findItem(id)
	if !found {
		return fmt.Errorf("queue: item %q not found", id)
	}
	if item.Status != StatusDownloading {
		return fmt.Errorf("queue: cannot fail item in %s state", item.Status)
	}
	item.Status = StatusFailed
	return nil
}

// StartDownload transitions a Queued item to Downloading.
func (q *DownloadQueue) StartDownload(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	item, found := q.findItem(id)
	if !found {
		return fmt.Errorf("queue: item %q not found", id)
	}
	if item.Status != StatusQueued {
		return fmt.Errorf("queue: cannot start download for item in %s state", item.Status)
	}
	item.Status = StatusDownloading
	return nil
}

// Remove deletes a single item from the queue by ID. It returns an error if the
// ID is not found. Any active download for the item is the caller's
// responsibility to stop (FR-009, handled by the service layer).
func (q *DownloadQueue) Remove(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	idx := -1
	for i := range q.items {
		if q.items[i].ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("queue: item %q not found", id)
	}
	q.items = append(q.items[:idx], q.items[idx+1:]...)
	return nil
}

// RemoveBatch removes multiple items from the queue in a single lock
// acquisition. IDs not found are silently skipped. Returns the count of items
// actually removed.
func (q *DownloadQueue) RemoveBatch(ids []string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	removeSet := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		removeSet[id] = struct{}{}
	}
	kept := make([]QueueItem, 0, len(q.items))
	removed := 0
	for _, item := range q.items {
		if _, ok := removeSet[item.ID]; ok {
			removed++
			continue
		}
		kept = append(kept, item)
	}
	q.items = kept
	return removed
}

// findItem returns a pointer to the item in the slice (not a copy).
func (q *DownloadQueue) findItem(id string) (*QueueItem, bool) {
	for i := range q.items {
		if q.items[i].ID == id {
			return &q.items[i], true
		}
	}
	return nil, false
}
