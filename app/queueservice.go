// Package app is the Wails service layer that adapts the pure domain
// (internal/domain/queue, internal/torrent) to the frontend via generated
// bindings and registered events. This is the only package that imports
// Wails platform APIs.
package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"torrento/internal/bittorrent"
	"torrento/internal/domain/download"
	"torrento/internal/domain/queue"
	"torrento/internal/domain/settings"
	"torrento/internal/domain/torrentmeta"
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
// frontend. It wraps the pure domain queue, the torrent metadata store, the
// settings store, and the download manager, and emits progress events.
type QueueService struct {
	queue       *queue.DownloadQueue
	metaStore   *torrentmeta.Store
	settings    *settings.Store
	manager     *download.Manager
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
	q := queue.NewDownloadQueue()
	metaStore := torrentmeta.NewStore("")
	settingsStore := settings.NewStore("")
	// Resolve the on-disk paths per data-model.md / contracts/metadata-file-format.md:
	// os.UserConfigDir + "torrento/queue.json", "torrento/metadata.json", and
	// "torrento/settings.json". On resolution failure, persistence is disabled
	// (empty path) rather than crashing startup.
	if cfgDir, cfgErr := os.UserConfigDir(); cfgErr == nil {
		q.SetPath(filepath.Join(cfgDir, "torrento", "queue.json"))
		metaStore = torrentmeta.NewStore(filepath.Join(cfgDir, "torrento", "metadata.json"))
		settingsStore = settings.NewStore(filepath.Join(cfgDir, "torrento", "settings.json"))
	}

	s := &QueueService{
		queue:       q,
		metaStore:   metaStore,
		settings:    settingsStore,
		downloadDir: filepath.Join(home, "Downloads"),
	}

	// Build the download engine and the concurrency scheduler. The manager owns
	// the global cap (from settings), the waiting queue, and the active set, and
	// drives the queue's state machine through the QueueService sink.
	announcer := bittorrent.NewTrackerClient(nil, bittorrent.NewAnnouncer())
	client := bittorrent.NewClient(announcer, 0)
	s.manager = download.NewManager(settingsStore.GetMaxActiveDownloads(), client, s.metaFor, s)

	return s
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

// Load restores the persisted queue from disk before the window opens (FR-004).
// A missing or corrupted file yields an empty queue rather than an error.
func (s *QueueService) Load() error {
	return s.queue.Load()
}

// Save persists the current queue to disk (FR-003).
func (s *QueueService) Save() error {
	return s.queue.Save()
}

// saveQuietly persists the queue, logging any error instead of propagating it,
// so a failed save never crashes the app (contracts/queue-file-format.md).
func (s *QueueService) saveQuietly() {
	if err := s.queue.Save(); err != nil {
		log.Printf("torrento: could not save queue: %v", err)
	}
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

	// Parse the .torrent file. A v2/hybrid torrent is out of scope (FR-011); any
	// other parse failure is an unreadable/invalid file (FR-008).
	parsed, err := torrent.ParseTorrent(path)
	if err != nil {
		if errors.Is(err, torrent.ErrUnsupportedVersion) {
			return nil, &queue.AddError{
				Code:    "unsupported version",
				Message: "This torrent uses a version that is not supported yet.",
			}
		}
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

	// Persist the captured metadata keyed by info hash (FR-005). A failed parse
	// never reaches here, so no partial metadata is stored (FR-008).
	s.saveMetaQuietly(parsed)

	// Log the captured metadata for visibility.
	s.logMetadata(parsed)

	// Auto-launch the download (FR-001): the manager starts the torrent if a slot
	// is free, or enqueues it; a no-source torrent stays Queued (FR-009).
	s.manager.Launch(item.ID)

	// Emit update for the newly added item.
	s.emitUpdate(item)
	s.saveQuietly()
	return item, nil
}

// logMetadata writes a concise summary of a torrent's parsed metadata to the log
// when it is added. The raw piece hashes are omitted (they can be large); their
// count is logged instead.
func (s *QueueService) logMetadata(pt *torrent.ParsedTorrent) {
	log.Printf("torrento: added torrent %q (infoHash %s)", pt.Name, pt.InfoHash)
	log.Printf("  pieceLength=%d pieces=%d totalBytes=%d singleFile=%t",
		pt.PieceLength, pt.PieceCount(), pt.TotalBytes, pt.SingleFile)
	if !pt.SingleFile {
		log.Printf("  files: %d", len(pt.Files))
	}
	for _, t := range pt.Trackers {
		log.Printf("  tracker[tier %d]: %s", t.Tier, t.URL)
	}
	for _, seed := range pt.WebSeeds {
		log.Printf("  web-seed: %s", seed)
	}
	if pt.Comment != "" || pt.CreatedBy != "" || pt.CreationDate != 0 || pt.Private {
		log.Printf("  comment=%q createdBy=%q creationDate=%d private=%t",
			pt.Comment, pt.CreatedBy, pt.CreationDate, pt.Private)
	}
}

// saveMetaQuietly persists torrent metadata, logging any error instead of
// propagating it so a failed save never crashes the app.
func (s *QueueService) saveMetaQuietly(pt *torrent.ParsedTorrent) {
	if err := s.metaStore.Save(pt); err != nil {
		log.Printf("torrento: could not save torrent metadata: %v", err)
	}
}

// infoHashFor returns the info hash of the queue item with the given ID, or "".
func (s *QueueService) infoHashFor(id string) string {
	for _, item := range s.queue.List() {
		if item.ID == id {
			return item.InfoHash
		}
	}
	return ""
}

// Pause pauses a downloading item (FR-013): it stops the active download and
// frees its slot, retaining progress on disk for a later resume.
func (s *QueueService) Pause(id string) error {
	if err := s.queue.Pause(id); err != nil {
		return err
	}
	// Stop the engine goroutine and free its slot so the others continue.
	s.manager.Stop(id)
	s.emitStatus(id, queue.StatusPaused)
	s.saveQuietly()
	return nil
}

// Resume resumes a paused item (FR-013/FR-021): it re-launches the download, and
// the engine re-checks the ".part" so valid pieces are not re-downloaded.
func (s *QueueService) Resume(id string) error {
	if err := s.queue.Resume(id); err != nil {
		return err
	}
	// Re-launch; the manager re-checks the ".part" and skips valid pieces.
	s.manager.Launch(id)
	s.emitStatus(id, queue.StatusDownloading)
	s.saveQuietly()
	return nil
}

// Retry retries a failed item (FR-014): it re-queues and re-launches it.
func (s *QueueService) Retry(id string) error {
	if err := s.queue.Retry(id); err != nil {
		return err
	}
	// Re-queue then launch the download.
	s.manager.Launch(id)
	s.emitStatus(id, queue.StatusQueued)
	s.saveQuietly()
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
	// Stop any active download first, then capture the info hash before removal
	// so its metadata is deleted too (FR-006).
	s.manager.Stop(id)
	infoHash := s.infoHashFor(id)
	if err := s.queue.Remove(id); err != nil {
		return err
	}
	if infoHash != "" {
		if err := s.metaStore.Remove(infoHash); err != nil {
			log.Printf("torrento: could not remove torrent metadata: %v", err)
		}
	}
	s.emitRemoved([]string{id})
	s.saveQuietly()
	return nil
}

// RemoveBatch removes multiple items from the queue in one call and emits a
// queue:removed event with the list of removed IDs.
func (s *QueueService) RemoveBatch(ids []string) int {
	// Capture the info hashes of the items being removed (FR-006).
	items := s.queue.List()
	infoHashes := make([]string, 0, len(ids))
	for _, id := range ids {
		for _, item := range items {
			if item.ID == id {
				infoHashes = append(infoHashes, item.InfoHash)
				break
			}
		}
	}
	// Stop each affected download and free its slot so the others continue.
	for _, id := range ids {
		s.manager.Stop(id)
	}
	removed := s.queue.RemoveBatch(ids)
	if removed > 0 {
		for _, h := range infoHashes {
			if h != "" {
				if err := s.metaStore.Remove(h); err != nil {
					log.Printf("torrento: could not remove torrent metadata: %v", err)
				}
			}
		}
		s.emitRemoved(ids)
		s.saveQuietly()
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

// --- download.Sink implementation -------------------------------------------
//
// The QueueService is the Sink the DownloadManager drives. Each callback maps a
// download-lifecycle event onto the existing queue state machine and an event,
// and is tolerant of double transitions (e.g. a resume that is already
// Downloading), so a paused/removed/finished item never blocks a download.

// Started marks a torrent as downloading (Queued → Downloading, FR-001/FR-002).
func (s *QueueService) Started(id string) {
	if err := s.queue.StartDownload(id); err != nil {
		// Already downloading (e.g. a resume); leave the status as-is.
		return
	}
	s.emitStatus(id, queue.StatusDownloading)
	s.saveQuietly()
}

// Progress reports a torrent's progress, converting the 0–100 percent to bytes
// for the queue and emitting a live update (FR-003/FR-002).
func (s *QueueService) Progress(id string, percent int) {
	bytes := s.progressBytes(id, percent)
	if err := s.queue.UpdateProgress(id, bytes); err != nil {
		// The item may have been paused or removed; skip.
		return
	}
	s.emitStatus(id, queue.StatusDownloading)
	s.saveQuietly()
}

// Finished emits the final status for a completed torrent (FR-002/FR-020). The
// queue auto-finishes at 100% via UpdateProgress, so this emits the result.
func (s *QueueService) Finished(id string) {
	s.emitStatus(id, queue.StatusFinished)
	s.saveQuietly()
}

// Failed marks a torrent failed with a human-readable reason (FR-010/FR-017).
func (s *QueueService) Failed(id string, reason string) {
	log.Printf("torrento: download %s failed: %s", id, reason)
	if err := s.queue.SetFailed(id); err != nil {
		// The item may have been paused or removed; skip.
		return
	}
	s.emitStatus(id, queue.StatusFailed)
	s.saveQuietly()
}

// NoSource indicates a torrent could not be launched for lack of a tracker or web
// seed (FR-009): it is left Queued, a clear non-downloading state (D6).
func (s *QueueService) NoSource(id string) {
	log.Printf("torrento: torrent %s has no tracker or web seed; leaving it Queued", id)
}

// progressBytes converts a 0–100 percent for id into a byte count using the
// item's total size.
func (s *QueueService) progressBytes(id string, percent int) int64 {
	if percent <= 0 {
		return 0
	}
	for _, item := range s.queue.List() {
		if item.ID == id {
			return int64(percent) * item.TotalBytes / 100
		}
	}
	return 0
}

// metaFor resolves a queue item's torrent metadata and target download folder,
// satisfying download.Meta. It reads the metadata from the store (FR-014).
func (s *QueueService) metaFor(id string) (*torrent.ParsedTorrent, string, error) {
	infoHash := s.infoHashFor(id)
	if infoHash == "" {
		return nil, "", fmt.Errorf("no metadata for item %s", id)
	}
	pt, ok := s.metaStore.Get(infoHash)
	if !ok {
		return nil, "", fmt.Errorf("metadata not found for item %s", id)
	}
	return pt, s.downloadDir, nil
}

// --- Cap bindings (FR-008) --------------------------------------------------

// GetMaxActiveDownloads returns the current global cap on simultaneous downloads.
func (s *QueueService) GetMaxActiveDownloads() int {
	return s.settings.GetMaxActiveDownloads()
}

// SetMaxActiveDownloads raises or lowers the cap at runtime, persists it, and
// tells the manager to promote or stop to match. It rejects values < 1 (FR-008).
func (s *QueueService) SetMaxActiveDownloads(n int) error {
	if err := s.settings.SetMaxActiveDownloads(n); err != nil {
		return err
	}
	s.manager.SetCap(n)
	return nil
}

// Close stops all active downloads. It is called on graceful shutdown.
func (s *QueueService) Close() {
	s.manager.Close()
}
