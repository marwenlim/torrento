package bittorrent

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"
)

// DefaultStallTimeout bounds how long a download may go without progress before
// it is moved to Failed (FR-018).
const DefaultStallTimeout = 5 * time.Minute

// SourceFactory builds the piece source for a download (the real peer pool or a
// test double). It is the seam that keeps the client loop testable without
// real sockets.
type SourceFactory func(ctx context.Context, req DownloadRequest) (PieceSource, error)

// Client is the per-torrent download loop and the real Downloader: it announces,
// connects peers, fetches missing pieces in parallel, verifies each, writes it,
// and finalizes the file(s). Network and file I/O sit behind the source and the
// allocator so the loop is deterministic to test.
type Client struct {
	// Announcer announces to a torrent's trackers; its trackers are filled in
	// per torrent (nil ⇒ source-only). It is a template: ForTorrent supplies each
	// torrent's own trackers.
	Announcer *TrackerClient
	// NewSource builds the piece source; injectable for tests.
	NewSource SourceFactory
	// PeerID identifies this client to the network.
	PeerID [20]byte
	// LocalPort is advertised to trackers.
	LocalPort int
	// StallTimeout bounds no-progress time before Failed (FR-018).
	StallTimeout time.Duration
	// WebSeedClient is the HTTP client for web-seed fallbacks; nil uses
	// http.DefaultClient.
	WebSeedClient *http.Client
}

// NewClient returns a Client with sensible defaults and the real source factory.
func NewClient(announcer *TrackerClient, port int) *Client {
	c := &Client{
		Announcer:    announcer,
		PeerID:       makePeerID(),
		LocalPort:    port,
		StallTimeout: DefaultStallTimeout,
	}
	c.NewSource = c.realSource
	return c
}

// Download runs the full per-torrent lifecycle (contracts §1–§3). It is
// idempotent across resume: the allocator re-checks the ".part" and only
// missing/invalid pieces are requested (FR-021).
func (c *Client) Download(ctx context.Context, req DownloadRequest) error {
	meta := req.Torrent
	if meta == nil || meta.TotalBytes <= 0 {
		return errors.New("bittorrent: invalid torrent metadata")
	}

	alloc := NewAllocator(req.TargetDir, meta)
	if err := alloc.Allocate(); err != nil {
		return err
	}
	// Resume: verify any pieces already on disk and skip them (FR-021).
	_ = alloc.Recheck()
	have := alloc.Have()

	missing := missingPieces(have, meta.PieceCount())
	if len(missing) == 0 {
		return c.finalize(ctx, req, alloc)
	}

	source, err := c.NewSource(ctx, req)
	if err != nil {
		return err // sustained tracker/peer failure ⇒ Failed (FR-010/FR-017)
	}

	if err := c.fetchAll(ctx, req, alloc, source, missing); err != nil {
		return err
	}
	return c.finalize(ctx, req, alloc)
}

// finalize verifies everything is present, produces the final file(s), and
// reports 100% (FR-020).
func (c *Client) finalize(ctx context.Context, req DownloadRequest, alloc *Allocator) error {
	if err := alloc.Finalize(); err != nil {
		return err
	}
	if req.OnProgress != nil {
		req.OnProgress(100)
	}
	return alloc.Close()
}

// fetchAll fetches the missing pieces in parallel, verifying and writing each,
// and moving to a stall if none completes within the stall timeout (FR-018).
func (c *Client) fetchAll(ctx context.Context, req DownloadRequest, alloc *Allocator, source PieceSource, missing []int) error {
	total := req.Torrent.TotalBytes

	var mu sync.Mutex
	verified := int64(0)
	lastProgress := time.Now()

	// A cancelable context used for stall detection; the watchdog cancels it.
	ctxStall, stallCancel := context.WithCancel(ctx)
	defer stallCancel()

	// Watchdog: cancel if no progress for the stall timeout.
	go func() {
		ticker := time.NewTicker(c.stallTick())
		defer ticker.Stop()
		for {
			select {
			case <-ctxStall.Done():
				return
			case <-ticker.C:
				mu.Lock()
				stalled := time.Since(lastProgress) > c.StallTimeout
				mu.Unlock()
				if stalled {
					stallCancel()
					return
				}
			}
		}
	}()

	var wg sync.WaitGroup
	for _, index := range missing {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			length := PieceLength(index, total, req.Torrent.PieceLength)
			data, err := source.FetchPiece(ctxStall, index, length)
			if err != nil {
				return // a single failed piece is retried on a later resume
			}
			hash, err := PieceHash(req.Torrent.Pieces, index)
			if err != nil {
				return
			}
			if err := alloc.WritePiece(index, data, hash); err != nil {
				return // a mismatch is not a "have"; it is re-requested (FR-020)
			}
			mu.Lock()
			verified += length
			lastProgress = time.Now()
			pct := int(verified * 100 / total)
			mu.Unlock()
			if req.OnProgress != nil {
				req.OnProgress(pct)
			}
		}(index)
	}
	wg.Wait()

	if ctxStall.Err() != nil {
		return ErrStall
	}
	return nil
}

// stallTick is the watchdog poll interval, bounded by the stall timeout so the
// test with a short timeout polls often.
func (c *Client) stallTick() time.Duration {
	t := c.StallTimeout / 5
	if t <= 0 {
		t = 50 * time.Millisecond
	}
	if t > time.Second {
		t = time.Second
	}
	return t
}

// missingPieces returns the piece indices not present in have.
func missingPieces(have []bool, count int) []int {
	missing := make([]int, 0, count)
	for i := 0; i < count; i++ {
		if i >= len(have) || !have[i] {
			missing = append(missing, i)
		}
	}
	return missing
}

