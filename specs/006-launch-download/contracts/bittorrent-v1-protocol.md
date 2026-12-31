# Contract: BitTorrent v1 Protocol (tracker + peer)

**Branch**: `006-launch-download` | **Date**: 2026-12-31

The **external interface** this feature implements: the v1 BitTorrent wire protocols the
download engine speaks to reach trackers and peers, and the abstraction boundaries that
keep the engine testable without real sockets (per [research.md D1/D8](../research.md)).
This is a *behavioral* contract (what the engine must do), not a file format.

## Scope

A **minimal, complete v1 download**: tracker announce → peer connect/handshake →
bitfield/have exchange → parallel piece requests → per-piece SHA-1 verify → assemble
file(s). Web seeds are a secondary input; DHT/PEX are out of scope. Per-connection caps
within a torrent are out of scope ([research.md D5](../research.md)).

## 1. Tracker announce

- **HTTP** (BEP-0003): `GET <announce>?info_hash=<raw 20 bytes>&peer_id=<raw 20
  bytes>&port=<int>&uploaded=0&downloaded=0&left=<int>&event=<none|started|completed|stopped>&compact=1`
  → response is a bencoded dict with `interval` and `peers` (compact peer list: 6 bytes/peer
  = 4-byte IPv4 + 2-byte port).
- **UDP** (BEP-0015): connect → announce over a bencoded UDP datagram (transaction id
  echoed), same fields/`peers` shape.
- **Tiering** (BEP-0012): `announce-list` tiers are tried in order; on failure the next
  tier (then the single `announce`) is tried, so one bad tracker does not fail the torrent
  (FR-009-adjacent, edge cases).
- **Backoff**: transient failures (no peers, timeout, bad response) are retried with
  increasing intervals (`interval`, then exponential backoff); only a **sustained** failure
  moves the torrent to `Failed` (FR-010, FR-017).
- **Event on completion**: `event=completed` is sent when a torrent finishes (FR-020).
- **No source**: empty `Trackers` **and** empty `WebSeeds` ⇒ the torrent is **not
  launched** (FR-009).

## 2. Peer connection (BEP-0010)

- **TCP** to each peer (IPv4 + port, or `udp:` peers handled per tracker response type).
- **Handshake**: `pstr` (`"BitTorrent protocol"`) + 8 reserved bytes + 20-byte
  `info_hash` + 20-byte `peer_id` → the peer's handshake.
- **Extended handshake**: exchange `client_name`, `bitfield` (which pieces the peer has),
  and `ut_pex`/`ut_metadata` are *accepted if present, not required*.
- **Messages** (length-prefixed, bencoded bodies): `choke`/`unchoke`, `interested`/
  `uninterested`, `have`, `bitfield`, `request`/`piece`/`cancel`, `port`. A minimum
  subset sufficient to fetch pieces in parallel across peers.
- **Concurrency within a torrent**: a torrent requests multiple pieces at once from its
  peers so it completes promptly (this is *not* the capped concern — the cap is global,
  D5).

## 3. Verification & assembly

- **Verify** each received piece: SHA-1 over the piece bytes must equal the matching 20-byte
  slice of `info.pieces`; a bad piece is re-requested (FR-020).
- **Assemble**: write verified pieces to a per-torrent `.part` file; on completion,
  **atomically rename** to the final `info.name` (single-file) or the `info.files[]`
  layout (multi-file) in the download folder (FR-002, FR-019, D4).
- **Resume**: on (re)start, re-check the `.part` against `info.pieces`; valid pieces are
  skipped (FR-021). No separate piece map is persisted.

## 4. Abstraction boundaries (testability, constitution VI)

The engine hides all network/IO behind interfaces so the BDD suites run against in-memory
doubles (D8):

| Interface | Responsibility | Real impl | Test double |
|-----------|----------------|-----------|------------|
| `Announcer` | `Announce(Tracker, event) ([]Peer, error)` | HTTP + UDP announce | returns canned peers |
| `PeerConn` | handshake + request/piece stream | TCP | in-memory pipe |
| `PieceWriter` | allocate `.part`, write a piece, verify, finalize | file I/O | in-memory buffer |
| `PieceSource` | produce a piece for a given request | peer `piece` messages | pre-seeded buffer |

With these in place, the concurrency, promotion, protocol-framing, and verification logic
are all deterministically BDD-testable ([research.md D8](../research.md)).

## Invariants

- **v1 only**: an `info.metainfo` (v2/hybrid) torrent never reaches the engine (rejected
  upstream, FR-011/feature 005).
- **Containment**: a tracker/peer/write failure affects only the owning torrent's
  `ActiveDownload`; other downloads continue (FR-004, FR-017).
- **Identity**: `info_hash`/`peer_id` are raw 20-byte values; the queue/metadata use the
  40-char hex form.
- **No new dependency**: HTTP (`net/http`), TCP/UDP (`net`), and SHA-1 (`crypto/sha1`)
  are all standard library; the bencoded messages use the existing `internal/torrent` codec
  (research D1).
