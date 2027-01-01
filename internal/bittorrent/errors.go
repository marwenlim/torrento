package bittorrent

import "errors"

// Engine-level errors. Callers use errors.Is to classify outcomes.
var (
	// ErrPieceHashOutOfRange is returned when a piece index is beyond the
	// torrent's piece count.
	ErrPieceHashOutOfRange = errors.New("bittorrent: piece index out of range")

	// ErrNoSource is returned when a torrent has neither a tracker nor a web
	// seed, so it cannot be launched (FR-009).
	ErrNoSource = errors.New("bittorrent: torrent has no tracker or web seed")

	// ErrStall is returned when a download makes no progress within the stall
	// timeout and is moved to Failed after backoff (FR-018).
	ErrStall = errors.New("bittorrent: download stalled")
)
