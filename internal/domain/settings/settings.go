// Package settings persists the application's configurable settings, currently the
// global cap on simultaneously active downloads (MaxActiveDownloads). It mirrors
// the feature-005 torrentmeta store: a single human-inspectable JSON file in the
// OS config directory, written atomically (write-to-temp + rename). See
// contracts/settings-file-format.md.
package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// FormatVersion is the on-disk format version. On load, a mismatch discards the
// file (no migration), as in features 004/005.
const FormatVersion = 1

// DefaultMaxActiveDownloads is the default global cap on simultaneously active
// downloads (FR-006, FR-008).
const DefaultMaxActiveDownloads = 5

// settingsFile is the JSON envelope written to settings.json.
type settingsFile struct {
	Version            int `json:"version"`
	MaxActiveDownloads int `json:"maxActiveDownloads"`
}

// Store holds the in-memory settings and persists them to a JSON file.
type Store struct {
	mu   sync.Mutex
	path string

	maxActive int
	loaded    bool
}

// NewStore creates a Store that reads/writes settings.json at path. An empty path
// disables persistence. A missing/empty/corrupt/mismatched file yields the
// defaults with no error.
func NewStore(path string) *Store {
	s := &Store{
		path:      path,
		maxActive: DefaultMaxActiveDownloads,
	}
	if path == "" {
		s.loaded = true
		return s
	}
	s.load()
	return s
}

// Load reads the settings file into memory, applying defaults on any
// missing/corrupt/mismatched condition (contracts/settings-file-format.md).
func (s *Store) load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		s.loaded = true // missing/unreadable -> defaults
		return
	}
	if len(data) == 0 {
		s.loaded = true // empty -> defaults
		return
	}
	var file settingsFile
	if err := json.Unmarshal(data, &file); err != nil {
		s.loaded = true // corrupt -> defaults
		return
	}
	if file.Version != FormatVersion {
		s.loaded = true // version mismatch -> discard, no migration
		return
	}
	s.maxActive = file.MaxActiveDownloads
	if s.maxActive < 1 {
		s.maxActive = DefaultMaxActiveDownloads // out of range -> default
	}
	s.loaded = true
}

// GetMaxActiveDownloads returns the current cap, applying the default if unset.
func (s *Store) GetMaxActiveDownloads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.maxActive < 1 {
		return DefaultMaxActiveDownloads
	}
	return s.maxActive
}

// SetMaxActiveDownloads sets the cap, rejecting values < 1 (FR-008), and persists
// it. A failed write is returned to the caller but the in-memory value is kept.
func (s *Store) SetMaxActiveDownloads(n int) error {
	if n < 1 {
		return fmt.Errorf("settings: maxActiveDownloads must be >= 1, got %d", n)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.maxActive = n
	s.loaded = true
	if s.path == "" {
		return nil
	}
	return s.persist()
}

// MaxActiveDownloadsFor returns the current cap for wiring into the DownloadManager.
func (s *Store) MaxActiveDownloadsFor() int { return s.GetMaxActiveDownloads() }

// persist writes the settings atomically (write-to-temp + rename).
func (s *Store) persist() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("settings: mkdir: %w", err)
	}
	payload, err := json.Marshal(settingsFile{
		Version:            FormatVersion,
		MaxActiveDownloads: s.maxActive,
	})
	if err != nil {
		return fmt.Errorf("settings: marshal: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("settings: create temp: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename

	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("settings: write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("settings: sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("settings: close temp: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("settings: rename: %w", err)
	}
	return nil
}
