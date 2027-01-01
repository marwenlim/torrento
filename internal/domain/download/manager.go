// Package download owns the concurrency policy for the download engine: a
// configurable global cap on simultaneously active downloads, an ordered waiting
// queue, and the set of active downloads, launching and stopping torrents
// independently and promoting the oldest waiting torrent as each slot frees
// (research D2; data-model.md DownloadManager).
package download

import (
	"context"
	"sync"

	"torrento/internal/bittorrent"
	"torrento/internal/torrent"
)

// DefaultMaxActiveDownloads is the cap on simultaneously active downloads. It is
// the provisional literal the skeleton uses; the canonical home is the settings
// store (settings.DefaultMaxActiveDownloads), wired in by the app.
const DefaultMaxActiveDownloads = 5

// Sink receives the manager's lifecycle events so it can drive the queue's state
// machine and emit events. The manager never mutates queue state directly
// (data-model.md relationships).
type Sink interface {
	// Started marks a torrent as downloading.
	Started(id string)
	// Progress reports a torrent's 0–100 progress.
	Progress(id string, percent int)
	// Finished marks a torrent complete.
	Finished(id string)
	// Failed marks a torrent failed with a human-readable reason.
	Failed(id string, reason string)
	// NoSource indicates a torrent that could not be launched for lack of a
	// tracker or web seed (FR-009).
	NoSource(id string)
}

// Meta resolves a queue item's torrent metadata and target download folder.
// It is provided by the app layer, which owns the queue and metadata store.
type Meta func(id string) (*torrent.ParsedTorrent, string, error)

// active is a running download for one torrent.
type active struct {
	id     string
	ctx    context.Context
	cancel context.CancelFunc
}

// Manager is the concurrency scheduler over the per-torrent engine.
type Manager struct {
	mu      sync.Mutex
	cap     int
	waiting []string // queued torrent IDs, oldest first (launch order)
	active  map[string]*active
	order   []string // active start order, for newest-first stop on cap lowering

	down bittorrent.Downloader
	meta Meta
	sink Sink
}

// NewManager creates a Manager with the given cap, downloader, metadata lookup,
// and event sink.
func NewManager(cap int, down bittorrent.Downloader, meta Meta, sink Sink) *Manager {
	if cap < 1 {
		cap = DefaultMaxActiveDownloads
	}
	return &Manager{
		cap:    cap,
		active: map[string]*active{},
		down:   down,
		meta:   meta,
		sink:   sink,
	}
}

// Cap returns the current cap.
func (m *Manager) Cap() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cap
}

// ActiveCount returns the number of running downloads.
func (m *Manager) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.active)
}

// WaitingCount returns the number of queued-but-not-running torrents.
func (m *Manager) WaitingCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.waiting)
}

// Launch starts a torrent's download if a slot is free; otherwise it is enqueued
// in the waiting list (FR-005/FR-006). Launching the same ID twice is a no-op.
func (m *Manager) Launch(id string) {
	m.mu.Lock()
	if _, ok := m.active[id]; ok {
		m.mu.Unlock()
		return
	}
	if m.isWaitingLocked(id) {
		m.mu.Unlock()
		return
	}
	if len(m.active) >= m.cap {
		m.waiting = append(m.waiting, id)
		m.mu.Unlock()
		return
	}
	// Occupy the slot before running so a concurrent Launch cannot over-commit.
	ctx, cancel := context.WithCancel(context.Background())
	m.active[id] = &active{id: id, ctx: ctx, cancel: cancel}
	m.order = append(m.order, id)
	m.mu.Unlock()

	m.run(id)
}

// Stop cancels the torrent's download, frees its slot, and promotes the next
// waiting torrent (FR-011).
func (m *Manager) Stop(id string) {
	m.mu.Lock()
	a, ok := m.active[id]
	if ok {
		a.cancel()
		delete(m.active, id)
		m.removeOrderLocked(id)
	}
	m.removeWaitingLocked(id)
	m.mu.Unlock()
	m.startWaitingIfSlot()
}

// Promote starts the next waiting torrent while a slot is free (FR-007).
func (m *Manager) Promote() {
	m.startWaitingIfSlot()
}

