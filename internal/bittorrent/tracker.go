package bittorrent

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"torrento/internal/torrent"
)

// Default announce backoff bounds, used when a TrackerClient leaves them unset.
const (
	defaultInitialBackoff = 30 * time.Second
	defaultMaxBackoff     = 30 * time.Minute
	defaultMaxAttempts    = 1
)

// udpTransport sends a bencoded datagram to a tracker and returns the response.
// It is the injectable seam that lets the UDP announcer be tested with an
// in-memory double instead of real sockets (contracts §4).
type udpTransport interface {
	exchange(ctx context.Context, req []byte) ([]byte, error)
}

// httpAnnouncer is the Announcer over HTTP (BEP-0003). It builds the announce
// query and parses a compact-peers response. The http.Client is injectable so
// the suite points it at an in-process server.
type httpAnnouncer struct {
	client *http.Client
}

// NewHTTPAnnouncer returns an HTTP announcer; a nil client uses http.DefaultClient.
func NewHTTPAnnouncer(client *http.Client) *httpAnnouncer {
	if client == nil {
		client = http.DefaultClient
	}
	return &httpAnnouncer{client: client}
}

// Announce performs a single HTTP tracker announce and returns its compact peers.
func (a *httpAnnouncer) Announce(ctx context.Context, tracker torrent.Tracker, req AnnounceRequest) ([]Peer, error) {
	u := joinTrackerURL(tracker.URL, buildAnnounceQuery(tracker, req))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("bittorrent: build announce request: %w", err)
	}
	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("bittorrent: tracker announce: %w", err)
	}
	defer resp.Body.Close()
	dec := readAllCapped(resp)
	return parseCompactPeers(dec.peers)
}

// joinTrackerURL appends the query to a tracker URL, using "?" when the URL
// carries no query and "&" when it already does.
func joinTrackerURL(url, query string) string {
	if query == "" {
		return url
	}
	if strings.Contains(url, "?") {
		return url + "&" + query
	}
	return url + "?" + query
}

// trackerHostPort extracts the host and port from a UDP tracker URL, stripping
// the scheme and any path such as "/announce". BEP-0015 tracker URLs commonly
// carry a path that net.SplitHostPort would otherwise reject with "too many
// colons in address".
func trackerHostPort(rawURL string) (string, string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", err
	}
	host, port, err := net.SplitHostPort(u.Host)
	if err != nil {
		return "", "", fmt.Errorf("bad host:port in %q: %w", rawURL, err)
	}
	return host, port, nil
}

// udpAnnouncer is the Announcer over UDP (BEP-0015): connect, then announce.
// The transport is injectable so the suite runs against an in-memory double.
type udpAnnouncer struct {
	// dial returns a transport to the tracker host:port. nil uses net.DialUDP.
	dial func(ctx context.Context, host string, port int) (udpTransport, error)
}

// NewUDPAnnouncer returns a UDP announcer using real sockets.
func NewUDPAnnouncer() *udpAnnouncer {
	return &udpAnnouncer{dial: defaultUDPDial}
}

// Announce performs a BEP-0015 connect→announce round-trip and returns peers.
func (a *udpAnnouncer) Announce(ctx context.Context, tracker torrent.Tracker, req AnnounceRequest) ([]Peer, error) {
	host, portStr, err := trackerHostPort(tracker.URL)
	if err != nil {
		return nil, fmt.Errorf("bittorrent: bad udp tracker %q: %w", tracker.URL, err)
	}
	port, err := net.LookupPort("udp", portStr)
	if err != nil {
		return nil, fmt.Errorf("bittorrent: udp tracker port: %w", err)
	}
	dial := a.dial
	if dial == nil {
		dial = defaultUDPDial
	}
	tr, err := dial(ctx, host, port)
	if err != nil {
		return nil, fmt.Errorf("bittorrent: udp dial: %w", err)
	}

	// Step 1: connect.
	txID := uint32(0)
	connResp, err := tr.exchange(ctx, encodeConnect(txID))
	if err != nil {
		return nil, fmt.Errorf("bittorrent: udp connect: %w", err)
	}
	if err := decodeConnect(connResp, &txID); err != nil {
		return nil, err
	}

	// Step 2: announce (echoing the transaction id is implied by the response).
	annResp, err := tr.exchange(ctx, encodeAnnounce(txID, req))
	if err != nil {
		return nil, fmt.Errorf("bittorrent: udp announce: %w", err)
	}
	peers, err := decodeAnnounce(annResp)
	if err != nil {
		return nil, err
	}
	return peers, nil
}

