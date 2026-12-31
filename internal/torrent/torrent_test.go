package torrent

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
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
	if _, _, total := extractFiles(infoDict); total != 100 {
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

// BDD suite "parse complete single-file" — a single-file torrent yields the full
// v1 metadata (name, piece length, pieces, total bytes, trackers, SingleFile=true).
func TestParseCompleteSingleFile(t *testing.T) {
	// Given a single-file torrent with trackers
	info := &BencodeDict{}
	info.Keys = append(info.Keys, "name", "length", "piece length", "pieces")
	info.Values = append(info.Values,
		BencodeBytes("alpha.iso"),
		BencodeInt(32000),
		BencodeInt(16384),
		BencodeBytes(make([]byte, 40)), // 2 pieces of 20 bytes
	)
	root := &BencodeDict{}
	root.Keys = append(root.Keys, "announce", "info")
	root.Values = append(root.Values,
		BencodeBytes("udp://tracker.example.com:6969/announce"),
		info,
	)
	path := writeEncoded(t, root)

	// When ParseTorrent is called
	parsed, err := ParseTorrent(path)
	if err != nil {
		t.Fatalf("ParseTorrent failed: %v", err)
	}

	// Then the full metadata is captured
	if parsed.Name != "alpha.iso" {
		t.Errorf("name: got %q, want alpha.iso", parsed.Name)
	}
	if parsed.PieceLength != 16384 {
		t.Errorf("piece length: got %d, want 16384", parsed.PieceLength)
	}
	if len(parsed.Pieces) != 40 {
		t.Errorf("pieces: got %d bytes, want 40", len(parsed.Pieces))
	}
	if !parsed.SingleFile {
		t.Error("SingleFile should be true for a single-file torrent")
	}
	if parsed.TotalBytes != 32000 {
		t.Errorf("total bytes: got %d, want 32000", parsed.TotalBytes)
	}
	if len(parsed.Trackers) != 1 || parsed.Trackers[0].URL != "udp://tracker.example.com:6969/announce" {
		t.Errorf("trackers: got %+v, want one announce URL", parsed.Trackers)
	}
}

// BDD suite "parse complete multi-file" — a multi-file torrent yields the ordered
// file list with per-file paths and lengths plus the summed total.
func TestParseCompleteMultiFile(t *testing.T) {
	// Given a multi-file torrent with two files
	file1 := &BencodeDict{}
	file1.Keys = append(file1.Keys, "path", "length")
	file1.Values = append(file1.Values,
		BencodeList{BencodeBytes("sub"), BencodeBytes("one.txt")},
		BencodeInt(100),
	)
	file2 := &BencodeDict{}
	file2.Keys = append(file2.Keys, "path", "length")
	file2.Values = append(file2.Values,
		BencodeList{BencodeBytes("two.txt")},
		BencodeInt(300),
	)
	info := &BencodeDict{}
	info.Keys = append(info.Keys, "name", "files", "piece length", "pieces")
	info.Values = append(info.Values,
		BencodeBytes("collection"),
		BencodeList{file1, file2},
		BencodeInt(16384),
		BencodeBytes(make([]byte, 20)),
	)
	root := &BencodeDict{}
	root.Keys = append(root.Keys, "announce", "info")
	root.Values = append(root.Values,
		BencodeBytes("udp://tracker.example.com:6969/announce"),
		info,
	)
	path := writeEncoded(t, root)

	// When ParseTorrent is called
	parsed, err := ParseTorrent(path)
	if err != nil {
		t.Fatalf("ParseTorrent failed: %v", err)
	}

	// Then the file list and summed total are captured
	if parsed.SingleFile {
		t.Error("SingleFile should be false for a multi-file torrent")
	}
	if len(parsed.Files) != 2 {
		t.Fatalf("files: got %d, want 2", len(parsed.Files))
	}
	if got := parsed.Files[0].Path; len(got) != 2 || got[0] != "sub" || got[1] != "one.txt" {
		t.Errorf("file[0] path: got %v, want [sub one.txt]", got)
	}
	if parsed.Files[0].Length != 100 || parsed.Files[1].Length != 300 {
		t.Errorf("file lengths: got %d,%d, want 100,300", parsed.Files[0].Length, parsed.Files[1].Length)
	}
	if parsed.TotalBytes != 400 {
		t.Errorf("total bytes: got %d, want 400", parsed.TotalBytes)
	}
}

// BDD suite "parse optional fields" — a torrent carrying optional fields captures
// each (comment, created by, creation date, url-list, private).
func TestParseOptionalFields(t *testing.T) {
	// Given a torrent with optional fields
	info := &BencodeDict{}
	info.Keys = append(info.Keys, "name", "length", "piece length", "pieces", "comment", "created by", "creation date", "private")
	info.Values = append(info.Values,
		BencodeBytes("opt.iso"),
		BencodeInt(1000),
		BencodeInt(16384),
		BencodeBytes(make([]byte, 20)),
		BencodeBytes("a comment"),
		BencodeBytes("qBittorrent/5.0.0"),
		BencodeInt(1700000000),
		BencodeInt(1),
	)
	urlList := BencodeList{BencodeBytes("http://seed.example.com/")}
	root := &BencodeDict{}
	root.Keys = append(root.Keys, "announce", "info", "url-list")
	root.Values = append(root.Values,
		BencodeBytes("udp://tracker.example.com:6969/announce"),
		info,
		urlList,
	)
	path := writeEncoded(t, root)

	// When ParseTorrent is called
	parsed, err := ParseTorrent(path)
	if err != nil {
		t.Fatalf("ParseTorrent failed: %v", err)
	}

	// Then each optional field is captured
	if parsed.Comment != "a comment" {
		t.Errorf("comment: got %q, want 'a comment'", parsed.Comment)
	}
	if parsed.CreatedBy != "qBittorrent/5.0.0" {
		t.Errorf("created by: got %q, want qBittorrent/5.0.0", parsed.CreatedBy)
	}
	if parsed.CreationDate != 1700000000 {
		t.Errorf("creation date: got %d, want 1700000000", parsed.CreationDate)
	}
	if !parsed.Private {
		t.Error("private should be true")
	}
	if len(parsed.WebSeeds) != 1 || parsed.WebSeeds[0] != "http://seed.example.com/" {
		t.Errorf("web seeds: got %v, want [http://seed.example.com/]", parsed.WebSeeds)
	}
}

// BDD suite "parse invalid" — each malformed/unsupported input is rejected.
func TestParseInvalid(t *testing.T) {
	t.Run("non-bencode", func(t *testing.T) {
		// Given a file that is not valid bencode
		dir := t.TempDir()
		invalidPath := filepath.Join(dir, "invalid.torrent")
		if err := os.WriteFile(invalidPath, []byte("this is not bencoded"), 0644); err != nil {
			t.Fatalf("write temp: %v", err)
		}

		// When ParseTorrent is called
		_, err := ParseTorrent(invalidPath)

		// Then it returns an error
		if err == nil {
			t.Fatal("expected error for invalid torrent")
		}
	})

	t.Run("missing info dict", func(t *testing.T) {
		// Given a root dict with no info dictionary
		root := &BencodeDict{}
		root.Keys = append(root.Keys, "announce")
		root.Values = append(root.Values, BencodeBytes("udp://tracker.example.com:6969/announce"))
		path := writeEncoded(t, root)

		// When ParseTorrent is called
		_, err := ParseTorrent(path)

		// Then it is rejected
		if err == nil {
			t.Fatal("expected error for a torrent with no info dict")
		}
	})

	t.Run("missing piece length", func(t *testing.T) {
		// Given an info dict with no "piece length"
		info := &BencodeDict{}
		info.Keys = append(info.Keys, "name", "length", "pieces")
		info.Values = append(info.Values,
			BencodeBytes("nope.iso"),
			BencodeInt(1000),
			BencodeBytes(make([]byte, 20)),
		)
		root := &BencodeDict{}
		root.Keys = append(root.Keys, "info")
		root.Values = append(root.Values, info)
		path := writeEncoded(t, root)

		// When ParseTorrent is called
		_, err := ParseTorrent(path)

		// Then it is rejected
		if err == nil {
			t.Fatal("expected error for a torrent with no piece length")
		}
	})

	t.Run("pieces not a multiple of 20", func(t *testing.T) {
		// Given an info dict whose pieces length is not a multiple of 20
		info := &BencodeDict{}
		info.Keys = append(info.Keys, "name", "length", "piece length", "pieces")
		info.Values = append(info.Values,
			BencodeBytes("bad.iso"),
			BencodeInt(1000),
			BencodeInt(16384),
			BencodeBytes(make([]byte, 10)), // 10 is not a multiple of 20
		)
		root := &BencodeDict{}
		root.Keys = append(root.Keys, "info")
		root.Values = append(root.Values, info)
		path := writeEncoded(t, root)

		// When ParseTorrent is called
		_, err := ParseTorrent(path)

		// Then it is rejected
		if err == nil {
			t.Fatal("expected error for pieces not a multiple of 20")
		}
	})
}

// BDD suite "reject unsupported version" — a torrent with a v2 marker is rejected.
func TestRejectUnsupportedVersion(t *testing.T) {
	// Given a torrent whose info dict carries a v2 marker (metainfo)
	info := &BencodeDict{}
	info.Keys = append(info.Keys, "name", "piece length", "metainfo")
	info.Values = append(info.Values,
		BencodeBytes("v2.iso"),
		BencodeInt(16384),
		BencodeBytes(make([]byte, 16)), // metainfo (SHA-256 root)
	)
	root := &BencodeDict{}
	root.Keys = append(root.Keys, "announce", "info")
	root.Values = append(root.Values,
		BencodeBytes("udp://tracker.example.com:6969/announce"),
		info,
	)
	path := writeEncoded(t, root)

	// When ParseTorrent is called
	_, err := ParseTorrent(path)

	// Then it is rejected as an unsupported version
	if !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("expected ErrUnsupportedVersion, got %v", err)
	}
}

// writeEncoded writes a bencoded structure to a temp file and returns its path.
func writeEncoded(t *testing.T, root *BencodeDict) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.torrent")
	if err := os.WriteFile(path, EncodeBencode(root), 0644); err != nil {
		t.Fatalf("write temp torrent: %v", err)
	}
	return path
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
