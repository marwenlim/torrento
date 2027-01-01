package bittorrent

import (
	"crypto/sha1"
	"os"
	"path/filepath"
	"testing"

	"torrento/internal/torrent"
)

// singleFileTorrent builds a one-piece single-file torrent over data.
func singleFileTorrent(name string, data []byte) *torrent.ParsedTorrent {
	h := sha1.Sum(data)
	return &torrent.ParsedTorrent{
		Name:        name,
		InfoHash:    "abcdef0123456789",
		PieceLength: int64(len(data)),
		Pieces:      h[:],
		SingleFile:  true,
		TotalBytes:  int64(len(data)),
	}
}

// multiFileTorrent builds a one-piece multi-file torrent over the given files.
func multiFileTorrent(files []torrent.TorrentFile, data []byte) *torrent.ParsedTorrent {
	var total int64
	for _, f := range files {
		total += f.Length
	}
	h := sha1.Sum(data)
	return &torrent.ParsedTorrent{
		Name:        "multi",
		InfoHash:    "abcdef0123456789",
		PieceLength: total,
		Pieces:      h[:],
		SingleFile:  false,
		Files:       files,
		TotalBytes:  total,
	}
}

// TestAllocateAndAssemble proves FR-002/FR-019: writing pieces to a ".part" and
// finalizing atomically produces the final file for a single-file torrent and
// the info.files[] layout for a multi-file torrent.
func TestAllocateAndAssemble(t *testing.T) {
	// --- Single file ---
	// Given a single-file torrent and its one piece.
	dir := t.TempDir()
	data := []byte("the full content of the single file")
	pt := singleFileTorrent("myfile.txt", data)

	// When the piece is written to the ".part" and finalized.
	// Then the ".part" is renamed to info.name with the exact bytes.
	a := NewAllocator(dir, pt)
	if err := a.Allocate(); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	if err := a.WritePiece(0, data, sha1.Sum(data)); err != nil {
		t.Fatalf("WritePiece: %v", err)
	}
	if err := a.Finalize(); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "myfile.txt"))
	if err != nil {
		t.Fatalf("final file missing: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("final file content = %q, want %q", got, data)
	}
	if _, err := os.Stat(filepath.Join(dir, "myfile.txt.part")); !os.IsNotExist(err) {
		t.Fatalf(".part should be gone after finalize")
	}

	// --- Multi file ---
	// Given a multi-file torrent whose one piece is split across two files.
	dir2 := t.TempDir()
	files := []torrent.TorrentFile{
		{Path: []string{"a.txt"}, Length: 5},
		{Path: []string{"sub", "b.txt"}, Length: 5},
	}
	data2 := []byte("helloworld") // "hello" + "world"
	pt2 := multiFileTorrent(files, data2)

	// When the piece is written and finalized.
	// Then the two files are produced and the ".part" is removed.
	a2 := NewAllocator(dir2, pt2)
	if err := a2.Allocate(); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	if err := a2.WritePiece(0, data2, sha1.Sum(data2)); err != nil {
		t.Fatalf("WritePiece: %v", err)
	}
	if err := a2.Finalize(); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir2, "a.txt")); err != nil || string(got) != "hello" {
		t.Fatalf("a.txt = %q, want %q (err %v)", got, "hello", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir2, "sub", "b.txt")); err != nil || string(got) != "world" {
		t.Fatalf("sub/b.txt = %q, want %q (err %v)", got, "world", err)
	}
}

// TestAllocateRejectsBadPiece proves FR-020: a mismatching piece is not written.
func TestAllocateRejectsBadPiece(t *testing.T) {
	dir := t.TempDir()
	data := []byte("valid piece bytes")
	pt := singleFileTorrent("f", data)
	a := NewAllocator(dir, pt)
	_ = a.Allocate()
	// When a corrupt piece is written.
	err := a.WritePiece(0, []byte("totally wrong bytes"), sha1.Sum(data))
	// Then it is rejected and the piece is not marked have.
	if err == nil {
		t.Fatalf("a mismatching piece must be rejected")
	}
	if a.HaveCount() != 0 {
		t.Fatalf("a rejected piece must not count as have")
	}
}

// TestResumeFromPart proves FR-021/SC-004: on resume the ".part" is re-checked
// and valid pieces are skipped (kept), invalid/missing ones re-requested.
func TestResumeFromPart(t *testing.T) {
	dir := t.TempDir()
	// Given a three-piece torrent.
	p0 := []byte("piece-0-data")
	p2 := []byte("piece-2-data")
	pt := &torrent.ParsedTorrent{
		Name:        "resume.bin",
		InfoHash:    "abcdef0123456789",
		PieceLength: int64(len(p0)),
		Pieces:      concatHashes(p0, []byte("piece-1-data"), p2),
		SingleFile:  true,
		TotalBytes:  int64(len(p0)) * 3,
	}

	// When a partial download wrote pieces 0 and 2 (piece 1 never written).
	a1 := NewAllocator(dir, pt)
	if err := a1.Allocate(); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	if err := a1.WritePiece(0, p0, sha1.Sum(p0)); err != nil {
		t.Fatalf("WritePiece 0: %v", err)
	}
	if err := a1.WritePiece(2, p2, sha1.Sum(p2)); err != nil {
		t.Fatalf("WritePiece 2: %v", err)
	}
	_ = a1.Close()

	// Then on resume a re-check marks 0 and 2 valid and 1 missing.
	a2 := NewAllocator(dir, pt)
	if err := a2.Allocate(); err != nil {
		t.Fatalf("Allocate (resume): %v", err)
	}
	if err := a2.Recheck(); err != nil {
		t.Fatalf("Recheck: %v", err)
	}
	have := a2.Have()
	if !have[0] || !have[2] {
		t.Fatalf("resume should keep valid pieces 0 and 2, got %v", have)
	}
	if have[1] {
		t.Fatalf("resume must re-request the missing piece 1, got %v", have)
	}
	if a2.HaveCount() != 2 {
		t.Fatalf("HaveCount = %d, want 2", a2.HaveCount())
	}
}

// concatHashes concatenates the SHA-1 of each payload into an info.pieces blob.
func concatHashes(payloads ...[]byte) []byte {
	var out []byte
	for _, p := range payloads {
		h := sha1.Sum(p)
		out = append(out, h[:]...)
	}
	return out
}
