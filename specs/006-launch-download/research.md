# Research: Launch Torrent Download (006-launch-download)

Phase 0 output. All Technical Context unknowns from `plan.md` are resolved below, plus the
design decisions the feature forces. Format per artifact: **Decision / Rationale /
Alternatives considered**. The single decision that touches the constitution (V) is D1 and
is flagged for user confirmation before `/speckit.tasks`.

## D1 — Build the engine zero-dependency (FLAGGED: library route needs an amendment)

- **Decision**: Build a minimal **v1 BitTorrent client from the Go standard library plus
  the existing `internal/torrent/bencode.go` codec**. Add **no** new external dependency.
- **Rationale**:
  - Constitution **V (Minimal Dependencies)** forbids a new major framework/runtime
    library without an amendment. The de-facto Go BitTorrent library
    (`github.com/anacrolix/torrent`) is exactly such a library.
  - The project has a **consistent zero-dependency direction**: feature 005 explicitly
    *rejected* `bencode-go` in favor of the in-repo codec (its research D1). Reusing that
    direction for the engine is the coherent choice and keeps the binding/dependency story
    stable.
  - The required surface is small enough to be feasible without a library:
    - **Tracker announce** is an HTTP GET (or a BEP-0015 UDP packet) with a bencoded
      query and a bencoded response — `net/http` + the bencode codec.
    - **Peer protocol** is a length-prefixed stream of bencoded messages
      (`handshake`, `bitfield`, `request`, `piece`, `choke`, `interested`, …) plus the
      BEP-0010 extended handshake — TCP + the bencode codec.
    - **Verification** is SHA-1 per piece against `info.pieces` (`crypto/sha1`).
    - **Assembly** is plain file I/O (`.part` → atomic rename).
- **Rationale (governance)**: a BitTorrent library would cut a large amount of code, so
  this decision is **genuinely trade-off-bound**, not obvious. The library route is the
  strong *practical* alternative; the zero-dep route is the *constitution-consistent* one.
  This plan proceeds on zero-dep and **flags the choice for the user to confirm** before
  `/speckit.tasks`; if the library route is chosen it requires a **Constitution V
  amendment** (written change + version bump + dated record).
- **Alternatives considered**:
  - *Adopt `github.com/anacrolix/torrent`* — lowest effort, battle-tested, but a new
    major dependency that **violates V** and would bring its own event loop / client type
    into the architecture, displacing the `download`/`bittorrent` design here. Rejected
    under the current constitution; viable only via an amendment.
  - *A narrower subset (announce + HTTP/peer but no verification/assembly)* — rejected:
    the spec (and the 2026-12-31 clarification) scopes this to a **full end-to-end**
    download, so a partial engine does not satisfy FR-002/FR-020.
  - *Hand-roll a richer bencode codec* — unnecessary; the existing codec covers the
    message set.

## D2 — Concurrency model: a bounded scheduler over independent per-torrent goroutines

- **Decision**: a `DownloadManager` (new `internal/domain/download/`) owns (a) the
  configurable global cap, (b) an ordered waiting list (`Queued`, oldest-first by
  `CreatedAt`), and (c) the set of active downloads. Launching a torrent starts an
  independent goroutine (its `ActiveDownload`); finishing/failing/stopping frees the slot
  and the manager promotes the next waiting torrent.
- **Rationale**:
  - **FR-004 (independence)** falls out of "one goroutine per active download with a
    contained failure domain" — a torrent's failure/removal/pause cannot touch another's
    goroutine.
  - **FR-005/FR-006 (parallel + capped)** fall out of "start only while `active < cap`."
  - **FR-007 (oldest-first promotion)** is the natural policy for the waiting list.
  - **FR-011 (clean stop, free slot)** is a single `Stop(id)` that cancels that download's
    context and releases its slot.
  - Keeping the scheduler in its own package (like `torrentmeta` is distinct from queue
    items) keeps queue *state* and download *concurrency* separately testable.
- **Alternatives considered**:
  - *A fixed worker pool that pulls from a channel* — viable and simple, but a
    channel-fed pool makes "pause frees a specific slot and resumes the same torrent"
    awkward; a manager with explicit Launch/Stop maps more directly onto FR-011/FR-016.
  - *Unbounded concurrency* — rejected: contradicts the user's explicit "concurrency well
    configured and managed" and FR-006; would open an unbounded number of connections.
  - *A cap on peer connections within a torrent* — out of scope (clarification, 2026-12-31;
    see D5).

## D3 — Download engine scope and build order (this is the largest feature)

