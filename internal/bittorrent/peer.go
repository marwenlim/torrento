package bittorrent

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"torrento/internal/torrent"
)

// pstr is the fixed BitTorrent handshake protocol string.
var pstr = []byte("BitTorrent protocol")

// Peer message IDs (BEP-0003), for the non-bencoded single-byte messages.
const (
	msgChoke         = 0
	msgUnchoke       = 1
	msgInterested    = 2
	msgNotInterested = 3
	msgRequest       = 4
	msgPiece         = 5
	msgCancel        = 6
	msgNoPort        = 7
	msgHave          = 8
	msgBitfield      = 9
	msgPort          = 10
	msgExtended      = 20
)

// Message is a decoded peer protocol message.
type Message struct {
	Type byte
	// For have: the piece index the peer has.
	PieceIndex int
	// For request / piece.
	Begin  int
	Length int
	// For piece: the piece data.
	Data []byte
	// For bitfield: the raw bitfield bytes.
	Bitfield []byte
}

// PeerConn is a single peer connection: the handshake and the pieces it can
// supply. The real implementation speaks the BEP-0003/0010 TCP protocol over an
// io.ReadWriteCloser; tests use an in-memory net.Pipe (contracts §4, PeerConn
// row).
type PeerConn interface {
	// Handshake performs the pstr/info_hash/peer_id exchange and records the
	// pieces the peer advertises via its bitfield.
	Handshake(ctx context.Context) error
	// Have returns the pieces the peer holds, from its bitfield.
	Have() []bool
	// FetchPiece requests piece index and returns its bytes.
	FetchPiece(ctx context.Context, index int, length int64) ([]byte, error)
	// Close ends the connection.
	Close() error
}

// peerConn is the real PeerConn over a ReadWriteCloser.
type peerConn struct {
	stream    io.ReadWriteCloser
	infoHash  [20]byte
	peerID    [20]byte
	handshake bool
	deadline  time.Duration

	mu   sync.Mutex
	have []bool
	// pending pieces awaiting a response.
	pending map[int]chan []byte
}

// NewPeerConn creates a peerConn over stream for the given info hash and peer id.
func NewPeerConn(stream io.ReadWriteCloser, infoHash, peerID [20]byte) *peerConn {
	return &peerConn{
		stream:   stream,
		infoHash: infoHash,
		peerID:   peerID,
		deadline: 30 * time.Second,
		pending:  map[int]chan []byte{},
	}
}

// Handshake writes and reads the peer handshake and captures the peer's bitfield.
func (p *peerConn) Handshake(ctx context.Context) error {
	if err := p.writeHandshake(); err != nil {
		return err
	}
	peerInfo, err := p.readHandshake(ctx)
	if err != nil {
		return err
	}
	if peerInfo != p.infoHash {
		return fmt.Errorf("bittorrent: peer info hash mismatch")
	}
	p.handshake = true
	p.readBitfield(ctx)
	return nil
}

// Have returns the peer's advertised pieces.
func (p *peerConn) Have() []bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]bool, len(p.have))
	copy(out, p.have)
	return out
}

// FetchPiece requests a piece and blocks for its data (one request at a time).
func (p *peerConn) FetchPiece(ctx context.Context, index int, length int64) ([]byte, error) {
	ch := make(chan []byte, 1)
	p.mu.Lock()
	p.pending[index] = ch
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.pending, index)
		p.mu.Unlock()
	}()

	req := Message{Type: msgRequest, PieceIndex: index, Begin: 0, Length: int(length)}
	if err := p.writeMessage(ctx, req); err != nil {
		return nil, err
	}

	// Read messages until the matching piece arrives or the context is done.
	for {
		msg, err := p.readMessage(ctx)
		if err != nil {
			return nil, err
		}
		if msg.Type == msgPiece && msg.PieceIndex == index {
			return msg.Data, nil
		}
	}
}

// readBitfield consumes messages until a bitfield is seen, storing the have-set.
func (p *peerConn) readBitfield(ctx context.Context) {
	for {
		msg, err := p.readMessage(ctx)
		if err != nil {
			return // no bitfield yet; fetches will re-read
		}
		if msg.Type == msgBitfield {
			p.setHave(msg.Bitfield)
			return
		}
	}
}

func (p *peerConn) setHave(bits []byte) {
	count := len(bits) * 8
	have := make([]bool, count)
	for i := 0; i < count; i++ {
		// Big-endian bitfield: piece 0 is the most-significant bit of byte 0.
		have[i] = bits[i/8]&(1<<uint(7-i%8)) != 0
	}
	p.mu.Lock()
	p.have = have
	p.mu.Unlock()
}

// Close ends the connection.
func (p *peerConn) Close() error {
	return p.stream.Close()
}

// --- wire framing -----------------------------------------------------------

func (p *peerConn) writeHandshake() error {
	// 1 + len(pstr) + 8 reserved + 20 info_hash + 20 peer_id.
	buf := make([]byte, 0, 68)
	buf = append(buf, byte(len(pstr)))
	buf = append(buf, pstr...)
	buf = append(buf, make([]byte, 8)...)
	buf = append(buf, p.infoHash[:]...)
	buf = append(buf, p.peerID[:]...)
	_, err := p.writeAll(p.deadlineOrDefault(), buf)
	return err
}

func (p *peerConn) readHandshake(ctx context.Context) ([20]byte, error) {
	buf, err := p.readN(p.deadlineOrDefault(), 68)
	if err != nil {
		return [20]byte{}, err
	}
	// Skip 1 + len(pstr) + 8 reserved = 68-40 = 28 bytes; info hash is next.
	info := [20]byte{}
	copy(info[:], buf[28:48])
	return info, nil
}

