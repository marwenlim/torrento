package queue

import "time"

// Status represents the lifecycle state of a queue item.
// Exactly five values (FR-003).
type Status string

const (
	StatusQueued      Status = "Queued"
	StatusDownloading Status = "Downloading"
	StatusPaused      Status = "Paused"
	StatusFailed      Status = "Failed"
	StatusFinished    Status = "Finished"
)

// QueueItem is a single torrent in the download queue.
// It is an in-session entity with no cross-restart persistence.
type QueueItem struct {
	// ID is the stable handle used for pause/resume/retry/event targeting.
	ID string

	// InfoHash is the 16-byte SHA-1 content fingerprint (32 hex chars).
	// Non-empty; used as the duplicate-detection key (FR-011).
	InfoHash string

	// Name is the file name shown in the row (FR-002). Non-empty.
	Name string

	// SourcePath is the path to the selected .torrent file.
	SourcePath string

	// Status is the current lifecycle state.
	Status Status

	// DownloadedBytes is the number of bytes received so far (≥ 0).
	DownloadedBytes int64

	// TotalBytes is the total size of the download (> 0).
	TotalBytes int64

	// CreatedAt is when the item entered the queue.
	CreatedAt time.Time
}

// ProgressPercent derives the download progress as a 0–100 integer
// (floor of downloadedBytes / totalBytes * 100, clamped).
func (i QueueItem) ProgressPercent() int {
	if i.TotalBytes <= 0 {
		return 0
	}
	p := int((i.DownloadedBytes * 100) / i.TotalBytes)
	if p > 100 {
		p = 100
	}
	if p < 0 {
		p = 0
	}
	return p
}