// SetCap adjusts the cap at runtime, promoting to fill new slots or stopping the
// newest actives to match a lowered cap (FR-008).
func (m *Manager) SetCap(n int) {
	if n < 1 {
		return
	}
	m.mu.Lock()
	old := m.cap
	if n == old {
		m.mu.Unlock()
		return
	}
	if n < len(m.active) {
		// Stop the newest actives until |active| == n.
		toStop := len(m.order) - n
		for i := 0; i < toStop; i++ {
			id := m.order[len(m.order)-1-i]
			if a, ok := m.active[id]; ok {
				a.cancel()
				delete(m.active, id)
			}
			m.removeWaitingLocked(id)
		}
		m.order = m.order[:n]
	}
	m.cap = n
	raised := n > old
	m.mu.Unlock()

	if raised {
		m.startWaitingIfSlot()
	}
}

// Close stops all active downloads.
func (m *Manager) Close() {
	m.mu.Lock()
	for _, a := range m.active {
		a.cancel()
	}
	m.active = map[string]*active{}
	m.order = nil
	m.waiting = nil
	m.mu.Unlock()
}

// startWaitingIfSlot starts waiting torrents until the cap is reached.
func (m *Manager) startWaitingIfSlot() {
	for {
		m.mu.Lock()
		if len(m.waiting) == 0 || len(m.active) >= m.cap {
			m.mu.Unlock()
			return
		}
		id := m.waiting[0]
		m.waiting = m.waiting[1:]
		// Skip IDs already running or no longer queued.
		if _, ok := m.active[id]; ok {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		m.active[id] = &active{id: id, ctx: ctx, cancel: cancel}
		m.order = append(m.order, id)
		m.mu.Unlock()

		m.run(id)
	}
}

// isWaitingLocked reports whether id is in the waiting list.
func (m *Manager) isWaitingLocked(id string) bool {
	for _, w := range m.waiting {
		if w == id {
			return true
		}
	}
	return false
}

// removeWaitingLocked drops id from the waiting list.
func (m *Manager) removeWaitingLocked(id string) {
	for i, w := range m.waiting {
		if w == id {
			m.waiting = append(m.waiting[:i], m.waiting[i+1:]...)
			return
		}
	}
}

// removeOrderLocked drops id from the active order.
func (m *Manager) removeOrderLocked(id string) {
	for i, w := range m.order {
		if w == id {
			m.order = append(m.order[:i], m.order[i+1:]...)
			return
		}
	}
}

// run resolves the torrent metadata and launches the engine goroutine for it.
func (m *Manager) run(id string) {
	meta, target, err := m.meta(id)
	if err != nil || meta == nil {
		m.fail(id, "cannot read torrent metadata")
		return
	}
	if !hasSource(meta) {
		m.sink.NoSource(id)
		m.free(id)
		return
	}
	a := m.snapshotActive(id)
	go m.download(id, meta, target, a.ctx)
}

// download runs the engine for one torrent and reports its outcome.
func (m *Manager) download(id string, meta *torrent.ParsedTorrent, target string, ctx context.Context) {
	req := bittorrent.DownloadRequest{
		Torrent:   meta,
		TargetDir: target,
		OnProgress: func(percent int) {
			m.sink.Progress(id, percent)
		},
	}
	m.sink.Started(id)
	if err := m.down.Download(ctx, req); err != nil {
		m.fail(id, err.Error())
		return
	}
	m.sink.Finished(id)
	m.free(id)
}

// fail marks a torrent failed and frees its slot.
func (m *Manager) fail(id, reason string) {
	m.sink.Failed(id, reason)
	m.free(id)
}

// free releases a slot for id and promotes the next waiting torrent.
func (m *Manager) free(id string) {
	m.mu.Lock()
	if a, ok := m.active[id]; ok {
		a.cancel()
		delete(m.active, id)
		m.removeOrderLocked(id)
	}
	m.removeWaitingLocked(id)
	m.mu.Unlock()
	m.startWaitingIfSlot()
}

// snapshotActive returns the active entry for id, or nil.
func (m *Manager) snapshotActive(id string) *active {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active[id]
}

// hasSource reports whether a torrent has a tracker or web seed to reach
// (FR-009: neither ⇒ not launched).
func hasSource(t *torrent.ParsedTorrent) bool {
	return len(t.Trackers) > 0 || len(t.WebSeeds) > 0
}
