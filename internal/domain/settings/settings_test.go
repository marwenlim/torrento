package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSettingsDefaultAndRoundTrip proves FR-008: the default cap is 5, a save then
// load returns the value, a missing/corrupt file yields the default, and a value
// < 1 is rejected.
func TestSettingsDefaultAndRoundTrip(t *testing.T) {
	// Given a store over a fresh path (no file yet).
	path := filepath.Join(t.TempDir(), "settings.json")
	s := NewStore(path)

	// Then the default cap is 5.
	if got := s.GetMaxActiveDownloads(); got != 5 {
		t.Fatalf("default cap = %d, want 5", got)
	}

	// When the cap is raised and saved, then reloaded.
	// Then the reloaded value is the saved one (persists across restart).
	if err := s.SetMaxActiveDownloads(8); err != nil {
		t.Fatalf("SetMaxActiveDownloads(8): %v", err)
	}
	reloaded := NewStore(path)
	if got := reloaded.GetMaxActiveDownloads(); got != 8 {
		t.Fatalf("reloaded cap = %d, want 8", got)
	}

	// Given a missing file (no persistence path).
	// Then the default is used.
	if got := NewStore("").GetMaxActiveDownloads(); got != 5 {
		t.Fatalf("no-path cap = %d, want 5", got)
	}

	// Given a corrupt file,
	// then the default is used (no crash).
	corrupt := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(corrupt, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := NewStore(corrupt).GetMaxActiveDownloads(); got != 5 {
		t.Fatalf("corrupt-file cap = %d, want 5", got)
	}

	// When a value < 1 is set,
	// then it is rejected.
	if err := s.SetMaxActiveDownloads(0); err == nil {
		t.Fatalf("SetMaxActiveDownloads(0) must be rejected")
	}
}

// TestSettingsVersionMismatchDiscards proves a version-mismatched file is
// discarded and the default is used (no migration).
func TestSettingsVersionMismatchDiscards(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":99,"maxActiveDownloads":42}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// When a mismatched-version file is loaded,
	// then the default is used (the file is discarded).
	if got := NewStore(path).GetMaxActiveDownloads(); got != 5 {
		t.Fatalf("mismatched-version cap = %d, want 5 (discarded)", got)
	}
}