- **Decision**: the engine implements a **minimal but complete v1 download**: tracker
  announce (HTTP + UDP) → peer connect + handshake → bitfield/have exchange → parallel
  piece requests → per-piece SHA-1 verify → assemble file(s) into the download folder
  (`.part` → atomic rename on completion). It is the natural **build order**:
  1. tracker announce (D1 protocol), 2. peer handshake + basic messages,
  3. piece request/verify, 4. file assembly + `.part`, 5. the concurrency scheduler
  (D2) wrapping 1–4.
- **Rationale**: this is the feature the prior specs repeatedly deferred ("a future
  feature can connect to trackers and download the files"). Honoring the
  2026-12-31 "full end-to-end" clarification (research D1 of the *clarify* step) means
  retrieve **and** verify **and** write, so the scope is necessarily large. Naming the
  build order keeps the tasks ordered so each slice is independently testable.
- **Alternatives considered**:
  - *Defer verification/assembly to a later feature* — rejected: the clarification
    scoped this feature to full end-to-end; FR-020 requires "Finished" only after all data
    is received **and verified**.
  - *Support web seeds fully* — partial: web seeds (HTTP range requests over
    `url-list`) are a reasonable extension point but are **secondary** to tracker+peer;
    they are a stretch item, not a gate (see D6 for the no-source rule).
  - *DHT / PEX* — out of scope for v1 minimal; trackers + web seeds suffice for the
    stated "reach the tracker and download" intent.

## D4 — Resume reuses already-received data via a `.part` re-check

- **Decision**: an active download writes to a per-torrent `.part` file in the download
  folder. On resume (after pause/retry/restart) the client **re-checks** the `.part`
  file: for each piece, verify the stored bytes against `info.pieces` and mark valid
  pieces as "have," skipping them. Only missing/invalid pieces are re-requested.
- **Rationale**:
  - **FR-021** (continue from partial, never discard) is satisfied directly: nothing is
    deleted on pause or restart, and valid pieces are not re-downloaded.
  - **FR-015** (restart ⇒ `Downloading` → `Paused`) is unchanged; the existing
    persistence already remaps `Downloading` to `Paused` on load, and a resume then
    re-checks the `.part` file.
  - A `.part` re-check needs **no extra on-disk piece map** (the `.part` bytes are the
    source of truth), keeping storage minimal (constitution I/V).
- **Alternatives considered**:
  - *Persist a separate piece-map file* — viable but redundant: the `.part` bytes already
    encode which pieces are present; a re-check is simpler and self-healing (a corrupted
    map cannot desync from the file).
  - *Start over on resume* — rejected: contradicts FR-021 and wastes bandwidth.
  - *Single-file vs multi-file* — the allocator (D3/`allocator.go`) handles both: one
    `.part` per torrent, renamed to the single `info.name` or split into the
    `info.files[]` layout on completion.

## D5 — Concurrency means the global active-download cap only

- **Decision**: "concurrency well configured and managed between the different downloads"
  is implemented **only** as the global cap on simultaneously active downloads plus
  oldest-first promotion. A cap on peer connections *within* a single torrent is out of
  scope.
- **Rationale**: this is the 2026-12-31 clarification (Q "concurrency scope" → global cap).
  It bounds system load (the user's explicit concern) while a single torrent still fetches
  its pieces in parallel across its peers (needed for prompt completion, D3).
- **Alternatives considered**:
  - *Per-torrent connection cap* — rejected by clarification; it is a tuning concern, not
    the stated "between the different downloads" concern.
  - *Both caps* — rejected: adds configuration surface (a second dial) the user did not
    ask for; can be a later feature.

## D6 — "No source to reach" = stay Queued + a clear, non-fatal indication (no schema change)

- **Decision**: a torrent with **no tracker and no web seed** is **not launched**; it
  remains in `Queued` (a non-downloading state) and the user is told why via a
  non-blocking toast on add. **No new queue status and no new `QueueItem` field** are
  introduced, so the `queue.json` contract (feature 004, v1) is **unchanged**.
- **Rationale**:
  - **FR-009** asks for "a clear non-downloading state with a clear indication." `Queued`
    is non-downloading; a toast is a clear, immediate indication (constitution III).
  - Reusing the existing 5 statuses keeps the row, the `queue.json` contract, and the
    generated binding unchanged — the smallest possible footprint (constitution I/V).
- **Alternatives considered**:
  - *A new `NoSource`/`Blocked` status* — rejected: it expands the 5-status invariant, the
    row renderer, and `queue.json` for a state that "Queued + a reason" already conveys.
  - *A new optional `Reason`/`Info` field on `QueueItem`* — viable for a *persistent*
    in-row reason, but a transient toast is sufficient for FR-009 and adds no binding or
    schema change; revisit if a persistent in-row reason is later wanted.

## D7 — The cap is persisted in a new `settings.json`, default 5

- **Decision**: add `internal/domain/settings/` (mirroring `torrentmeta/`) persisting
  `{"version":1,"maxActiveDownloads":N}` as `settings.json` in the config dir. Default
  `N = 5` (a named constant `DefaultMaxActiveDownloads`); validated `N ≥ 1`; the value
  persists across restart (FR-008).
- **Rationale**:
  - **FR-008** (configurable + sensible default + persists) is met by a dedicated store.
  - A **separate file** mirrors the project's per-concern persistence precedent
    (`queue.json` for items, `metadata.json` for metadata) and is the natural home for
    future settings (e.g. the download folder, currently in-memory); keeping `queue.json`
    focused avoids a schema bump.
  - **5** is a modest, responsiveness-preserving default (common in desktop clients); the
    user can raise/lower it (FR-008). The exact value is a planning detail, not a spec one.
- **Alternatives considered**:
  - *Store the cap inside `queue.json` (v2)* — viable and avoids a new file, but couples
    queue *state* with app *settings* and forces a queue-format bump; the dedicated
    `settings.json` keeps concerns clean.
  - *A larger default (e.g. 10/unlimited)* — rejected: "modest default that keeps the app
    responsive" (spec Assumptions) favours a conservative cap.

## D8 — Test strategy: BDD suites with the network behind interfaces

- **Decision**: one BDD suite (Given/When/Then) per main use case, per constitution VI,
  with **network I/O abstracted behind interfaces** (`Announcer`/`Tracker`, `PeerConn`,
  `PieceWriter`/allocator, `PieceSource`) so suites run against in-memory doubles:
  - **Concurrency/promotion** — `download/manager_test.go`: cap never exceeded;
    oldest-first promotion on finish/pause/remove; independence (one failure leaves others
    running).
  - **Tracker announce** — HTTP + UDP request/response build and parse, tier + backoff.
  - **Peer handshake + bitfield** — `bittorrent/peer_test.go`.
  - **Piece verify** — SHA-1 against `info.pieces`, good + bad piece.
  - **Assembly + resume** — `.part` allocate → verify → atomic rename; resume skips valid
    pieces.
  - **No-source** — a torrent with neither tracker nor web seed is not launched.
- **Rationale**: a real BitTorrent download is non-deterministic over real sockets, but
  the *logic* (concurrency, protocol framing, verification, promotion) is deterministic;
  hiding I/O behind interfaces keeps every BDD suite fast and flake-free, satisfying VI
  without non-BDD tests.
- **Alternatives considered**:
  - *End-to-end tests against a real tracker/peer* — rejected: flaky, slow, and not a BDD
    style; the logic is better proven with doubles.
  - *Unit-style tests* — not permitted by VI.

## D9 — Frontend: a cap control + two new bindings; progress already works

- **Decision**: add a small **ConcurrencyControl** on the main queue screen (near the
  download-folder bar) that raises/lowers the global cap, backed by two new Wails
  bindings `GetMaxActiveDownloads()` / `SetMaxActiveDownloads(n)`; persist via D7. **No
  new event is needed for progress** — the existing `queue:update` payload already carries
  `ProgressPercent`, and `QueueItemRow` already renders the bar and the 5 statuses.
- **Rationale**:
  - **FR-008** needs a user control; the main screen is the natural, single obvious home
    (constitution III). A small stepper/number input keeps cognitive load low.
  - **FR-003/FR-004 (live progress + parallel)** already have a path: the app feeds
    `queue:update` on progress; the row shows it. So the *only* new UI is the cap control.
- **Alternatives considered**:
  - *A dedicated settings screen* — rejected: the cap is one value; a separate screen
    contradicts "one obvious thing per screen" for a single setting.
  - *Keyboard-only / config-file cap* — rejected: FR-008 says "through a control on the
    main queue screen."

## Decision index

| ID | Decision | Constitution touch |
|----|----------|--------------------|
| D1 | Zero-dependency v1 engine (library route = amendment) | **V — flagged** |
| D2 | Bounded scheduler of independent per-torrent goroutines | II, I |
| D3 | Full end-to-end engine; phased build order | — |
| D4 | Resume via `.part` re-check | I, V |
| D5 | Concurrency = global cap only | — |
| D6 | No-source ⇒ stay Queued + toast; no schema change | I, V |
| D7 | Cap in new `settings.json`, default 5 | I, V |
| D8 | BDD suites; network behind interfaces | VI |
| D9 | Cap control + 2 bindings; progress already exists | III, IV |
