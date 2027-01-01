// Package bittorrent implements a minimal, zero-dependency v1 BitTorrent
// download engine: tracker announce (HTTP/UDP), the peer handshake and message
// exchange, piece fetch/verify, and file assembly. All network and file I/O sit
// behind the interfaces below so the concurrency, protocol-framing, and
// verification logic is testable with in-memory doubles (constitution VI;
// contracts/bittorrent-v1-protocol.md §4).
package bittorrent

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"torrento/internal/torrent"
)

// EventType is the tracker announce "event" field (BEP-0003).
type EventType string

// The announce events.
const (
	EventNone      EventType = ""
	EventStarted   EventType = "started"
	EventCompleted EventType = "completed"
	EventStopped   EventType = "stopped"
)

// Peer is a single compact-peer entry returned by a tracker: an IPv4 address and
// a TCP port.
type Peer struct {
	IP   [4]byte
	Port int
}

// Addr returns the peer's host:port string.
func (p Peer) Addr() string {
	host := fmt.Sprintf("%d.%d.%d.%d", p.IP[0], p.IP[1], p.IP[2], p.IP[3])
	return net.JoinHostPort(host, strconv.Itoa(p.Port))
}

// AnnounceRequest carries the fields of a single tracker announce (BEP-0003).
// The raw 20-byte info_hash and peer_id are the canonical identifiers; the
// queue/metadata layer carries the 40-char hex forms.
type AnnounceRequest struct {
	InfoHash   [20]byte
	PeerID     [20]byte
	LocalIP    [4]byte
	LocalPort  int
	Uploaded   int64
	Downloaded int64
	Left       int64
	Event      EventType
	Compact    bool
}

// Announcer contacts a single tracker and returns its compact peer list. The
// real implementation speaks HTTP (BEP-0003) and UDP (BEP-0015); the test
// double returns canned peers (contracts §4, Announcer row).
type Announcer interface {
	Announce(ctx context.Context, tracker torrent.Tracker, req AnnounceRequest) ([]Peer, error)
}

// PieceWriter allocates a per-torrent ".part" file, receives pieces into it,
// verifies stored pieces, re-checks on resume, and finalizes to the final file
// name(s). The real implementation is the Allocator; the test double is an
// in-memory buffer (contracts §4, PieceWriter row).
type PieceWriter interface {
	// Allocate prepares the ".part" target for the torrent.
	Allocate() error
	// WritePiece stores piece index at its offset and verifies it against hash.
	// A mismatch returns an error (the piece must be re-requested, FR-020).
	WritePiece(index int, data []byte, hash [20]byte) error
	// VerifyPiece reports whether the stored bytes at index match hash without
	// changing anything (used by resume re-checks).
	VerifyPiece(index int, hash [20]byte) bool
	// Have reports which pieces are present and valid after a re-check.
	Have() []bool
	// Finalize atomically produces the final file(s) from the ".part".
	Finalize() error
}

// DownloadRequest is the input to a single-torrent download.
type DownloadRequest struct {
	// Torrent is the parsed v1 metadata (read from torrentmeta, FR-014).
	Torrent *torrent.ParsedTorrent
	// TargetDir is the folder the file(s) are assembled into.
	TargetDir string
	// OnProgress is called with the 0–100 progress after each verified piece.
	OnProgress func(percent int)
}

// Downloader downloads a single torrent to completion or failure. It is the
// dependency the DownloadManager (internal/domain/download) launches per torrent;
// the real implementation is Client, and tests use an in-memory double.
type Downloader interface {
	Download(ctx context.Context, req DownloadRequest) error
}

// PieceSource supplies the piece bytes for a torrent from its connected peers.
// It hides the peer request/choke/piece stream (contracts §4, PieceSource row):
// the real implementation dials peers and serves pieces in parallel; the test
// double is a pre-seeded buffer.
type PieceSource interface {
	// Have reports the union of pieces held by the connected peers.
	Have() []bool
	// FetchPiece returns the bytes for piece index, blocking until delivered or
	// the context is cancelled.
	FetchPiece(ctx context.Context, index int, length int64) ([]byte, error)
}
