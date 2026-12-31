// Package torrentmeta persists the complete metadata of a torrent, keyed by its
// information hash, so a future download feature can retrieve it. It mirrors the
// feature-004 persistence mechanism: a single human-inspectable JSON file in the
// OS config directory, written atomically (write-to-temp + rename).
//
// The stored value is the enriched torrent.ParsedTorrent (the TorrentMetadata
// shape from data-model.md), persisted as-is — no separate type or adapter.
package torrentmeta

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"torrento/internal/torrent"
)

// FormatVersion is the on-disk format version. On load, a mismatch is discarded
// and an empty store is used (no migration).
const FormatVersion = 1

// metadataFile is the JSON envelope: a version and a map from info hash to the
// torrent's metadata.
type metadataFile struct {
	Version  int                              `json:"version"`
	Metadata map[string]torrent.ParsedTorrent `json:"metadata"`
}

// Store holds the in-memory metadata and persists it to a JSON file.
type Store struct {
	mu   sync.Mutex
	path string
	data map[string]torrent.ParsedTorrent
}

// NewStore creates a Store that reads/writes the metadata file at path. An empty
// path disables persistence. A missing or unreadable file yields an empty store
// (never a crash); a version mismatch is discarded.
func NewStore(path string) *Store {
	s := &Store{path: path, data: map[string]torrent.ParsedTorrent{}}
	if path == "" {
		return s
	}
	s.load() // best-effort; failures leave the store empty
	return s
}

// Save stores the metadata under its info hash and persists to disk. A failed
// persistence is returned to the caller but the in-memory copy is still updated.
func (s *Store) Save(pt *torrent.ParsedTorrent) error {
	if pt == nil || pt.InfoHash == "" {
		return fmt.Errorf("torrentmeta: cannot store metadata with an empty info hash")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *pt
	s.data[pt.InfoHash] = cp
	if s.path == "" {
		return nil
	}
	return s.persist()
}

// Get returns a copy of the stored metadata for infoHash, or not-found.
func (s *Store) Get(infoHash string) (*torrent.ParsedTorrent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.data[infoHash]
	if !ok {
		return nil, false
	}
	out := m
	return &out, true
}

// Remove deletes the metadata for infoHash and persists. Removing an absent hash
// is a no-op.
func (s *Store) Remove(infoHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data[infoHash]; !ok {
		return nil // no-op
	}
	delete(s.data, infoHash)
	if s.path == "" {
		return nil
	}
	return s.persist()
}

// load reads the metadata file into memory, leaving the store empty on any
// missing/corrupt/mismatched-file condition.
func (s *Store) load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return // missing/unreadable -> empty store
	}
	if len(data) == 0 {
		return
	}
	var file metadataFile
	if err := json.Unmarshal(data, &file); err != nil {
		return // corrupt -> empty store
	}
	if file.Version != FormatVersion {
		return // version mismatch -> discard, no migration
	}
	if file.Metadata != nil {
		for k, v := range file.Metadata {
			s.data[k] = v
		}
	}
}

// persist writes the in-memory metadata atomically (write-to-temp + rename).
func (s *Store) persist() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("torrentmeta: mkdir: %w", err)
	}
	// A nil map would serialize to null; use an empty object.
	meta := s.data
	if meta == nil {
		meta = map[string]torrent.ParsedTorrent{}
	}
	payload, err := json.Marshal(metadataFile{Version: FormatVersion, Metadata: meta})
	if err != nil {
		return fmt.Errorf("torrentmeta: marshal: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".metadata-*.tmp")
	if err != nil {
		return fmt.Errorf("torrentmeta: create temp: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename

	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		return fmt.Errorf("torrentmeta: write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("torrentmeta: sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("torrentmeta: close temp: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("torrentmeta: rename: %w", err)
	}
	return nil
}
