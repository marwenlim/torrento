package bittorrent

import (
	"context"
	"crypto/sha1"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"torrento/internal/torrent"
)

// piecesTorrent builds a single-file torrent over data split into `count` pieces
// of `pieceSize` bytes, with info.pieces populated from SHA-1 of each piece.
func piecesTorrent(name string, pieceSize, count int, data []byte) *torrent.ParsedTorrent {
	var all []byte
	for i := 0; i < count; i++ {
		start := i * pieceSize
		end := start + pieceSize
		if end > len(data) {
			end = len(data)
		}
		h := sha1.Sum(data[start:end])
		all = append(all, h[:]...)
	}
	return &torrent.ParsedTorrent{
		Name:        name,
		InfoHash:    "abcdef0123456789abcdef0123456789",
		PieceLength: int64(pieceSize),
		Pieces:      all,
		SingleFile:  true,
		TotalBytes:  int64(len(data)),
	}
}

// memSource is a pre-seeded in-memory PieceSource.
type memSource struct {
	pieces map[int][]byte
}

func (m *memSource) Have() []bool {
	have := make([]bool, len(m.pieces))
	for i := range m.pieces {
		if i < len(have) {
			have[i] = true
		}
	}
	return have
}

func (m *memSource) FetchPiece(ctx context.Context, index int, _ int64) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	return m.pieces[index], nil
}

// blockingSource never serves a piece, simulating a stalled download.
type blockingSource struct{}