// dispatchAnnouncer routes an announce to HTTP or UDP by the tracker scheme.
type dispatchAnnouncer struct {
	http *httpAnnouncer
	udp  *udpAnnouncer
}

// NewAnnouncer returns an Announcer that dispatches by URL scheme.
func NewAnnouncer() Announcer {
	return &dispatchAnnouncer{http: NewHTTPAnnouncer(nil), udp: NewUDPAnnouncer()}
}

// Announce dispatches by scheme.
func (d *dispatchAnnouncer) Announce(ctx context.Context, tracker torrent.Tracker, req AnnounceRequest) ([]Peer, error) {
	if strings.HasPrefix(tracker.URL, "udp:") || strings.HasPrefix(tracker.URL, "udp+") {
		return d.udp.Announce(ctx, tracker, req)
	}
	return d.http.Announce(ctx, tracker, req)
}

// TrackerClient announces to a torrent's trackers in tier order with retry and
// exponential backoff. One bad tracker does not fail the torrent: on a transient
// failure the next tier (then the whole cycle) is tried, and only a sustained
// failure (all tiers fail for MaxAttempts) returns an error (FR-010/FR-017).
type TrackerClient struct {
	Trackers    []torrent.Tracker
	Announcer   Announcer
	Initial     time.Duration
	MaxBackoff  time.Duration
	MaxAttempts int
	// sleep is the backoff sleeper; injectable so the suite runs deterministically.
	sleep func(time.Duration)
}

// NewTrackerClient returns a TrackerClient over the given trackers and announcer.
func NewTrackerClient(trackers []torrent.Tracker, a Announcer) *TrackerClient {
	return &TrackerClient{
		Trackers:    trackers,
		Announcer:   a,
		Initial:     defaultInitialBackoff,
		MaxBackoff:  defaultMaxBackoff,
		MaxAttempts: defaultMaxAttempts,
		sleep:       time.Sleep,
	}
}

// ForTorrent returns a copy of this client that announces to the given trackers,
// reusing the same protocol announcer and backoff configuration. The base client
// (constructed with no trackers) is a template; each torrent announces to its own
// trackers via a per-torrent client, so one torrent's tracker list never leaks
// into another's (FR-010).
func (tc *TrackerClient) ForTorrent(trackers []torrent.Tracker) *TrackerClient {
	return &TrackerClient{
		Trackers:    trackers,
		Announcer:   tc.Announcer,
		Initial:     tc.Initial,
		MaxBackoff:  tc.MaxBackoff,
		MaxAttempts: tc.MaxAttempts,
		sleep:       tc.sleep,
	}
}

// tiers groups the trackers by their Tier field, ascending, so tier 0 (the
// single announce) is tried first, then the announce-list tiers in order.
func (tc *TrackerClient) tiers() [][]torrent.Tracker {
	byTier := map[int][]torrent.Tracker{}
	var order []int
	for _, t := range tc.Trackers {
		if _, ok := byTier[t.Tier]; !ok {
			order = append(order, t.Tier)
		}
		byTier[t.Tier] = append(byTier[t.Tier], t)
	}
	out := make([][]torrent.Tracker, 0, len(order))
	for _, tier := range order {
		out = append(out, byTier[tier])
	}
	return out
}

// AnnouncePeers tries each tier in order; a tier that yields peers is returned.
// On a transient failure it backs off and retries the whole cycle up to
// MaxAttempts, then returns a sustained-failure error (FR-010).
func (tc *TrackerClient) AnnouncePeers(ctx context.Context, req AnnounceRequest) ([]Peer, error) {
	if tc.Announcer == nil {
		return nil, errors.New("bittorrent: tracker client has no announcer")
	}
	tiers := tc.tiers()
	if len(tiers) == 0 {
		return nil, ErrNoSource
	}
	maxAttempts := tc.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}

	var lastErr error
	backoff := tc.Initial
	if backoff <= 0 {
		backoff = defaultInitialBackoff
	}
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			tc.sleep(backoff)
			backoff *= 2
			if tc.MaxBackoff > 0 && backoff > tc.MaxBackoff {
				backoff = tc.MaxBackoff
			}
		}
		// Walk the tiers; a non-empty peer list from any tracker wins.
		for _, tier := range tiers {
			for _, tracker := range tier {
				peers, err := tc.Announcer.Announce(ctx, tracker, req)
				if err != nil {
					lastErr = err
					continue // try the next tracker / tier
				}
				if len(peers) > 0 {
					return peers, nil
				}
				// No peers yet, but the announce succeeded: keep trying.
			}
		}
		lastErr = errors.New("bittorrent: no peers from any tracker")
	}
	if lastErr == nil {
		lastErr = errors.New("bittorrent: no peers from any tracker")
	}
	return nil, lastErr
}

