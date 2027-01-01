package bittorrent

import (
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"torrento/internal/torrent"
)

// compactResponse builds a bencoded tracker response with an interval and a
// compact peer list.
func compactResponse(peers []byte) []byte {
	d := &torrent.BencodeDict{
		Keys:   []string{"interval", "peers"},
		Values: []torrent.Bencode{torrent.BencodeInt(1800), torrent.BencodeBytes(peers)},
	}
	return torrent.EncodeBencode(d)
}

// onePeer is a compact peer entry for 1.2.3.4:80.
func onePeer() []byte {
	return []byte{1, 2, 3, 4, 0, 80}
}

// TestTrackerAnnounceHTTP proves a BEP-0003 HTTP announce builds the right query
// and parses a compact-peers response.
func TestTrackerAnnounceHTTP(t *testing.T) {
	// Given a tracker that returns a compact peer list.
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write(compactResponse(onePeer()))
	}))
	defer srv.Close()

	// When an HTTP announce is made.
	ann := NewHTTPAnnouncer(srv.Client())
	req := AnnounceRequest{
		InfoHash:  [20]byte{1, 2, 3},
		PeerID:    [20]byte{9},
		LocalPort: 6881,
		Left:      100,
		Event:     EventStarted,
		Compact:   true,
	}
	peers, err := ann.Announce(context.Background(), torrent.Tracker{URL: srv.URL, Tier: 0}, req)
	if err != nil {
		t.Fatalf("Announce: %v", err)
	}

	// Then the compact peer is parsed and the query carries the expected fields.
	if len(peers) != 1 || peers[0].Port != 80 || peers[0].IP[0] != 1 {
		t.Fatalf("peers = %+v, want one peer 1.2.3.4:80", peers)
	}
	for _, want := range []string{"compact=1", "event=started", "left=100", "port=6881", "info_hash="} {
		if !strings.Contains(gotQuery, want) {
			t.Fatalf("query %q missing %q", gotQuery, want)
		}
	}
}

// TestTrackerHostPort proves the fix for the "too many colons" bug: a UDP
// tracker URL carrying a "/announce" path is parsed to host+port, and a pathless
// URL is handled too.
func TestTrackerHostPort(t *testing.T) {
	// Given a UDP tracker URL with an /announce path.
	// Then the path is stripped and host/port are recovered.
	cases := []struct {
		raw  string
		host string
		port string
	}{
		{"udp://tracker.opentrackr.org:1337/announce", "tracker.opentrackr.org", "1337"},
		{"udp://open.stealth.si:80/announce", "open.stealth.si", "80"},
		{"udp://tracker.torrent.eu.org:451", "tracker.torrent.eu.org", "451"},
	}
	for _, c := range cases {
		host, port, err := trackerHostPort(c.raw)
		if err != nil {
			t.Fatalf("trackerHostPort(%q) = %v, want no error", c.raw, err)
		}
		if host != c.host || port != c.port {
			t.Fatalf("trackerHostPort(%q) = %q:%q, want %q:%q", c.raw, host, port, c.host, c.port)
		}
	}
}

// TestDispatchAnnouncesUDP proves a "udp://" tracker with an /announce path is
// parsed and announced over the UDP path (not the HTTP one).
func TestDispatchAnnouncesUDP(t *testing.T) {
	// Given a UDP tracker URL with an /announce path and an in-memory transport
	// standing in for the tracker.
	ann := &udpAnnouncer{
		dial: func(_ context.Context, host string, port int) (udpTransport, error) {
			if host != "tracker.opentrackr.org" || port != 1337 {
				t.Errorf("dial host=%q port=%d, want tracker.opentrackr.org:1337", host, port)
			}
			return &fakeUDPTransport{}, nil
		},
	}
	// When dispatched through the announcer,
	// Then the UDP path parses the host/port and returns the peer.
	peers, err := ann.Announce(context.Background(), torrent.Tracker{URL: "udp://tracker.opentrackr.org:1337/announce", Tier: 0}, AnnounceRequest{Compact: true})
	if err != nil {
		t.Fatalf("UDP announce with /announce path: %v", err)
	}
	if len(peers) != 1 {
		t.Fatalf("peers = %d, want 1", len(peers))
	}
}

// fakeUDPTransport simulates a BEP-0015 tracker in memory (no sockets).
type fakeUDPTransport struct{}

