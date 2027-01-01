package bittorrent

import (
	"context"
	"crypto/sha1"
	"os"
	"path/filepath"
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
