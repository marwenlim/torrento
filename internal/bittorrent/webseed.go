package bittorrent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"torrento/internal/torrent"
)

// webSeedSource serves pieces of a single-file torrent from an HTTP web seed
// (BEP-0019) using range requests. It is the fallback when the tracker yields no
// usable peers. Multi-file web seeds need per-file range math and are out of
// scope for the minimal engine.
type webSeedSource struct {
	seed   string
	meta   *torrent.ParsedTorrent
	client *http.Client
}

// newWebSeedSource builds a web-seed source from the first web seed URL.
func newWebSeedSource(req DownloadRequest, client *http.Client) (*webSeedSource, error) {
	if len(req.Torrent.WebSeeds) == 0 {
		return nil, ErrNoSource
	}
	if client == nil {
		client = http.DefaultClient
	}
	return &webSeedSource{
		seed:   req.Torrent.WebSeeds[0],
		meta:   req.Torrent,
		client: client,
	}, nil
}

// Have reports every piece as available, since a web seed can serve the whole
// file.
func (w *webSeedSource) Have() []bool {
	have := make([]bool, w.meta.PieceCount())
	for i := range have {
		have[i] = true
	}
	return have
}

// FetchPiece serves the requested piece via an HTTP range request.
func (w *webSeedSource) FetchPiece(ctx context.Context, index int, length int64) ([]byte, error) {
	if index < 0 || index >= w.meta.PieceCount() || length <= 0 {
		return nil, fmt.Errorf("bittorrent: web seed bad piece index %d", index)
	}
	start := PieceOffset(index, w.meta.PieceLength)
	end := start + length - 1

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.seed, nil)
	if err != nil {
		return nil, fmt.Errorf("bittorrent: web seed request: %w", err)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))

	resp, err := w.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("bittorrent: web seed fetch: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bittorrent: web seed returned status %d", resp.StatusCode)
	}
	// Guard the read length so a server ignoring Range cannot blow the buffer.
	data, err := io.ReadAll(io.LimitReader(resp.Body, length+1))
	if err != nil {
		return nil, fmt.Errorf("bittorrent: web seed read: %w", err)
	}
	if int64(len(data)) != length {
		return nil, errors.New("bittorrent: web seed returned a short piece")
	}
	return data, nil
}
