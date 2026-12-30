package torrent

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
)

// ParsedTorrent holds the extracted fields from a .torrent file.
type ParsedTorrent struct {
	// Name is the file name from info.name (or info.name.utf-8).
	Name string
	// InfoHash is the SHA-1 hex digest of the bencoded info dictionary.
	InfoHash string
	// TotalBytes is the total size of the download (sum of file lengths or the single-file length).
	TotalBytes int64
}

// ParseTorrent reads a .torrent file and extracts the name, info hash, and total size.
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

	// Compute total bytes.
	totalBytes := computeTotalBytes(infoDict)
	if totalBytes <= 0 {
		return nil, fmt.Errorf("torrent has invalid total size")
	}

	return &ParsedTorrent{
		Name:       name,
		InfoHash:   infoHash,
		TotalBytes: totalBytes,
	}, nil
}

// computeTotalBytes calculates the total size from the info dictionary.
func computeTotalBytes(info *BencodeDict) int64 {
	// Single-file torrent: info.length
	if lengthVal := info.Get("length"); lengthVal != nil {
		if n, ok := lengthVal.(BencodeInt); ok {
			return int64(n)
		}
	}

	// Multi-file torrent: sum of file lengths from info.files list.
	filesVal := info.Get("files")
	if filesVal != nil {
		if fileList, ok := filesVal.(BencodeList); ok {
			var total int64
			for _, f := range fileList {
				if fd, ok := f.(*BencodeDict); ok {
					if lenVal, ok := fd.Get("length").(BencodeInt); ok {
						total += int64(lenVal)
					}
				}
			}
			return total
		}
	}

	return 0
}
