// Package app is the Wails service layer that adapts the pure domain
// (internal/domain/queue, internal/torrent) to the frontend via generated
// bindings and registered events. This is the only package that imports
// Wails platform APIs.
package app

import (
	"os"
	"path/filepath"

	"torrento/internal/domain/queue"
	"torrento/internal/torrent"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// QueueUpdate is the payload emitted on the "queue:update" event whenever
// an item's status or progress changes.
type QueueUpdate struct {
	ID              string `json:"id"`
	Status          string `json:"status"`
	ProgressPercent int    `json:"progressPercent"`
}

// QueueService is the Wails service that exposes the download queue to the
// frontend. It wraps the pure domain queue and emits progress events.
type QueueService struct {
	queue       *queue.DownloadQueue
	downloadDir string
	eventMgr    *application.EventManager
	dialogMgr   *application.DialogManager
}

// NewQueueService creates a QueueService with an in-session queue.
// The event and dialog managers are set after the application is created
// via SetWailsManagers, since the application owns them.
func NewQueueService() *QueueService {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return &QueueService{
		queue:       queue.NewDownloadQueue(),
		downloadDir: filepath.Join(home, "Downloads"),
	}
}

// SetWailsManagers injects the event and dialog managers from the Wails
// application. Called from main after app creation, before Run.
func (s *QueueService) SetWailsManagers(eventMgr *application.EventManager, dialogMgr *application.DialogManager) {
	s.eventMgr = eventMgr
	s.dialogMgr = dialogMgr
}

// List returns all items in the queue.
func (s *QueueService) List() []queue.QueueItem {
	items := s.queue.List()
	result := make([]queue.QueueItem, len(items))
	copy(result, items)
	return result
}

// AddTorrent opens a native file picker, parses the selected .torrent,
// and adds it to the queue. Returns the new QueueItem or a structured error.
func (s *QueueService) AddTorrent() (*queue.QueueItem, error) {
	// Open native file dialog.
	dialog := s.dialogMgr.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:   "Select a .torrent file",
		Filters: []application.FileFilter{{DisplayName: "Torrent files", Pattern: "*.torrent"}},
	})

	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		return nil, err
	}
	// User cancelled: no-op (FR-007).
	if path == "" {
		return nil, nil
	}

	// Parse the .torrent file.
	parsed, err := torrent.ParseTorrent(path)
	if err != nil {
		return nil, &queue.AddError{
			Code:    "unreadable",
			Message: "The selected file could not be read as a valid torrent.",
		}
	}

	// Add to queue (dedup by infoHash).
	item, err := s.queue.AddTorrent(parsed.InfoHash, parsed.Name, path, parsed.TotalBytes)
	if err != nil {
		return nil, err
	}

	// Emit update for the newly added item.
	s.emitUpdate(item)
	return item, nil
}

// Pause pauses a downloading item (FR-013).
func (s *QueueService) Pause(id string) error {
	if err := s.queue.Pause(id); err != nil {
		return err
	}
	s.emitStatus(id, queue.StatusPaused)
	return nil
}

// Resume resumes a paused item (FR-013).
func (s *QueueService) Resume(id string) error {
	if err := s.queue.Resume(id); err != nil {
		return err
	}
	s.emitStatus(id, queue.StatusDownloading)
	return nil
}

// Retry retries a failed item (FR-014).
func (s *QueueService) Retry(id string) error {
	if err := s.queue.Retry(id); err != nil {
		return err
	}
	s.emitStatus(id, queue.StatusQueued)
	return nil
}

// SetDownloadFolder sets the folder where completed files are saved (FR-015).
func (s *QueueService) SetDownloadFolder(path string) error {
	s.downloadDir = path
	return nil
}

// GetDownloadFolder returns the current download folder path.
func (s *QueueService) GetDownloadFolder() string {
	return s.downloadDir
}

// ChooseDownloadFolder opens a native folder picker and sets the download dir (FR-015).
func (s *QueueService) ChooseDownloadFolder() (string, error) {
	dialog := s.dialogMgr.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:                "Choose download folder",
		CanChooseDirectories: true,
	})
	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if path != "" {
		s.downloadDir = path
	}
	return s.downloadDir, nil
}

// QueueRemoved is the payload emitted on the "queue:removed" event when one or
// more items are removed from the queue.
type QueueRemoved struct {
	IDs []string `json:"ids"`
}

// Remove deletes a single item from the queue and emits a queue:removed event.
// The service layer is responsible for stopping any active download before
// removal (FR-009); the domain layer just removes the item.
func (s *QueueService) Remove(id string) error {
	if err := s.queue.Remove(id); err != nil {
		return err
	}
	s.emitRemoved([]string{id})
	return nil
}

// RemoveBatch removes multiple items from the queue in one call and emits a
// queue:removed event with the list of removed IDs.
func (s *QueueService) RemoveBatch(ids []string) int {
	removed := s.queue.RemoveBatch(ids)
	if removed > 0 {
		s.emitRemoved(ids)
	}
	return removed
}

// emitUpdate emits a queue:update event for the given item.
func (s *QueueService) emitUpdate(item *queue.QueueItem) {
	if s.eventMgr == nil {
		return
	}
	update := QueueUpdate{
		ID:              item.ID,
		Status:          string(item.Status),
		ProgressPercent: item.ProgressPercent(),
	}
	s.eventMgr.Emit("queue:update", update)
}

// emitStatus emits a queue:update event for the given item id with the given status.
func (s *QueueService) emitStatus(id string, status queue.Status) {
	items := s.queue.List()
	for i := range items {
		if items[i].ID == id {
			item := items[i]
			s.emitUpdate(&item)
			return
		}
	}
}

// emitRemoved emits a queue:removed event with the given IDs.
func (s *QueueService) emitRemoved(ids []string) {
	if s.eventMgr == nil {
		return
	}
	s.eventMgr.Emit("queue:removed", QueueRemoved{IDs: ids})
}
