package bittorrent

import (
	"encoding/hex"
	"strconv"
)

// decodeHexByte decodes one two-character hex byte.
func decodeHexByte(s string) (byte, error) {
	if len(s) != 2 {
		return 0, nil
	}
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 1 {
		return 0, nil
	}
	return b[0], nil
}

// strconvItoa formats an int for error messages.
func strconvItoa(n int) string { return strconv.Itoa(n) }
