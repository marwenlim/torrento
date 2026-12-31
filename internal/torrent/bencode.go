// Package torrent provides a minimal, zero-dependency bencode decoder
// sufficient for parsing .torrent files to extract the file name and
// info hash. It supports the four bencode value types: dictionary,
// list, byte string, and integer.
package torrent

import (
	"bytes"
	"fmt"
)

// Bencode is an interface for all decoded bencode values.
type Bencode interface {
	isBencode()
}

// BencodeDict is a bencode dictionary (ordered key-value pairs).
type BencodeDict struct {
	Keys   []string
	Values []Bencode
}

func (BencodeDict) isBencode() {}

// Get looks up a key in the dictionary and returns its value, or nil.
func (d *BencodeDict) Get(key string) Bencode {
	for i, k := range d.Keys {
		if k == key {
			return d.Values[i]
		}
	}
	return nil
}

// GetString returns the byte string at the given key as a Go string, or "".
func (d *BencodeDict) GetString(key string) string {
	v := d.Get(key)
	if bs, ok := v.(BencodeBytes); ok {
		return string(bs)
	}
	return ""
}

// GetInt64 returns the integer at the given key, or 0 when absent or not an int.
func (d *BencodeDict) GetInt64(key string) int64 {
	if n, ok := d.Get(key).(BencodeInt); ok {
		return int64(n)
	}
	return 0
}

// GetBool returns a bencode int at the given key as a non-zero/zero boolean.
func (d *BencodeDict) GetBool(key string) bool {
	if n, ok := d.Get(key).(BencodeInt); ok {
		return n != 0
	}
	return false
}

// BencodeList is a bencode list (ordered values).
type BencodeList []Bencode

func (BencodeList) isBencode() {}

// BencodeBytes is a bencode byte string.
type BencodeBytes []byte

func (BencodeBytes) isBencode() {}

// BencodeInt is a bencode integer.
type BencodeInt int64

func (BencodeInt) isBencode() {}

// DecodeBencode parses a bencoded byte slice into a Bencode value.
func DecodeBencode(data []byte) (Bencode, error) {
	dec := &decoder{data: data}
	v, err := dec.decode()
	if err != nil {
		return nil, err
	}
	return v, nil
}

type decoder struct {
	data []byte
	pos  int
}

func (d *decoder) decode() (Bencode, error) {
	if d.pos >= len(d.data) {
		return nil, fmt.Errorf("bencode: unexpected end of input")
	}
	switch d.data[d.pos] {
	case 'd':
		return d.decodeDict()
	case 'l':
		return d.decodeList()
	case 'i':
		return d.decodeInt()
	default:
		if d.data[d.pos] >= '0' && d.data[d.pos] <= '9' {
			return d.decodeBytes()
		}
		return nil, fmt.Errorf("bencode: unexpected byte %q at position %d", d.data[d.pos], d.pos)
	}
}

func (d *decoder) decodeDict() (*BencodeDict, error) {
	d.pos++ // skip 'd'
	dict := &BencodeDict{}
	for d.pos < len(d.data) && d.data[d.pos] != 'e' {
		keyBencode, err := d.decode()
		if err != nil {
			return nil, err
		}
		keyBytes, ok := keyBencode.(BencodeBytes)
		if !ok {
			return nil, fmt.Errorf("bencode: dictionary key is not a byte string")
		}
		val, err := d.decode()
		if err != nil {
			return nil, err
		}
		dict.Keys = append(dict.Keys, string(keyBytes))
		dict.Values = append(dict.Values, val)
	}
	if d.pos >= len(d.data) || d.data[d.pos] != 'e' {
		return nil, fmt.Errorf("bencode: unterminated dictionary")
	}
	d.pos++ // skip 'e'
	return dict, nil
}

func (d *decoder) decodeList() (BencodeList, error) {
	d.pos++ // skip 'l'
	list := BencodeList{}
	for d.pos < len(d.data) && d.data[d.pos] != 'e' {
		v, err := d.decode()
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	if d.pos >= len(d.data) || d.data[d.pos] != 'e' {
		return nil, fmt.Errorf("bencode: unterminated list")
	}
	d.pos++ // skip 'e'
	return list, nil
}

func (d *decoder) decodeInt() (BencodeInt, error) {
	d.pos++ // skip 'i'
	end := bytes.IndexByte(d.data[d.pos:], 'e')
	if end < 0 {
		return 0, fmt.Errorf("bencode: unterminated integer")
	}
	numStr := string(d.data[d.pos : d.pos+end])
	d.pos += end + 1 // skip digits and 'e'
	var n BencodeInt
	if _, err := fmt.Sscanf(numStr, "%d", &n); err != nil {
		return 0, fmt.Errorf("bencode: invalid integer %q: %w", numStr, err)
	}
	return n, nil
}

func (d *decoder) decodeBytes() (BencodeBytes, error) {
	// Format: <length>:<data>
	colon := bytes.IndexByte(d.data[d.pos:], ':')
	if colon < 0 {
		return nil, fmt.Errorf("bencode: invalid byte string at position %d", d.pos)
	}
	lenStr := string(d.data[d.pos : d.pos+colon])
	var length int
	if _, err := fmt.Sscanf(lenStr, "%d", &length); err != nil {
		return nil, fmt.Errorf("bencode: invalid byte string length %q: %w", lenStr, err)
	}
	dataStart := d.pos + colon + 1
	dataEnd := dataStart + length
	if dataEnd > len(d.data) {
		return nil, fmt.Errorf("bencode: byte string exceeds input length")
	}
	result := BencodeBytes(append([]byte(nil), d.data[dataStart:dataEnd]...))
	d.pos = dataEnd
	return result, nil
}

// EncodeBencode serializes a Bencode value back to bytes.
// This is needed to re-encode the info dict for SHA-1 hashing.
func EncodeBencode(v Bencode) []byte {
	var buf bytes.Buffer
	encodeValue(&buf, v)
	return buf.Bytes()
}

func encodeValue(buf *bytes.Buffer, v Bencode) {
	switch val := v.(type) {
	case *BencodeDict:
		buf.WriteByte('d')
		for i := range val.Keys {
			encodeBytes(buf, []byte(val.Keys[i]))
			encodeValue(buf, val.Values[i])
		}
		buf.WriteByte('e')
	case BencodeList:
		buf.WriteByte('l')
		for _, item := range val {
			encodeValue(buf, item)
		}
		buf.WriteByte('e')
	case BencodeBytes:
		encodeBytes(buf, val)
	case BencodeInt:
		fmt.Fprintf(buf, "i%de", val)
	}
}

func encodeBytes(buf *bytes.Buffer, data []byte) {
	fmt.Fprintf(buf, "%d:", len(data))
	buf.Write(data)
}