// --- HTTP query building & peer parsing -------------------------------------

// buildAnnounceQuery builds the BEP-0003 announce query string (without the
// leading "?"). info_hash and peer_id are percent-escaped raw 20-byte values.
func buildAnnounceQuery(tracker torrent.Tracker, req AnnounceRequest) string {
	params := url.Values{}
	params.Set("info_hash", escapedBytes(req.InfoHash[:]))
	params.Set("peer_id", escapedBytes(req.PeerID[:]))
	params.Set("port", strconv.Itoa(int(req.LocalPort)))
	params.Set("uploaded", strconv.Itoa(int(req.Uploaded)))
	params.Set("downloaded", strconv.Itoa(int(req.Downloaded)))
	params.Set("left", strconv.Itoa(int(req.Left)))
	if req.Event != EventNone {
		params.Set("event", string(req.Event))
	}
	if req.Compact {
		params.Set("compact", "1")
	}
	return params.Encode()
}

// escapedBytes percent-encodes a raw byte slice as a tracker URL component.
func escapedBytes(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		// Unreserved characters are emitted verbatim.
		if isUnreserved(c) {
			sb.WriteByte(c)
			continue
		}
		// Hex-escape everything else.
		fmt.Fprintf(&sb, "%%%02X", c)
	}
	return sb.String()
}

func isUnreserved(c byte) bool {
	switch {
	case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		return true
	case c == '-', c == '_', c == '.', c == '~':
		return true
	default:
		return false
	}
}

// parseCompactPeers decodes a bencoded compact peer list: 6 bytes per peer
// (4-byte IPv4 big-endian + 2-byte port big-endian).
func parseCompactPeers(raw []byte) ([]Peer, error) {
	if len(raw)%6 != 0 {
		return nil, fmt.Errorf("bittorrent: compact peers length %d is not a multiple of 6", len(raw))
	}
	peers := make([]Peer, 0, len(raw)/6)
	for i := 0; i+6 <= len(raw); i += 6 {
		var p Peer
		copy(p.IP[:], raw[i:i+4])
		p.Port = int(binary.BigEndian.Uint16(raw[i+4 : i+6]))
		peers = append(peers, p)
	}
	return peers, nil
}

// decodeBencodeField returns the byte-string value of a top-level field named
// key from a bencoded tracker response, reusing the project's bencode codec.
func decodeBencodeField(data []byte, key string) ([]byte, error) {
	root, err := torrent.DecodeBencode(data)
	if err != nil {
		return nil, fmt.Errorf("bittorrent: decode tracker response: %w", err)
	}
	dict, ok := root.(*torrent.BencodeDict)
	if !ok {
		return nil, fmt.Errorf("bittorrent: tracker response is not a dict")
	}
	val := dict.Get(key)
	if val == nil {
		return nil, fmt.Errorf("bittorrent: response missing %q", key)
	}
	bs, ok := val.(torrent.BencodeBytes)
	if !ok {
		return nil, fmt.Errorf("bittorrent: field %q is not a byte string", key)
	}
	return []byte(bs), nil
}

// readAllCapped reads a bounded HTTP body and locates its "peers" field.
func readAllCapped(resp *http.Response) struct {
	peers []byte
} {
	// Tracker responses are tiny; cap generously.
	var buf []byte
	for read := 0; read < 4*1024*1024; {
		chunk := make([]byte, 32*1024)
		n, err := resp.Body.Read(chunk)
		if n > 0 {
			buf = append(buf, chunk[:n]...)
			read += n
		}
		if err != nil {
			break
		}
	}
	peers, _ := decodeBencodeField(buf, "peers")
	return struct{ peers []byte }{peers: peers}
}
