package torrent

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"time"
)

// ErrUnsupportedVersion is returned when a torrent carries a v2 component
// (info.metainfo, BEP-0052) or is otherwise not a v1 torrent this feature
// supports (FR-011).
var ErrUnsupportedVersion = errors.New("torrent: unsupported version (v2/hybrid)")

// PieceHashSize is the size of a single SHA-1 piece hash in bytes.
const PieceHashSize = 20

// Tracker is a single tracker source, preserving tier ordering from announce-list.
type Tracker struct {
	// URL is a single announce URL.
	URL string `json:"url"`
	// Tier is the tier index (0 for the single announce).
	Tier int `json:"tier"`
}

// TorrentFile is one file within a multi-file torrent.
type TorrentFile struct {
	// Path is the relative path segments from info.files[].path.
	Path []string `json:"path"`
	// Length is the file's size in bytes.
	Length int64 `json:"length"`
}

// ParsedTorrent holds the complete extracted v1 metadata from a .torrent file.
// It is the canonical TorrentMetadata shape (data-model.md) and is JSON-
// serializable so the metadata store can persist it as-is.
type ParsedTorrent struct {
	// Name is the file name from info.name (or info.name.utf-8).
	Name string `json:"name"`
	// InfoHash is the SHA-1 hex digest of the bencoded info dictionary.
	InfoHash string `json:"infoHash"`
	// PieceLength is the per-piece size in bytes (info "piece length").
	PieceLength int64 `json:"pieceLength"`
	// Pieces is the concatenated per-piece SHA-1 hashes (info.pieces).
	Pieces []byte `json:"pieces"`
	// SingleFile is true when the torrent uses info.length (not info.files).
	SingleFile bool `json:"singleFile"`
	// Files is the ordered file layout for a multi-file torrent.
	Files []TorrentFile `json:"files"`
	// TotalBytes is the total size of the download.
	TotalBytes int64 `json:"totalBytes"`
	// Trackers are the announce URL(s), preserving tier ordering.
	Trackers []Tracker `json:"trackers"`
	// WebSeeds are the web-seed URL(s) from url-list.
	WebSeeds []string `json:"webSeeds"`
	// Comment is the optional comment field.
	Comment string `json:"comment"`
	// CreatedBy is the optional creating client field.
	CreatedBy string `json:"createdBy"`
	// CreationDate is the optional creation date (Unix seconds).
	CreationDate int64 `json:"creationDate"`
	// Private is the optional private flag.
	Private bool `json:"private"`
	// CapturedAt is when the metadata was captured.
	CapturedAt time.Time `json:"capturedAt"`
}

// PieceCount returns the number of piece hashes (the number of 20-byte SHA-1
// digests in Pieces).
func (p *ParsedTorrent) PieceCount() int {
	return len(p.Pieces) / PieceHashSize
}