func (p *peerConn) writeMessage(ctx context.Context, m Message) error {
	body := encodeMessage(m)
	return p.writeMessageBody(ctx, body)
}

func (p *peerConn) writeMessageBody(ctx context.Context, body []byte) error {
	if len(body) == 0 {
		// Length-prefixed empty messages (choke/unchoke/interested).
		prefix := make([]byte, 4)
		_, err := p.writeAll(p.deadlineOrDefault(), prefix)
		return err
	}
	prefix := make([]byte, 4)
	binary.BigEndian.PutUint32(prefix, uint32(len(body)))
	buf := append(prefix, body...)
	_, err := p.writeAll(p.deadlineOrDefault(), buf)
	return err
}

func (p *peerConn) readMessage(ctx context.Context) (Message, error) {
	prefix, err := p.readN(p.deadlineOrDefault(), 4)
	if err != nil {
		return Message{}, err
	}
	length := binary.BigEndian.Uint32(prefix)
	if length == 0 {
		return Message{Type: msgChoke}, nil
	}
	body, err := p.readN(p.deadlineOrDefault(), int(length))
	if err != nil {
		return Message{}, err
	}
	return decodeMessage(body)
}

// encodeMessage encodes a bencoded-body message (have/request/piece/bitfield).
func encodeMessage(m Message) []byte {
	var dict *torrent.BencodeDict
	switch m.Type {
	case msgHave:
		dict = bencodeDict("piece_index", int64(m.PieceIndex))
	case msgRequest:
		dict = bencodeDict(
			"index", int64(m.PieceIndex),
			"begin", int64(m.Begin),
			"length", int64(m.Length),
		)
	case msgPiece:
		dict = bencodeDict(
			"index", int64(m.PieceIndex),
			"begin", int64(m.Begin),
			"data", m.Data,
		)
	case msgBitfield:
		dict = bencodeDict("bitfield", m.Bitfield)
	default:
		// Single-byte, non-bencoded messages: the message ID is the body.
		return []byte{m.Type}
	}
	return append([]byte{m.Type}, torrent.EncodeBencode(dict)...)
}

// decodeMessage decodes a message body, handling both the single-byte messages
// and the bencoded-dict messages.
func decodeMessage(body []byte) (Message, error) {
	if len(body) == 0 {
		return Message{Type: msgChoke}, nil
	}
	id := body[0]
	// The bencoded messages are have(8)/request(4)/piece(5)/bitfield(9); they
	// carry a 'd' dictionary after the id.
	if len(body) >= 2 && body[1] == 'd' {
		root, err := torrent.DecodeBencode(body[1:])
		if err != nil {
			return Message{}, err
		}
		dict, ok := root.(*torrent.BencodeDict)
		if !ok {
			return Message{}, fmt.Errorf("bittorrent: message body is not a dict")
		}
		switch id {
		case msgHave:
			return Message{Type: id, PieceIndex: int(dict.GetInt64("piece_index"))}, nil
		case msgRequest:
			return Message{
				Type:       id,
				PieceIndex: int(dict.GetInt64("index")),
				Begin:      int(dict.GetInt64("begin")),
				Length:     int(dict.GetInt64("length")),
			}, nil
		case msgPiece:
			var data []byte
			if bs, ok := dict.Get("data").(torrent.BencodeBytes); ok {
				data = []byte(bs)
			}
			return Message{
				Type:       id,
				PieceIndex: int(dict.GetInt64("index")),
				Begin:      int(dict.GetInt64("begin")),
				Data:       data,
			}, nil
		case msgBitfield:
			var bits []byte
			if bs, ok := dict.Get("bitfield").(torrent.BencodeBytes); ok {
				bits = []byte(bs)
			}
			return Message{Type: id, Bitfield: bits}, nil
		}
	}
	// Single-byte message.
	return Message{Type: id}, nil
}

func (p *peerConn) deadlineOrDefault() time.Duration {
	if p.deadline > 0 {
		return p.deadline
	}
	return 30 * time.Second
}

// deadlineSetter is implemented by net.Conn (TCP and net.Pipe) for I/O timeouts.
type deadlineSetter interface {
	SetReadDeadline(time.Time) error
	SetWriteDeadline(time.Time) error
}

func (p *peerConn) writeAll(dl time.Duration, b []byte) (int, error) {
	if s, ok := p.stream.(deadlineSetter); ok {
		_ = s.SetWriteDeadline(time.Now().Add(dl))
	}
	total := 0
	for total < len(b) {
		n, err := p.stream.Write(b[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func (p *peerConn) readN(dl time.Duration, n int) ([]byte, error) {
	if s, ok := p.stream.(deadlineSetter); ok {
		_ = s.SetReadDeadline(time.Now().Add(dl))
	}
	buf := make([]byte, n)
	_, err := io.ReadFull(p.stream, buf)
	return buf, err
}

// NewDialerConn dials a TCP peer and returns a peerConn over it.
func NewDialerConn(addr string, infoHash, peerID [20]byte) (*peerConn, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	return NewPeerConn(conn, infoHash, peerID), nil
}

// bencodeDict builds a bencoded dictionary from alternating key/value pairs.
// int64 values become BencodeInt, []byte become BencodeBytes, strings become
// BencodeBytes.
func bencodeDict(pairs ...any) *torrent.BencodeDict {
	d := &torrent.BencodeDict{}
	for i := 0; i+1 < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			continue
		}
		switch v := pairs[i+1].(type) {
		case int64:
			d.Values = append(d.Values, torrent.BencodeInt(v))
		case []byte:
			d.Values = append(d.Values, torrent.BencodeBytes(v))
		case string:
			d.Values = append(d.Values, torrent.BencodeBytes([]byte(v)))
		}
		d.Keys = append(d.Keys, key)
	}
	return d
}