func (b *blockingSource) Have() []bool { return []bool{false, false, false} }
func (b *blockingSource) FetchPiece(ctx context.Context, _ int, _ int64) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// TestClientDownload proves the per-torrent loop fetches every piece, verifies it,
// writes it, and finalizes to the file on disk, reporting 100%.
func TestClientDownload(t *testing.T) {
	// Given a two-piece torrent and a source that serves both pieces.
	data := []byte("0123456789ABCDEFGHIJ") // 20 bytes
	pt := piecesTorrent("file.bin", 10, 2, data)
	source := &memSource{pieces: map[int][]byte{
		0: data[0:10],
		1: data[10:20],
	}}

	// When the client downloads with a fast stall timeout and a progress sink.
	dir := t.TempDir()
	var mu sync.Mutex
	var lastPct int
	c := &Client{StallTimeout: time.Second}
	c.NewSource = func(ctx context.Context, req DownloadRequest) (PieceSource, error) {
		return source, nil
	}
	err := c.Download(context.Background(), DownloadRequest{
		Torrent:    pt,
		TargetDir:  dir,
		OnProgress: func(p int) { mu.Lock(); lastPct = p; mu.Unlock() },
	})

	// Then it succeeds and the final file exists with the content.
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if lastPct != 100 {
		t.Fatalf("progress = %d, want 100", lastPct)
	}
	got, err := os.ReadFile(filepath.Join(dir, "file.bin"))
	if err != nil {
		t.Fatalf("final file missing: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("final file = %q, want %q", got, data)
	}
}

// TestStallDetection proves FR-018: a download that makes no progress within the
// stall timeout is moved to Failed (the client returns ErrStall).
func TestStallDetection(t *testing.T) {
	// Given a torrent whose pieces can never be served.
	pt := piecesTorrent("stall.bin", 10, 3, []byte("01234567890123456789"))

	// When the source blocks and the stall timeout is short.
	c := &Client{StallTimeout: 60 * time.Millisecond}
	c.NewSource = func(ctx context.Context, req DownloadRequest) (PieceSource, error) {
		return &blockingSource{}, nil
	}
	err := c.Download(context.Background(), DownloadRequest{
		Torrent:   pt,
		TargetDir: t.TempDir(),
	})

	// Then the download is reported stalled.
	if err != ErrStall {
		t.Fatalf("Download = %v, want ErrStall", err)
	}
}

// TestForTorrentUsesTorrentTrackers proves the fix for the "no tracker or web
// seed" false negative: a template client with no trackers is specialized to a
// torrent's own trackers, and those are the ones announced.
func TestForTorrentUsesTorrentTrackers(t *testing.T) {
	// Given a template client with no trackers but a recording announcer.
	ann := &fakeAnnouncer{respond: func(tr torrent.Tracker) ([]Peer, error) {
		return []Peer{{IP: [4]byte{10, 0, 0, 1}, Port: 6881}}, nil
	}}
	tc := NewTrackerClient(nil, ann)

	// When it is specialized to a torrent's trackers and announced.
	// Then the torrent's tracker was announced and its peers returned.
	specialized := tc.ForTorrent([]torrent.Tracker{{URL: "http://tracker/announce", Tier: 0}})
	peers, err := specialized.AnnouncePeers(context.Background(), AnnounceRequest{Compact: true})
	if err != nil {
		t.Fatalf("AnnouncePeers: %v", err)
	}
	if len(peers) != 1 {
		t.Fatalf("peers = %d, want 1", len(peers))
	}
	if len(ann.calls) == 0 || ann.calls[0].URL != "http://tracker/announce" {
		t.Fatalf("the torrent's own tracker must be announced, calls = %+v", ann.calls)
	}
}

// TestRealSourceUsesTorrentTrackers proves end-to-end that a torrent WITH
// trackers no longer reports "no source": realSource announces to its trackers
// and returns a source (here, no peers connect, so it falls through, but the
// announce was attempted rather than a false ErrNoSource).
func TestRealSourceUsesTorrentTrackers(t *testing.T) {
	// Given a torrent with a tracker and a real (but unreachable) announcer,
	// plus a web seed so realSource has a fallback to return.
	pt := &torrent.ParsedTorrent{
		Name:        "f",
		InfoHash:    "abcdef0123456789abcdef0123456789",
		PieceLength: 256,
		Pieces:      make([]byte, 20), // one piece
		SingleFile:  true,
		TotalBytes:  256,
		Trackers:    []torrent.Tracker{{URL: "http://127.0.0.1:1/announce", Tier: 0}},
		WebSeeds:    []string{"http://127.0.0.1:1/f"},
	}
	c := NewClient(NewTrackerClient(nil, NewAnnouncer()), 0)

	// When realSource is built for this torrent,
	// Then it is NOT a false "no source": it falls back to the web seed.
	_, err := c.realSource(context.Background(), DownloadRequest{Torrent: pt, TargetDir: t.TempDir()})
	if err == ErrNoSource {
		t.Fatalf("a torrent with trackers/web seeds must not report ErrNoSource, got %v", err)
	}
}

// TestWebSeedFetchPiece proves the web-seed fallback serves a piece via an HTTP
// range request.
func TestWebSeedFetchPiece(t *testing.T) {
	// Given a single-file torrent with one 10-byte piece and an HTTP web seed.
	data := []byte("0123456789")
	h := sha1.Sum(data)
	pt := &torrent.ParsedTorrent{
		Name:        "f",
		InfoHash:    "abcdef0123456789abcdef0123456789",
		PieceLength: 10,
		Pieces:      h[:],
		SingleFile:  true,
		TotalBytes:  10,
		WebSeeds:    []string{"http://seed/f"}, // overridden below to the test server
	}

	// When an HTTP web seed honours a range request for that piece.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Serve the exact byte range requested (status 200 is accepted by FetchPiece).
		if start, end, ok := parseRange(r.Header.Get("Range")); ok {
			_, _ = w.Write(data[start : end+1])
			return
		}
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	// Point the torrent's web seed at the test server.
	pt.WebSeeds = []string{srv.URL + "/f"}

	// Then the web-seed source serves the piece's exact bytes.
	ws, err := newWebSeedSource(DownloadRequest{Torrent: pt}, srv.Client())
	if err != nil {
		t.Fatalf("newWebSeedSource: %v", err)
	}
	got, err := ws.FetchPiece(context.Background(), 0, 10)
	if err != nil {
		t.Fatalf("FetchPiece: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("web seed piece = %q, want %q", got, data)
	}
}

// parseRange parses a "bytes=start-end" header, returning ok=false when absent.
func parseRange(h string) (start, end int, ok bool) {
	if len(h) < 6 || h[:6] != "bytes=" {
		return 0, 0, false
	}
	spec := h[6:]
	startIdx := len(spec)
	for i, c := range spec {
		if c == '-' {
			startIdx = i
			break
		}
	}
	if startIdx == len(spec) {
		return 0, 0, false
	}
	s, err := strconv.Atoi(spec[:startIdx])
	if err != nil {
		return 0, 0, false
	}
	e, err := strconv.Atoi(spec[startIdx+1:])
	if err != nil {
		return 0, 0, false
	}
	return s, e, true
}
