package torrent

import (
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// BDD suite "parse real torrent" — verify the parser handles a real .torrent file.
func TestParseRealTorrent(t *testing.T) {
	// Skip if the example file is not present (e.g. in CI).
	examplePath := filepath.Join(os.Getenv("HOME"), "Downloads", "rimworld_enUS_1_7_5041_rev1065_.dmg.torrent")
	if _, err := os.Stat(examplePath); err != nil {
		t.Skipf("example torrent file not found at %s", examplePath)
	}

	// Given a valid .torrent file
	path := examplePath

	// When ParseTorrent is called
	parsed, err := ParseTorrent(path)

	// Then it succeeds and extracts the expected fields
	if err != nil {
		t.Fatalf("ParseTorrent failed: %v", err)
	}
	if parsed.Name != "rimworld_enUS_1_7_5041_rev1065_.dmg" {
		t.Fatalf("unexpected name: %q", parsed.Name)
	}
	if parsed.TotalBytes != 751189648 {
		t.Fatalf("unexpected total bytes: %d, want 751189648", parsed.TotalBytes)
	}
	if parsed.InfoHash != "96d8862d1cc2033dbe290c3336f12e1e4dd9d45a" {
		t.Fatalf("unexpected info hash: %s", parsed.InfoHash)
	}
	if len(parsed.InfoHash) != 40 {
		t.Fatalf("info hash should be 40 hex chars (SHA-1), got %d", len(parsed.InfoHash))
	}
}

// BDD suite "parse synthetic single-file" — a minimal single-file torrent
// built programmatically via EncodeBencode to guarantee correct length prefixes.
func TestParseSyntheticSingleFile(t *testing.T) {
	// Given a minimal single-file torrent structure
	info := &BencodeDict{}
	info.Keys = append(info.Keys, "name", "length", "piece length", "pieces")
	info.Values = append(info.Values,
		BencodeBytes("foo"),
		BencodeInt(1000),
		BencodeInt(16384),
		BencodeBytes(make([]byte, 20)),
	)
	root := &BencodeDict{}
	root.Keys = append(root.Keys, "announce", "info")
	root.Values = append(root.Values,
		BencodeBytes("udp://tracker.example.com:6969/announce"),
		info,
	)

	// When DecodeBencode is called on the encoded form
	encoded := EncodeBencode(root)
	decoded, err := DecodeBencode(encoded)
	if err != nil {
		t.Fatalf("DecodeBencode round-trip failed: %v", err)
	}

	// Then the root is a dict with expected keys
	dict, ok := decoded.(*BencodeDict)
	if !ok {
		t.Fatalf("root is not a dict: %T", decoded)
	}
	if dict.Get("announce") == nil {
		t.Error("expected announce key")
	}
	if dict.Get("info") == nil {
		t.Error("expected info key")
	}

	infoDict, ok := dict.Get("info").(*BencodeDict)
	if !ok {
		t.Fatal("info is not a dict")
	}
	if infoDict.GetString("name") != "foo" {
		t.Errorf("unexpected name: %q", infoDict.GetString("name"))
	}
	if infoDict.Get("length") == nil {
		t.Error("expected length key")
	}
}

// BDD suite "parse synthetic multi-file" — a minimal multi-file torrent.
func TestParseSyntheticMultiFile(t *testing.T) {
	// Given a minimal multi-file torrent structure
	fileEntry := &BencodeDict{}
	fileEntry.Keys = append(fileEntry.Keys, "name", "length")
	fileEntry.Values = append(fileEntry.Values,
		BencodeBytes("a"),
		BencodeInt(100),
	)
	info := &BencodeDict{}
	info.Keys = append(info.Keys, "files", "piece length", "pieces")
	info.Values = append(info.Values,
		BencodeList{fileEntry},
		BencodeInt(16384),
		BencodeBytes(make([]byte, 20)),
	)
	root := &BencodeDict{}
	root.Keys = append(root.Keys, "announce", "info")
	root.Values = append(root.Values,
		BencodeBytes("udp://tracker.example.com:6969/announce"),
		info,
	)

	// When DecodeBencode is called on the encoded form
	encoded := EncodeBencode(root)
	decoded, err := DecodeBencode(encoded)
	if err != nil {
		t.Fatalf("DecodeBencode failed: %v", err)
	}
	dict, ok := decoded.(*BencodeDict)
	if !ok {
		t.Fatalf("root is not a dict: %T", decoded)
	}
	infoDict, ok := dict.Get("info").(*BencodeDict)
	if !ok {
		t.Fatal("info is not a dict")
	}
	files, ok := infoDict.Get("files").(BencodeList)
	if !ok {
		t.Fatalf("files is not a list: %T", infoDict.Get("files"))
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	fd, ok := files[0].(*BencodeDict)
	if !ok {
		t.Fatalf("file entry is not a dict: %T", files[0])
	}
	if fd.GetString("name") != "a" {
		t.Errorf("unexpected file name: %q", fd.GetString("name"))
	}

	// Total bytes should be 100 (sum of file lengths)
	if total := computeTotalBytes(infoDict); total != 100 {
		t.Fatalf("expected total 100, got %d", total)
	}
}

// BDD suite "info hash round-trip" — SHA-1 of re-encoded info dict is stable.
func TestInfoHashRoundTrip(t *testing.T) {
	// Given the info dict from a parsed torrent
	info := &BencodeDict{}
	info.Keys = append(info.Keys, "name", "length", "piece length", "pieces")
	info.Values = append(info.Values,
		BencodeBytes("foo"),
		BencodeInt(1000),
		BencodeInt(16384),
		BencodeBytes(make([]byte, 20)),
	)

	// When the info dict is encoded and SHA-1 is computed
	encoded1 := EncodeBencode(info)
	sum1 := sha1.Sum(encoded1)
	hash1 := hex.EncodeToString(sum1[:])

	// And the same structure is re-encoded
	encoded2 := EncodeBencode(info)
	sum2 := sha1.Sum(encoded2)
	hash2 := hex.EncodeToString(sum2[:])

	// Then the hash is deterministic
	if hash1 != hash2 {
		t.Fatalf("hash mismatch: %s vs %s", hash1, hash2)
	}
	if len(hash1) != 40 {
		t.Fatalf("hash should be 40 hex chars, got %d", len(hash1))
	}
}

// BDD suite "parse invalid" — a non-bencoded file is rejected.
func TestParseInvalid(t *testing.T) {
	// Given a file that is not valid bencode
	dir := t.TempDir()
	invalidPath := filepath.Join(dir, "invalid.torrent")
	os.WriteFile(invalidPath, []byte("this is not bencoded"), 0644)

	// When ParseTorrent is called
	_, err := ParseTorrent(invalidPath)

	// Then it returns an error
	if err == nil {
		t.Fatal("expected error for invalid torrent")
	}
}

// BDD suite "parse missing file" — a non-existent file returns an error.
func TestParseMissingFile(t *testing.T) {
	// When ParseTorrent is called with a non-existent path
	_, err := ParseTorrent("/nonexistent/path/file.torrent")

	// Then it returns a read error
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

// BDD suite "bencode round-trip" — encode then decode preserves structure.
func TestBencodeRoundTrip(t *testing.T) {
	// Given a nested structure: dict with a list of dicts
	inner := &BencodeDict{}
	inner.Keys = append(inner.Keys, "key")
	inner.Values = append(inner.Values, BencodeBytes("value"))

	outer := &BencodeDict{}
	outer.Keys = append(outer.Keys, "nested")
	outer.Values = append(outer.Values, BencodeList{inner})

	// When encoded and decoded
	encoded := EncodeBencode(outer)
	decoded, err := DecodeBencode(encoded)
	if err != nil {
		t.Fatalf("DecodeBencode round-trip failed: %v", err)
	}

	// Then the structure is preserved
	dict, ok := decoded.(*BencodeDict)
	if !ok {
		t.Fatalf("decoded is not a dict: %T", decoded)
	}
	list, ok := dict.Get("nested").(BencodeList)
	if !ok {
		t.Fatalf("nested is not a list: %T", dict.Get("nested"))
	}
	inner2, ok := list[0].(*BencodeDict)
	if !ok {
		t.Fatalf("list[0] is not a dict: %T", list[0])
	}
	if inner2.GetString("key") != "value" {
		t.Errorf("unexpected key value: %q", inner2.GetString("key"))
	}
}
