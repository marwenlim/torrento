package bittorrent

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"time"
)

// BEP-0015 UDP tracker constants.
const (
	udpConnectionID = 0x41727101980 // "qBit" magic
	udpConnect      = 0
	udpAnnounce     = 1
)

// defaultUDPDial opens a real UDP connection to the tracker.
func defaultUDPDial(ctx context.Context, host string, port int) (udpTransport, error) {
	addr, err := net.ResolveUDPAddr("udp", net.JoinHostPort(host, fmt.Sprint(port)))
	if err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return nil, err
	}
	return &netUDPTransport{conn: conn}, nil
}

// netUDPTransport is the real udpTransport over a net.Conn.
type netUDPTransport struct {
	conn     net.Conn
	mu       sync.Mutex
	deadline time.Duration
}

func (t *netUDPTransport) exchange(ctx context.Context, req []byte) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	// UDP is datagram-oriented: write one request, read one response.
	_ = t.conn.SetDeadline(time.Now().Add(t.deadlineOrDefault()))
	if _, err := t.conn.Write(req); err != nil {
		return nil, err
	}
	buf := make([]byte, 2048)
	_, err := t.conn.Read(buf)
	if err != nil {
		return nil, err
	}
	return buf, nil
}

func (t *netUDPTransport) deadlineOrDefault() time.Duration {
	if t.deadline > 0 {
		return t.deadline
	}
	return 10 * time.Second
}

// encodeConnect builds a BEP-0015 connect request.
func encodeConnect(txID uint32) []byte {
	buf := make([]byte, 16)
	binary.BigEndian.PutUint64(buf[0:8], udpConnectionID)
	binary.BigEndian.PutUint32(buf[8:12], txID)
	// buf[12:16] reserved = 0
	return buf
}

// decodeConnect parses a BEP-0015 connect response and echoes the transaction id.
func decodeConnect(resp []byte, outTxID *uint32) error {
	if len(resp) < 16 {
		return fmt.Errorf("bittorrent: short udp connect response")
	}
	action := binary.BigEndian.Uint32(resp[0:4])
	if action != udpConnect {
		return fmt.Errorf("bittorrent: unexpected udp action %d", action)
	}
	*outTxID = binary.BigEndian.Uint32(resp[4:8])
	return nil
}

// encodeAnnounce builds a BEP-0015 announce request.
func encodeAnnounce(txID uint32, req AnnounceRequest) []byte {
	buf := make([]byte, 0, 76)
	buf = appendUint32(buf, txID)
	buf = append(buf, req.InfoHash[:]...)
	buf = append(buf, req.PeerID[:]...)
	buf = appendUint64(buf, uint64(req.Downloaded))
	buf = appendUint64(buf, uint64(req.Uploaded))
	buf = appendUint32(buf, eventCode(req.Event))
	buf = append(buf, req.LocalIP[:]...)
	buf = appendUint32(buf, 0) // key (private trackers; 0 otherwise)
	return buf
}

// decodeAnnounce parses a BEP-0015 announce response into compact peers.
func decodeAnnounce(resp []byte) ([]Peer, error) {
	if len(resp) < 12 {
		return nil, fmt.Errorf("bittorrent: short udp announce response")
	}
	_ = binary.BigEndian.Uint32(resp[0:4]) // action
	// interval
	_ = binary.BigEndian.Uint32(resp[8:12])
	// The remaining bytes are the compact peer list.
	peers, err := parseCompactPeers(resp[12:])
	if err != nil {
		return nil, err
	}
	return peers, nil
}

// eventCode maps an announce event to its 4-byte integer code.
func eventCode(e EventType) uint32 {
	switch e {
	case EventNone:
		return 0
	case EventCompleted:
		return 1
	case EventStarted:
		return 2
	case EventStopped:
		return 3
	default:
		return 0
	}
}

func appendUint32(b []byte, v uint32) []byte {
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, v)
	return append(b, buf...)
}

func appendUint64(b []byte, v uint64) []byte {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, v)
	return append(b, buf...)
}
