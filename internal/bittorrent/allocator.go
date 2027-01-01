package bittorrent

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"torrento/internal/torrent"
)

// Allocator is the real PieceWriter: it writes received pieces to a single
// per-torrent ".part" file in the download folder and, on completion, produces
// the final file(s). It satisfies FR-019 (allocation + atomic rename) and
// FR-021 (resume re-check). A write error fails only the owning torrent
// (FR-019), because the error propagates to the goroutine that owns it.
type Allocator struct {
	dir     string
	torrent *torrent.ParsedTorrent

	mu   sync.Mutex
	part *os.File
	have []bool
}

// NewAllocator creates an Allocator that writes to <dir>/<name>.part.
func NewAllocator(dir string, t *torrent.ParsedTorrent) *Allocator {
	return &Allocator{dir: dir, torrent: t}
}

// PartPath is the ".part" working file path for this torrent (D4).
func (a *Allocator) PartPath() string {
	name := a.torrent.Name
	if name == "" {
		name = a.torrent.InfoHash
	}
	return filepath.Join(a.dir, name+".part")
}

// Allocate opens (or creates) the ".part" file and extends it to the torrent
// total if it is shorter, without discarding existing bytes — so a resume keeps
// the already-received pieces (FR-021). The have map is reset; Recheck
// repopulates it from disk.
func (a *Allocator) Allocate() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.part != nil {
		_ = a.part.Close()
	}
	// O_CREATE|O_RDWR without O_TRUNC preserves any bytes already on disk.
	f, err := os.OpenFile(a.PartPath(), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("bittorrent: allocate .part: %w", err)
	}
	// Truncate to the total extends a short file with zeros but is a no-op when
	// the file already spans the total, so existing pieces survive.
	if err := f.Truncate(a.torrent.TotalBytes); err != nil {
		_ = f.Close()
		return fmt.Errorf("bittorrent: size .part: %w", err)
	}
	a.part = f
	a.have = make([]bool, a.torrent.PieceCount())
	return nil
}

// WritePiece verifies data against hash and, on a match, writes it at the piece
// offset and marks it "have". A mismatch is an error: the piece is not stored
// and must be re-requested (FR-020).
func (a *Allocator) WritePiece(index int, data []byte, hash [20]byte) error {
	if !VerifyPiece(data, hash) {
		return fmt.Errorf("bittorrent: piece %d failed verification", index)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.part == nil {
		return fmt.Errorf("bittorrent: piece %d written before allocate", index)
	}
	off := PieceOffset(index, a.torrent.PieceLength)
	if _, err := a.part.WriteAt(data, off); err != nil {
		return fmt.Errorf("bittorrent: write piece %d: %w", index, err)
	}
	a.have[index] = true
	return nil
}

// VerifyPiece reports whether the stored bytes at index match hash. It reads the
// current on-disk bytes, so it is safe to call on a resumed ".part" (FR-021).
func (a *Allocator) VerifyPiece(index int, hash [20]byte) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.part == nil {
		return false
	}
	data, err := a.readPiece(index)
	if err != nil {
		return false
	}
	return VerifyPiece(data, hash)
}

// Have returns the current have map.
func (a *Allocator) Have() []bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]bool, len(a.have))
	copy(out, a.have)
	return out
}

// Recheck re-reads the ".part" and marks every piece whose stored bytes verify
// against info.pieces as "have", skipping valid pieces on resume (FR-021).
func (a *Allocator) Recheck() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.part == nil {
		return fmt.Errorf("bittorrent: recheck before allocate")
	}
	if a.have == nil {
		a.have = make([]bool, a.torrent.PieceCount())
	}
	for i := range a.have {
		hash, err := PieceHash(a.torrent.Pieces, i)
		if err != nil {
			return err
		}
		data, err := a.readPiece(i)
		if err != nil {
			continue
		}
		a.have[i] = VerifyPiece(data, hash)
	}
	return nil
}

// HaveCount returns how many pieces are currently present and valid.
func (a *Allocator) HaveCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, h := range a.have {
		if h {
			n++
		}
	}
	return n
}

// Finalize produces the final file(s) from the ".part". For a single-file
// torrent the ".part" is atomically renamed to info.name; for a multi-file
// torrent the ".part" bytes are split into the info.files[] layout and then the
// ".part" is removed. FR-002/FR-019/FR-020.
func (a *Allocator) Finalize() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.part == nil {
		return fmt.Errorf("bittorrent: finalize before allocate")
	}

	partPath := a.PartPath()
	if a.torrent.SingleFile {
		if err := os.Rename(partPath, filepath.Join(a.dir, a.torrent.Name)); err != nil {
			return fmt.Errorf("bittorrent: finalize single file: %w", err)
		}
		return nil
	}

	// Multi-file: read the whole ".part" and split into the file layout.
	data, err := os.ReadFile(partPath)
	if err != nil {
		return fmt.Errorf("bittorrent: read .part for finalize: %w", err)
	}
	var offset int64
	for _, f := range a.torrent.Files {
		end := offset + f.Length
		if err := a.writeFile(f, data[offset:end]); err != nil {
			return err
		}
		offset = end
	}
	if err := os.Remove(partPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("bittorrent: remove .part after finalize: %w", err)
	}
	return nil
}

// Close releases the ".part" file handle without finalizing.
func (a *Allocator) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.part == nil {
		return nil
	}
	err := a.part.Close()
	a.part = nil
	return err
}

// readPiece reads the bytes of piece index from the open ".part".
func (a *Allocator) readPiece(index int) ([]byte, error) {
	length := PieceLength(index, a.torrent.TotalBytes, a.torrent.PieceLength)
	if length <= 0 {
		return nil, fmt.Errorf("bittorrent: piece %d has zero length", index)
	}
	off := PieceOffset(index, a.torrent.PieceLength)
	buf := make([]byte, length)
	if _, err := a.part.ReadAt(buf, off); err != nil {
		return nil, err
	}
	return buf, nil
}

// writeFile materialises a single multi-file entry from a byte slice, creating
// intermediate directories as needed.
func (a *Allocator) writeFile(f torrent.TorrentFile, data []byte) error {
	if len(f.Path) == 0 {
		return fmt.Errorf("bittorrent: multi-file entry with no path")
	}
	full := filepath.Join(append([]string{a.dir}, f.Path...)...)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return fmt.Errorf("bittorrent: mkdir for %s: %w", full, err)
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		return fmt.Errorf("bittorrent: write %s: %w", full, err)
	}
	return nil
}
