package bittorrent

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"torrento/internal/torrent"
)

// buildHandshake builds the fixed 68-byte BitTorrent handshake.
func buildHandshake(infoHash, peerID [20]byte) []byte {
	buf := make([]byte, 0, 68)
	buf = append(buf, byte(len(pstr)))
	buf = append(buf, pstr...)
	buf = append(buf, make([]byte, 8)...) // reserved
	buf = append(buf, infoHash[:]...)
	buf = append(buf, peerID[:]...)
	return buf
}

// writeBitfield writes a bitfield message advertising the first `n` pieces.
func writeBitfield(w io.Writer, n int) error {
	bits := make([]byte, (n+7)/8)
	for i := 0; i < n; i++ {
		bits[i/8] |= 1 << uint(7-i%8)
	}
	d := bencodeDict("bitfield", bits)
	body := append([]byte{msgBitfield}, torrent.EncodeBencode(d)...)
	prefix := make([]byte, 4)
	binary.BigEndian.PutUint32(prefix, uint32(len(body)))
	if _, err := w.Write(prefix); err != nil {
		return err
	}
	_, err := w.Write(body)
	return err
}

// runFakePeer plays the peer side of the handshake over a net.Pipe end.
func runFakePeer(a net.Conn, infoHash, peerID [20]byte, pieces int) {
	defer a.Close()
	// Read our handshake.
	if _, err := io.ReadFull(a, make([]byte, 68)); err != nil {
		return
	}
	// Send our handshake.
	_, _ = a.Write(buildHandshake(infoHash, peerID))
	// Advertise a bitfield for the first `pieces` pieces.
	_ = writeBitfield(a, pieces)
}

// TestPeerHandshakeAndBitfield proves a PeerConn exchanges the handshake and a
// bitfield, and the engine records which pieces the peer has.
func TestPeerHandshakeAndBitfield(t *testing.T) {
	// Given two ends of an in-memory pipe.
	infoHash := [20]byte{1, 2, 3}
	peerID := [20]byte{9}
	engine, peerSide := net.Pipe()
	go runFakePeer(peerSide, infoHash, peerID, 3)

	// When the engine performs the handshake with a 30s read deadline.
	pc := NewPeerConn(engine, infoHash, peerID)
	pc.deadline = 5 * time.Second
	if err := pc.Handshake(context.Background()); err != nil {
		t.Fatalf("Handshake: %v", err)
	}

	// Then the engine has recorded that the peer has the first 3 pieces.
	have := pc.Have()
	if len(have) != 8 {
		t.Fatalf("have length = %d, want 8 (one bitfield byte)", len(have))
	}
	for i := 0; i < 3; i++ {
		if !have[i] {
			t.Fatalf("piece %d should be have, got %v", i, have)
		}
	}
	for i := 3; i < 8; i++ {
		if have[i] {
			t.Fatalf("piece %d should not be have, got %v", i, have)
		}
	}
}

// TestPeerFetchPiece proves a requested piece's data is delivered and matched to
// its index over the connection.
func TestPeerFetchPiece(t *testing.T) {
	infoHash := [20]byte{1}
	peerID := [20]byte{2}
	engine, peerSide := net.Pipe()

	// The peer: handshake, bitfield, then answer a request for piece 0.
	go func() {
		defer peerSide.Close()
		if _, err := io.ReadFull(peerSide, make([]byte, 68)); err != nil {
			return
		}
		_, _ = peerSide.Write(buildHandshake(infoHash, peerID))
		_ = writeBitfield(peerSide, 1)
		// Read the request message (prefix + body).
		var prefix [4]byte
		if _, err := io.ReadFull(peerSide, prefix[:]); err != nil {
			return
		}
		length := binary.BigEndian.Uint32(prefix[:])
		var body = make([]byte, length)
		if _, err := io.ReadFull(peerSide, body); err != nil {
			return
		}
		// Reply with a piece message for index 0.
		data := []byte("piece-0-content")
		d := bencodeDict("index", int64(0), "begin", int64(0), "data", data)
		msg := append([]byte{msgPiece}, torrent.EncodeBencode(d)...)
		pre := make([]byte, 4)
		binary.BigEndian.PutUint32(pre, uint32(len(msg)))
		_, _ = peerSide.Write(pre)
		_, _ = peerSide.Write(msg)
	}()

	pc := NewPeerConn(engine, infoHash, peerID)
	pc.deadline = 5 * time.Second
	if err := pc.Handshake(context.Background()); err != nil {
		t.Fatalf("Handshake: %v", err)
	}
	// When piece 0 is requested.
	// Then its content is returned.
	got, err := pc.FetchPiece(context.Background(), 0, 15)
	if err != nil {
		t.Fatalf("FetchPiece: %v", err)
	}
	if string(got) != "piece-0-content" {
		t.Fatalf("piece 0 = %q, want %q", got, "piece-0-content")
	}
}
