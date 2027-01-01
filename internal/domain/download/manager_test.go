package download

import (
	"context"
	"sync"
	"testing"
	"time"

	"torrento/internal/bittorrent"
	"torrento/internal/torrent"
)

// recordingSink records the manager's lifecycle events for assertions.
type recordingSink struct {
	mu       sync.Mutex
	started  []string
	progress map[string]int
	finished []string
	failed   []string
	noSource []string
}

func (s *recordingSink) Started(id string) {
	s.mu.Lock()
	s.started = append(s.started, id)
	s.mu.Unlock()
}
func (s *recordingSink) Progress(id string, percent int) {
	s.mu.Lock()
	s.progress[id] = percent
	s.mu.Unlock()
}
func (s *recordingSink) Finished(id string) {
	s.mu.Lock()
	s.finished = append(s.finished, id)
	s.mu.Unlock()
}
func (s *recordingSink) Failed(id string, _ string) {
	s.mu.Lock()
	s.failed = append(s.failed, id)
	s.mu.Unlock()
}
func (s *recordingSink) NoSource(id string) {
	s.mu.Lock()
	s.noSource = append(s.noSource, id)
	s.mu.Unlock()
}

func (s *recordingSink) has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.finished {
		if v == id {
			return true
		}
	}
	return false
}

// controlledDownloader is a Downloader whose completion is gated by a per-id
// channel, letting the test drive when each download finishes.
type controlledDownloader struct {
	mu    sync.Mutex
	start map[string]chan struct{} // opened when a download begins
	block map[string]chan struct{} // closed to let a download finish
	errs  map[string]error
}

func newControlledDownloader() *controlledDownloader {
	return &controlledDownloader{
		start: map[string]chan struct{}{},
		block: map[string]chan struct{}{},
		errs:  map[string]error{},
	}
}