// ParseTorrent reads a .torrent file and extracts the complete v1 metadata
// (name, info hash, piece length, pieces, file layout, trackers, and optional
// fields). It rejects v2/hybrid torrents and malformed input.
func ParseTorrent(path string) (*ParsedTorrent, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read torrent file: %w", err)
	}

	root, err := DecodeBencode(data)
	if err != nil {
		return nil, fmt.Errorf("cannot parse torrent file: %w", err)
	}

	dict, ok := root.(*BencodeDict)
	if !ok {
		return nil, fmt.Errorf("torrent root is not a dictionary")
	}

	infoVal := dict.Get("info")
	if infoVal == nil {
		return nil, fmt.Errorf("torrent has no info dictionary")
	}

	infoDict, ok := infoVal.(*BencodeDict)
	if !ok {
		return nil, fmt.Errorf("info value is not a dictionary")
	}

	// v1-only: reject v2/hybrid torrents (info.metainfo, BEP-0052). FR-011.
	if infoDict.Get("metainfo") != nil {
		return nil, ErrUnsupportedVersion
	}

	// Extract file name: prefer "name.utf-8", fall back to "name".
	name := infoDict.GetString("name.utf-8")
	if name == "" {
		name = infoDict.GetString("name")
	}
	if name == "" {
		return nil, fmt.Errorf("torrent has no file name in info dictionary")
	}

	// Info hash = SHA-1 of the bencoded info dictionary.
	infoBytes := EncodeBencode(infoDict)
	hash := sha1.Sum(infoBytes)
	infoHash := hex.EncodeToString(hash[:])

	// Piece length is required and must be positive.
	var pieceLength int64
	if plVal, ok := infoDict.Get("piece length").(BencodeInt); ok {
		pieceLength = int64(plVal)
	}
	if pieceLength <= 0 {
		return nil, fmt.Errorf("torrent has no valid piece length")
	}

	// Pieces are the concatenated per-piece SHA-1 hashes; a non-empty length must
	// be a multiple of the SHA-1 digest size.
	var pieces []byte
	if pl, ok := infoDict.Get("pieces").(BencodeBytes); ok {
		pieces = []byte(pl)
	}
	if len(pieces)%PieceHashSize != 0 {
		return nil, fmt.Errorf("torrent pieces length %d is not a multiple of 20", len(pieces))
	}

	// File layout: single-file (info.length) or multi-file (info.files).
	singleFile, files, totalBytes := extractFiles(infoDict)
	if totalBytes <= 0 {
		return nil, fmt.Errorf("torrent has invalid total size")
	}

	return &ParsedTorrent{
		Name:         name,
		InfoHash:     infoHash,
		PieceLength:  pieceLength,
		Pieces:       pieces,
		SingleFile:   singleFile,
		Files:        files,
		TotalBytes:   totalBytes,
		Trackers:     extractTrackers(dict),
		WebSeeds:     extractStringList(dict, "url-list"),
		Comment:      infoDict.GetString("comment"),
		CreatedBy:    infoDict.GetString("created by"),
		CreationDate: infoDict.GetInt64("creation date"),
		Private:      infoDict.GetBool("private"),
		CapturedAt:   time.Now(),
	}, nil
}

// extractFiles returns whether the torrent is single-file, its multi-file layout,
// and the total download size.
func extractFiles(info *BencodeDict) (singleFile bool, files []TorrentFile, total int64) {
	// Single-file torrent: info.length.
	if lengthVal, ok := info.Get("length").(BencodeInt); ok {
		return true, nil, int64(lengthVal)
	}

	// Multi-file torrent: sum and list of info.files entries.
	fileList, ok := info.Get("files").(BencodeList)
	if !ok {
		return false, nil, 0
	}
	files = make([]TorrentFile, 0, len(fileList))
	for _, f := range fileList {
		fd, ok := f.(*BencodeDict)
		if !ok {
			continue
		}
		var tf TorrentFile
		if pathList, ok := fd.Get("path").(BencodeList); ok {
			for _, seg := range pathList {
				if b, ok := seg.(BencodeBytes); ok {
					tf.Path = append(tf.Path, string(b))
				}
			}
		}
		if lenVal, ok := fd.Get("length").(BencodeInt); ok {
			tf.Length = int64(lenVal)
		}
		files = append(files, tf)
		total += tf.Length
	}
	return false, files, total
}

// extractTrackers collects the single announce (tier 0) and the announce-list tiers.
func extractTrackers(root *BencodeDict) []Tracker {
	var trackers []Tracker
	if ann := root.GetString("announce"); ann != "" {
		trackers = append(trackers, Tracker{URL: ann, Tier: 0})
	}
	if al, ok := root.Get("announce-list").(BencodeList); ok {
		for i, tier := range al {
			urls, ok := tier.(BencodeList)
			if !ok {
				continue
			}
			for _, u := range urls {
				if b, ok := u.(BencodeBytes); ok && string(b) != "" {
					trackers = append(trackers, Tracker{URL: string(b), Tier: i})
				}
			}
		}
	}
	return trackers
}

// extractStringList returns the byte-string values of a top-level list field, or nil.
func extractStringList(root *BencodeDict, key string) []string {
	l, ok := root.Get(key).(BencodeList)
	if !ok {
		return nil
	}
	var out []string
	for _, v := range l {
		if b, ok := v.(BencodeBytes); ok && string(b) != "" {
			out = append(out, string(b))
		}
	}
	return out
}
