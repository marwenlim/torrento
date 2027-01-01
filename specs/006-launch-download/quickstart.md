# Quickstart: Launch Torrent Download (006-launch-download)

Phase 1 output. A **validation / run guide** only — it proves the feature works end-to-end
and points to the contracts and data model. Implementation lives in `tasks.md` and the
implementation phase; this file has no full code, no model/service/controller bodies, and
no complete test suites.

## Prerequisites

- Go 1.26+ and the Wails3 toolchain already used by the project.
- **No new dependency** (zero-dependency baseline — see [research.md D1](./research.md)):
  only the standard library (`net`, `net/http`, `crypto/sha1`) plus the existing
  `internal/torrent` bencode codec.
- At least one valid **v1** `.torrent` reachable via a public tracker (for the manual
  GUI scenarios). The automated BDD suites use in-memory doubles and need no network.

## Quality gates (must pass)

```sh
gofmt -l .                       # no output = clean
go vet ./...                     # clean
go test ./internal/bittorrent/ ./internal/domain/download/ ./internal/domain/settings/ -v
task lint                        # gofmt + go vet + svelte-check + tsc
```

## Automated validation (BDD suites, constitution VI)

The engine hides network/IO behind interfaces ([contracts/bittorrent-v1-protocol.md §4](./contracts/bittorrent-v1-protocol.md)),
so every main use case is provable with in-memory doubles — fast and flake-free.

| Use case | Suite (location) | Proves |
|----------|------------------|--------|
| Global cap not exceeded | `download/manager_test.go` | FR-006/SC-003: `|active| ≤ cap`; extras wait |
| Oldest-first promotion | `download/manager_test.go` | FR-007: on finish/pause/remove the next waiting starts |
| Independence | `download/manager_test.go` | FR-004/SC-002: one failure leaves others running |
| Cap change at runtime | `download/manager_test.go` | FR-008: raise/lower promotes or stops to match |
| Tracker announce | `bittorrent/tracker_test.go` | BEP-0003/0015 build + parse; tier + backoff |
| Peer handshake + bitfield | `bittorrent/peer_test.go` | BEP-0010 handshake + bitfield exchange |
| Piece verify | `bittorrent/pieces_test.go` | FR-020: good piece accepted, bad piece re-requested |
| Assembly + atomic rename | `bittorrent/allocator_test.go` | FR-002/FR-019: `.part` → final name(s) on completion |
| Resume skips valid pieces | `bittorrent/allocator_test.go` | FR-021: re-check skips verified pieces |
| No-source not launched | `download/manager_test.go` | FR-009: empty trackers + web seeds ⇒ stays Queued |
| Cap persistence | `settings/settings_test.go` | FR-008: default 5, round-trips, rejects `< 1` |

## Manual scenarios (GUI acceptance — run the app)

### Scenario 1 — Add auto-starts a download (P1)

1. Launch the app (`task run` or `task dev`).
2. Add a valid v1 `.torrent` with a reachable tracker.
3. **Expected**: with no second action the row moves `Queued` → `Downloading` and the
   progress bar advances (FR-001/FR-003).

### Scenario 2 — Parallel, independent downloads (P2)

1. With the cap ≥ 2, add two reachable torrents.
2. **Expected**: both download at once (SC-002); making one fail leaves the other running
   (FR-004).

### Scenario 3 — Cap and promotion (P3)

1. Set the cap to 1 (new control, near the download-folder bar) and add three torrents.
2. **Expected**: only one is `Downloading`; the others are `Queued` (FR-006). When the
   active one finishes, the **oldest** waiting starts automatically (FR-007/SC-006).
3. Raise the cap to 3; **expected**: the waiting torrents start (FR-008). The new value
   survives a restart (`settings.json`, [contracts/settings-file-format.md](./contracts/settings-file-format.md)).

### Scenario 4 — Finish, verify, and file on disk

1. Let a torrent finish.
2. **Expected**: the row shows `Finished` at 100% **only after** all pieces are verified
   (FR-020); the file(s) exist in the download folder under the torrent's name(s)
   (FR-002/FR-019), and it is not downloaded again.

### Scenario 5 — Pause / resume / restart (FR-021)

1. Pause a downloading torrent, then resume; also quit and relaunch.
2. **Expected**: a resume (and a post-restart resume) **continues from the already-received
   data** — the `.part` is re-checked and valid pieces are not re-downloaded (FR-021); on
   restart a `Downloading` item comes back `Paused` (FR-015).

### Scenario 6 — No source (FR-009)

1. Add a torrent with no tracker and no web seed.
2. **Expected**: it stays `Queued` (a non-downloading state) and a toast explains it has no
   source to reach; no crash, no `Downloading`.

### Scenario 7 — Failure is isolated (FR-017)

1. Add a torrent whose tracker is unreachable, alongside a working one.
2. **Expected**: after retries the bad one shows `Failed` with a reason; the working one
   continues (FR-010/FR-017/FR-004).

## Expected outcomes summary

- **SC-001**: every valid added torrent begins downloading automatically.
- **SC-002**: ≥ 2 torrents download at once; one's failure/removal/completion stops none
  of the others.
- **SC-003**: simultaneous downloads never exceed the cap; the app stays responsive under
  the default cap with many torrents added.
- **SC-004**: completed torrents show 100% and reach `Finished`; not re-downloaded.
- **SC-005**: progress advances 0→100%; an unreachable torrent ends `Failed` with an
  explanation, rest of the queue intact.
- **SC-006**: when waiting exceeds the cap, the oldest starts as soon as a slot frees.

## Domain-level verification results

The GUI cannot run in a headless environment, so the behaviours the GUI depends on are
verified at the domain level (the BDD suites above); the GUI run of Scenarios 1–7 is the
user's manual acceptance step.

| Scenario | Domain-level result |
|----------|---------------------|
| 1 auto-start | PASS — `download/manager_test.go` `TestLaunchAuto` (launch drives Started→Finished with progress) + `bittorrent/client_test.go` `TestClientDownload` (end-to-end fetch/verify/assemble). |
| 2 parallel/independent | PASS — `TestParallelDownloads` (two active at once) + `TestFailureIsolation` (one failure leaves the other running). |
| 3 cap + promotion | PASS — `TestCapNotExceeded` (`|active| ≤ cap`, extras wait) + `TestOldestFirstPromotion` (oldest waiting starts on finish) + `TestSetCapAtRuntime` (raise promotes / lower stops). |
| 4 finish/verify | PASS — `bittorrent/allocator_test.go` `TestAllocateAndAssemble` (`.part` → final file(s)) + `TestPieceVerify` (bad piece rejected). |
| 5 pause/resume/restart | PASS — `bittorrent/allocator_test.go` `TestResumeFromPart` (re-check skips valid pieces, FR-021). |
| 6 no source | PASS — `download/manager_test.go` `TestNoSourceStaysQueued` (not launched, reports NoSource, slot freed). |
| 7 isolated failure | PASS — `TestFailureIsolation` (a failed torrent's slot is freed and the others continue). |

All suites pass under `go test ./internal/... -race`. The GUI run of Scenarios 1–7
remains the user's manual acceptance step.
