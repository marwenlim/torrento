package bittorrent

import "crypto/sha1"

// pieceHashSize is the size of a single SHA-1 piece hash in bytes. It mirrors
// torrent.PieceHashSize; re-declared here so the engine package stays
// self-contained.
const pieceHashSize = 20

// PieceOffset returns the byte offset within the torrent of the start of piece
// index. A torrent is a sequence of fixed-size pieces except the last.
func PieceOffset(index int, pieceLength int64) int64 {
	return int64(index) * pieceLength
}

// PieceLength returns the byte length of piece index for a torrent of total
// totalBytes and uniform pieceLength. The final piece is shorter.
func PieceLength(index int, totalBytes, pieceLength int64) int64 {
	offset := PieceOffset(index, pieceLength)
	remaining := totalBytes - offset
	if remaining <= 0 {
		return 0
	}
	if remaining < pieceLength {
		return remaining
	}
	return pieceLength
}

// PieceHash extracts the 20-byte SHA-1 hash for piece index from the
// concatenated info.pieces blob. index out of range is an error.
func PieceHash(pieces []byte, index int) ([20]byte, error) {
	start := index * pieceHashSize
	end := start + pieceHashSize
	if end > len(pieces) {
		var zero [20]byte
		return zero, ErrPieceHashOutOfRange
	}
	var h [20]byte
	copy(h[:], pieces[start:end])
	return h, nil
}

// VerifyPiece reports whether data's SHA-1 digest equals the expected hash, as
// required before a piece may be accepted as "have" (FR-020).
func VerifyPiece(data []byte, expected [20]byte) bool {
	sum := sha1.Sum(data)
	return sum == expected
}