// realSource is the production SourceFactory: it announces to the torrent's own
// trackers, dials the returned peers, and returns a pool that serves pieces. If
// the tracker yields no usable peers, it falls back to a web seed (BEP-0019). A
// torrent with neither trackers nor a web seed returns ErrNoSource (FR-009).
func (c *Client) realSource(ctx context.Context, req DownloadRequest) (PieceSource, error) {
	// Prefer tracker peers when the torrent has trackers and an announcer is set.
	announced := c.Announcer != nil && len(req.Torrent.Trackers) > 0
	if announced {
		tc := c.Announcer.ForTorrent(req.Torrent.Trackers)
		peers, err := tc.AnnouncePeers(ctx, c.announceRequest(req, EventNone))
		if err == nil && len(peers) > 0 {
			pool, perr := c.newPool(ctx, req, peers)
			if perr == nil {
				return pool, nil
			}
		}
		// Trackers failed or returned no connectable peers: fall through to a web seed.
	}

	// Web seed fallback (single-file torrents only).
	if src, err := newWebSeedSource(req, c.WebSeedClient); err == nil {
		return src, nil
	}

	// No web seed available. Distinguish "no source at all" (FR-009) from
	// "had trackers but none yielded a usable peer", so the failure is not
	// mislabelled.
	if announced {
		return nil, errors.New("bittorrent: trackers returned no usable peers and no web seed is available")
	}
	return nil, ErrNoSource
}

// announceRequest builds the announce request from the download request.
func (c *Client) announceRequest(req DownloadRequest, event EventType) AnnounceRequest {
	var infoHash [20]byte
	if len(req.Torrent.InfoHash) >= len(infoHash) {
		// InfoHash is hex; decode the first 20 bytes.
		_ = hexToBytes(req.Torrent.InfoHash, infoHash[:])
	}
	return AnnounceRequest{
		InfoHash:  infoHash,
		PeerID:    c.PeerID,
		LocalPort: c.LocalPort,
		Left:      req.Torrent.TotalBytes,
		Event:     event,
		Compact:   true,
	}
}

// newPool connects to the peers and returns a pool serving pieces.
func (c *Client) newPool(ctx context.Context, req DownloadRequest, peers []Peer) (*peerPool, error) {
	pool := &peerPool{
		infoHash: hexDecode20(req.Torrent.InfoHash),
		peerID:   c.PeerID,
	}
	connected := 0
	for _, p := range peers {
		pc, err := NewDialerConn(p.Addr(), pool.infoHash, pool.peerID)
		if err != nil {
			continue
		}
		if err := pc.Handshake(ctx); err != nil {
			_ = pc.Close()
			continue
		}
		pool.add(pc)
		connected++
	}
	if connected == 0 {
		return nil, errors.New("bittorrent: no peers connected")
	}
	return pool, nil
}

// makePeerID derives a stable 20-byte peer id from a fixed prefix.
func makePeerID() [20]byte {
	var id [20]byte
	prefix := []byte("-TO1000-")
	copy(id[:], prefix)
	// Zero-filled remainder is a valid (if uninformative) peer id.
	return id
}

// hexToBytes decodes up to 20 bytes of hex into dst.
func hexToBytes(hexStr string, dst []byte) error {
	for i := 0; i < len(dst); i++ {
		if i*2+1 >= len(hexStr) {
			break
		}
		b, err := decodeHexByte(hexStr[i*2 : i*2+2])
		if err != nil {
			return err
		}
		dst[i] = b
	}
	return nil
}

// hexDecode20 decodes a 40-char hex info hash to 20 bytes (best effort).
func hexDecode20(hexStr string) [20]byte {
	var out [20]byte
	_ = hexToBytes(hexStr, out[:])
	return out
}

// peerPool serves pieces for a torrent from the connected peers.
type peerPool struct {
	mu       sync.Mutex
	infoHash [20]byte
	peerID   [20]byte
	conns    []*peerConn
	have     []bool
}

// add registers a connected peer and unions its bitfield into the pool's have.
func (p *peerPool) add(pc *peerConn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.conns = append(p.conns, pc)
	peerHave := pc.Have()
	p.union(peerHave)
}

func (p *peerPool) union(other []bool) {
	if len(other) > len(p.have) {
		grown := make([]bool, len(other))
		copy(grown, p.have)
		p.have = grown
	}
	for i, h := range other {
		if h {
			p.have[i] = true
		}
	}
}

// Have returns the pool's union of peer bitfields.
func (p *peerPool) Have() []bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]bool, len(p.have))
	copy(out, p.have)
	return out
}

// FetchPiece asks each connected peer that has the piece until one serves it.
func (p *peerPool) FetchPiece(ctx context.Context, index int, length int64) ([]byte, error) {
	p.mu.Lock()
	candidates := make([]*peerConn, 0, len(p.conns))
	for _, pc := range p.conns {
		if pc.Have()[index] {
			candidates = append(candidates, pc)
		}
	}
	p.mu.Unlock()
	if len(candidates) == 0 {
		return nil, errors.New("bittorrent: no peer has piece " + itoaStr(index))
	}
	var lastErr error
	for _, pc := range candidates {
		data, err := pc.FetchPiece(ctx, index, length)
		if err != nil {
			lastErr = err
			continue
		}
		return data, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("bittorrent: piece " + itoaStr(index) + " unservable")
}

// itoaStr formats an int for error messages.
func itoaStr(n int) string { return strconvItoa(n) }