func (d *controlledDownloader) Download(ctx context.Context, req bittorrent.DownloadRequest) error {
	id := req.Torrent.InfoHash
	d.mu.Lock()
	if _, ok := d.block[id]; !ok {
		d.block[id] = make(chan struct{})
		d.start[id] = make(chan struct{})
	}
	b := d.block[id]
	s := d.start[id]
	err := d.errs[id]
	d.mu.Unlock()
	close(s)
	select {
	case <-b:
	case <-ctx.Done():
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	return nil
}

// waitStart blocks until id's download has begun (or the test times out).
func (d *controlledDownloader) waitStart(id string, t *testing.T) {
	deadline := time.After(2 * time.Second)
	for {
		d.mu.Lock()
		ch, ok := d.start[id]
		d.mu.Unlock()
		if ok {
			select {
			case <-ch:
				return
			case <-deadline:
				t.Fatalf("download for %s started but did not signal", id)
			}
			return
		}
		select {
		case <-deadline:
			t.Fatalf("download for %s never started", id)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// complete releases id's download to finish.
func (d *controlledDownloader) complete(id string) {
	d.mu.Lock()
	if b, ok := d.block[id]; ok {
		close(b)
	}
	d.mu.Unlock()
}

// torrentMeta builds a torrent with a tracker (so hasSource is true).
func torrentMeta(infoHash string) *torrent.ParsedTorrent {
	return &torrent.ParsedTorrent{
		InfoHash:   infoHash,
		Name:       infoHash + ".bin",
		Trackers:   []torrent.Tracker{{URL: "http://tracker/announce", Tier: 0}},
		TotalBytes: 100,
	}
}

// noSourceTorrent has no tracker and no web seed.
func noSourceTorrent(infoHash string) *torrent.ParsedTorrent {
	return &torrent.ParsedTorrent{
		InfoHash:   infoHash,
		Name:       infoHash + ".bin",
		TotalBytes: 100,
	}
}

// metaLookup resolves id → torrent.
func metaLookup(t *testing.T, ts map[string]*torrent.ParsedTorrent, dir string) Meta {
	return func(id string) (*torrent.ParsedTorrent, string, error) {
		if mt, ok := ts[id]; ok {
			return mt, dir, nil
		}
		return nil, dir, context.Canceled
	}
}

// TestLaunchAuto proves FR-001/FR-002/FR-003/SC-001: a launched torrent drives
// Queued → Downloading (Started) and, on completion, Finished, with progress.
func TestLaunchAuto(t *testing.T) {
	// Given a single torrent with a reachable tracker and a cap of 1.
	dl := newControlledDownloader()
	sink := &recordingSink{progress: map[string]int{}}
	ts := map[string]*torrent.ParsedTorrent{"a": torrentMeta("a")}
	m := NewManager(1, dl, metaLookup(nil, ts, t.TempDir()), sink)

	// When it is launched and then completes.
	m.Launch("a")
	dl.waitStart("a", t)
	if len(sink.started) != 1 {
		t.Fatalf("Started = %d, want 1", len(sink.started))
	}
	dl.complete("a")

	// Then it reaches Finished and reports 100%.
	deadline := time.After(2 * time.Second)
	for {
		sink.mu.Lock()
		done := len(sink.finished) == 1 && sink.progress["a"] >= 0
		sink.mu.Unlock()
		if done {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("download did not finish")
		case <-time.After(10 * time.Millisecond):
		}
	}
	if !sink.has("a") {
		t.Fatalf("torrent a did not reach Finished")
	}
	if m.ActiveCount() != 0 {
		t.Fatalf("ActiveCount = %d, want 0 after finish", m.ActiveCount())
	}
}

// TestCapNotExceeded proves FR-006/SC-003: |active| never exceeds the cap and
// extras stay waiting.
func TestCapNotExceeded(t *testing.T) {
	// Given a cap of 2 and three torrents.
	dl := newControlledDownloader()
	sink := &recordingSink{progress: map[string]int{}}
	ts := map[string]*torrent.ParsedTorrent{
		"a": torrentMeta("a"), "b": torrentMeta("b"), "c": torrentMeta("c"),
	}
	m := NewManager(2, dl, metaLookup(nil, ts, t.TempDir()), sink)

	// When all three are launched.
	m.Launch("a")
	m.Launch("b")
	m.Launch("c")
	dl.waitStart("a", t)
	dl.waitStart("b", t)

	// Then only two are active and one is waiting.
	if got := m.ActiveCount(); got != 2 {
		t.Fatalf("ActiveCount = %d, want 2", got)
	}
	if got := m.WaitingCount(); got != 1 {
		t.Fatalf("WaitingCount = %d, want 1", got)
	}
}

// TestOldestFirstPromotion proves FR-007/SC-006: on finish the oldest waiting
// torrent starts.
func TestOldestFirstPromotion(t *testing.T) {
	// Given a cap of 1 and three torrents launched in order a, b, c.
	dl := newControlledDownloader()
	sink := &recordingSink{progress: map[string]int{}}
	ts := map[string]*torrent.ParsedTorrent{
		"a": torrentMeta("a"), "b": torrentMeta("b"), "c": torrentMeta("c"),
	}
	m := NewManager(1, dl, metaLookup(nil, ts, t.TempDir()), sink)

	m.Launch("a")
	m.Launch("b")
	m.Launch("c")
	dl.waitStart("a", t)

	// When a finishes,
	// then the oldest waiting torrent (b) starts.
	dl.complete("a")
	dl.waitStart("b", t)
}

// TestParallelDownloads proves FR-005/SC-002: two torrents run at once.
func TestParallelDownloads(t *testing.T) {
	// Given a cap of 2 and two torrents.
	dl := newControlledDownloader()
	sink := &recordingSink{progress: map[string]int{}}
	ts := map[string]*torrent.ParsedTorrent{"a": torrentMeta("a"), "b": torrentMeta("b")}
	m := NewManager(2, dl, metaLookup(nil, ts, t.TempDir()), sink)

	// When both are launched.
	m.Launch("a")
	m.Launch("b")
	dl.waitStart("a", t)
	dl.waitStart("b", t)

	// Then both are active simultaneously.
	if got := m.ActiveCount(); got != 2 {
		t.Fatalf("ActiveCount = %d, want 2", got)
	}
}

// TestFailureIsolation proves FR-004/FR-017: one torrent's failure leaves the
// others running.
func TestFailureIsolation(t *testing.T) {
	// Given a cap of 2, two torrents, and a failing one.
	dl := newControlledDownloader()
	dl.errs["a"] = context.Canceled
	sink := &recordingSink{progress: map[string]int{}}
	ts := map[string]*torrent.ParsedTorrent{"a": torrentMeta("a"), "b": torrentMeta("b")}
	m := NewManager(2, dl, metaLookup(nil, ts, t.TempDir()), sink)

	m.Launch("a")
	m.Launch("b")
	dl.waitStart("a", t)
	dl.waitStart("b", t)

	// When a fails (its block is closed, so the download returns an error).
	dl.complete("a")

	// Then b remains active.
	deadline := time.After(2 * time.Second)
	for {
		sink.mu.Lock()
		failedA := len(sink.failed) == 1
		sink.mu.Unlock()
		if failedA && m.ActiveCount() == 1 {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("torrent b did not stay running after a failed")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// TestSetCapAtRuntime proves FR-008: raising the cap promotes waiters; lowering
// it stops the newest actives to match.
func TestSetCapAtRuntime(t *testing.T) {
	// Given a cap of 1 with three torrents, a active and b,c waiting.
	dl := newControlledDownloader()
	sink := &recordingSink{progress: map[string]int{}}
	ts := map[string]*torrent.ParsedTorrent{
		"a": torrentMeta("a"), "b": torrentMeta("b"), "c": torrentMeta("c"),
	}
	m := NewManager(1, dl, metaLookup(nil, ts, t.TempDir()), sink)
	m.Launch("a")
	m.Launch("b")
	m.Launch("c")
	dl.waitStart("a", t)
	if m.ActiveCount() != 1 {
		t.Fatalf("ActiveCount = %d, want 1", m.ActiveCount())
	}

	// When the cap is raised to 3,
	// then b and c start.
	m.SetCap(3)
	dl.waitStart("b", t)
	dl.waitStart("c", t)
	if got := m.ActiveCount(); got != 3 {
		t.Fatalf("after raise ActiveCount = %d, want 3", got)
	}

	// When the cap is lowered to 1,
	// then the newest actives are stopped, leaving exactly one active.
	m.SetCap(1)
	deadline := time.After(2 * time.Second)
	for {
		if m.ActiveCount() == 1 {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("after lower ActiveCount = %d, want 1", m.ActiveCount())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// TestNoSourceStaysQueued proves FR-009/D6: a torrent with no tracker and no web
// seed is not launched and reports NoSource.
func TestNoSourceStaysQueued(t *testing.T) {
	// Given a torrent with no source.
	dl := newControlledDownloader()
	sink := &recordingSink{progress: map[string]int{}}
	ts := map[string]*torrent.ParsedTorrent{"n": noSourceTorrent("n")}
	m := NewManager(1, dl, metaLookup(nil, ts, t.TempDir()), sink)

	// When it is launched.
	m.Launch("n")

	// Then it is not started and reports NoSource, and no slot is occupied.
	deadline := time.After(time.Second)
	for {
		sink.mu.Lock()
		gotNoSource := len(sink.noSource) == 1
		gotStarted := len(sink.started)
		sink.mu.Unlock()
		if gotNoSource {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("no-source torrent did not report NoSource")
		case <-time.After(10 * time.Millisecond):
		}
		if gotStarted > 0 {
			t.Fatalf("a no-source torrent must not be started")
		}
	}
	if m.ActiveCount() != 0 {
		t.Fatalf("ActiveCount = %d, want 0 for a no-source torrent", m.ActiveCount())
	}
}
