package torrentmeta

import (
	"testing"

	"torrento/internal/torrent"
)

// BDD suite "metadata store save + get" — a saved metadata object can be fetched
// back by its info hash; a missing key returns not-found, not an error.
func TestMetadataStoreSaveGet(t *testing.T) {
	// Given a metadata store on a fresh path
	path := t.TempDir() + "/metadata.json"
	store := NewStore(path)

	// And a parsed torrent's metadata
	meta := &torrent.ParsedTorrent{
		Name:        "sample.iso",
		InfoHash:    "abcdef1234567890abcdef1234567890abcdef12",
		PieceLength: 16384,
		TotalBytes:  32000,
		SingleFile:  true,
		Trackers:    []torrent.Tracker{{URL: "udp://tracker.example.com:6969/announce", Tier: 0}},
	}

	// When the metadata is saved and then fetched by its info hash
	if err := store.Save(meta); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	got, found := store.Get(meta.InfoHash)

	// Then it is found and equal to what was saved
	if !found {
		t.Fatal("expected the saved metadata to be found")
	}
	if got.Name != meta.Name || got.TotalBytes != meta.TotalBytes || got.PieceLength != meta.PieceLength {
		t.Errorf("retrieved metadata differs: got %+v, want %+v", got, meta)
	}
	if len(got.Trackers) != 1 || got.Trackers[0].URL != meta.Trackers[0].URL {
		t.Errorf("trackers not preserved: got %+v", got.Trackers)
	}

	// And fetching an unknown hash returns not-found, not an error
	if _, found := store.Get("nonexistent"); found {
		t.Error("expected not-found for an unknown info hash")
	}
}

// BDD suite "metadata store remove" — removing a stored hash makes it not-found;
// removing an absent hash is a no-op.
func TestMetadataStoreRemove(t *testing.T) {
	// Given a metadata store with one saved entry
	path := t.TempDir() + "/metadata.json"
	store := NewStore(path)
	meta := &torrent.ParsedTorrent{
		Name:       "sample.iso",
		InfoHash:   "abcdef1234567890abcdef1234567890abcdef12",
		TotalBytes: 32000,
	}
	if err := store.Save(meta); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// When the entry is removed
	if err := store.Remove(meta.InfoHash); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	_, found := store.Get(meta.InfoHash)

	// Then it is no longer present
	if found {
		t.Error("expected the removed metadata to be gone")
	}

	// And removing an absent hash is a no-op, not an error
	if err := store.Remove("nonexistent"); err != nil {
		t.Errorf("removing an absent hash should not error: %v", err)
	}
}