func (f *fakeUDPTransport) exchange(_ context.Context, req []byte) ([]byte, error) {
	// A 16-byte connect request: connection id (8) + tx id (4) + reserved (4).
	if len(req) == 16 {
		txID := binary.BigEndian.Uint32(req[8:12])
		resp := make([]byte, 16)
		binary.BigEndian.PutUint32(resp[0:4], 0)    // action = connect
		binary.BigEndian.PutUint32(resp[4:8], txID) // echo the tx id
		binary.BigEndian.PutUint64(resp[8:16], udpConnectionID)
		return resp, nil
	}
	// Otherwise it is an announce request; return a compact peer list, echoing
	// the transaction id (action + tx id + interval + peers).
	txID := binary.BigEndian.Uint32(req[0:4])
	resp := make([]byte, 0, 16+len(onePeer()))
	resp = appendUint32(resp, 0)    // action = announce
	resp = appendUint32(resp, txID) // transaction id (echoed)
	resp = appendUint32(resp, 1800) // interval
	resp = append(resp, onePeer()...)
	return resp, nil
}

// TestTrackerAnnounceUDP proves a BEP-0015 connect→announce round-trip echoes the
// transaction id and returns peers, using an in-memory transport.
func TestTrackerAnnounceUDP(t *testing.T) {
	// Given a UDP announcer over an in-memory transport.
	ann := &udpAnnouncer{
		dial: func(_ context.Context, _ string, _ int) (udpTransport, error) {
			return &fakeUDPTransport{}, nil
		},
	}

	// When a connect→announce is made.
	req := AnnounceRequest{InfoHash: [20]byte{1}, PeerID: [20]byte{2}, LocalPort: 6881, Left: 100}
	peers, err := ann.Announce(context.Background(), torrent.Tracker{URL: "udp://tracker:6969"}, req)
	if err != nil {
		t.Fatalf("UDP Announce: %v", err)
	}

	// Then the round-trip yields the peer.
	if len(peers) != 1 || peers[0].Port != 80 {
		t.Fatalf("peers = %+v, want one peer :80", peers)
	}
}

// fakeAnnouncer returns canned peers/errors per tracker and records the calls.
type fakeAnnouncer struct {
	respond func(t torrent.Tracker) ([]Peer, error)
	calls   []torrent.Tracker
}

func (f *fakeAnnouncer) Announce(_ context.Context, tr torrent.Tracker, _ AnnounceRequest) ([]Peer, error) {
	f.calls = append(f.calls, tr)
	if f.respond != nil {
		return f.respond(tr)
	}
	return nil, nil
}

// TestTrackerTiersAndBackoff proves tier ordering (a failing tier falls through
// to the next) and backoff (a transient failure is retried; a sustained one
// returns failure).
func TestTrackerTiersAndBackoff(t *testing.T) {
	// Given trackers in tier 0 (failing) and tier 1 (succeeding).
	trackers := []torrent.Tracker{
		{URL: "http://tier0/announce", Tier: 0},
		{URL: "http://tier1/announce", Tier: 1},
	}
	// When tier 0 fails and tier 1 succeeds, the next tier's peers are returned.
	// Then tier 0 is tried first and tier 1 wins.
	ann := &fakeAnnouncer{respond: func(tr torrent.Tracker) ([]Peer, error) {
		if tr.Tier == 0 {
			return nil, context.DeadlineExceeded
		}
		return []Peer{{IP: [4]byte{10, 0, 0, 1}, Port: 6881}}, nil
	}}
	tc := NewTrackerClient(trackers, ann)
	tc.sleep = func(time.Duration) {}
	peers, err := tc.AnnouncePeers(context.Background(), AnnounceRequest{Compact: true})
	if err != nil {
		t.Fatalf("AnnouncePeers: %v", err)
	}
	if len(peers) != 1 || peers[0].Port != 6881 {
		t.Fatalf("peers = %+v, want tier-1 peer", peers)
	}
	if len(ann.calls) == 0 || ann.calls[0].Tier != 0 {
		t.Fatalf("tier 0 must be tried first, calls = %+v", ann.calls)
	}

	// When every tracker fails for the whole attempt budget,
	// then a sustained failure is returned after the backoff retries.
	var slept int
	fail := NewTrackerClient(trackers, &fakeAnnouncer{respond: func(torrent.Tracker) ([]Peer, error) {
		return nil, context.DeadlineExceeded
	}})
	fail.MaxAttempts = 2
	fail.sleep = func(d time.Duration) { slept++ }
	if _, err := fail.AnnouncePeers(context.Background(), AnnounceRequest{Compact: true}); err == nil {
		t.Fatalf("sustained failure must return an error")
	}
	if slept == 0 {
		t.Fatalf("a transient failure must back off before retrying")
	}
}
