package bittorrent

import (
	"crypto/sha1"
	"testing"
)

// TestPieceVerify proves FR-020: a piece whose SHA-1 matches info.pieces is
// accepted as "have", and a corrupted piece is rejected and must be re-requested.
func TestPieceVerify(t *testing.T) {
	// Given a piece and the expected hash recorded in info.pieces.
	data := []byte("hello torrent world, this is a single piece of data")
	// When the correct bytes are verified.
	// Then they are accepted as "have".
	if !VerifyPiece(data, sha1.Sum(data)) {
		t.Fatalf("a piece matching its hash must be accepted as have")
	}

	// When a corrupted byte is verified.
	// Then it must not be accepted (it must be re-requested).
	corrupted := append([]byte(nil), data...)
	corrupted[0] ^= 0xFF
	if VerifyPiece(corrupted, sha1.Sum(data)) {
		t.Fatalf("a corrupted piece must fail verification and be re-requested")
	}
}

// TestPieceMath proves the piece index/offset/length helpers and hash lookup.
func TestPieceMath(t *testing.T) {
	// Given a torrent of 70 bytes and a piece length of 30.
	const total int64 = 70
	const pieceLen int64 = 30

	// When offsets and lengths are computed.
	// Then pieces 0 and 1 are full and the last piece is the short remainder.
	if got := PieceLength(0, total, pieceLen); got != 30 {
		t.Fatalf("piece 0 length = %d, want 30", got)
	}
	if got := PieceLength(1, total, pieceLen); got != 30 {
		t.Fatalf("piece 1 length = %d, want 30", got)
	}
	if got := PieceLength(2, total, pieceLen); got != 10 {
		t.Fatalf("piece 2 (final) length = %d, want 10", got)
	}
	if got := PieceOffset(1, pieceLen); got != 30 {
		t.Fatalf("piece 1 offset = %d, want 30", got)
	}

	// When a piece hash is looked up from info.pieces.
	// Then it is the matching 20-byte slice, and out-of-range is an error.
	pieces := make([]byte, 4*20)
	want := make([]byte, 20)
	for i := range want {
		want[i] = byte('a' + i)
	}
	copy(pieces[20:40], want)
	hash, err := PieceHash(pieces, 1)
	if err != nil {
		t.Fatalf("PieceHash(1) unexpected error: %v", err)
	}
	if string(hash[:]) != string(want) {
		t.Fatalf("PieceHash(1) = %q, want %q", string(hash[:]), string(want))
	}
	if _, err := PieceHash(pieces, 4); err != ErrPieceHashOutOfRange {
		t.Fatalf("PieceHash(4) = %v, want out-of-range", err)
	}
}
