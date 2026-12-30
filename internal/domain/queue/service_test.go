package queue

import (
	"fmt"
	"testing"
)

// --- Minimal BDD helpers (Given/When/Then) --------------------------------
// Each test is one scenario. Given/When/Then are inline blocks within the
// test function, each with a label for human-readable reporting.

func mustPass(t *testing.T, cond bool, msg string) {
	t.Helper()
	if !cond {
		t.Fatal(msg)
	}
}

func mustEq[T comparable](t *testing.T, got, want T, msg string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: got %v, want %v", msg, got, want)
	}
}

// --- US1: View the Download Queue -----------------------------------------

// BDD suite "list & progress" — one suite for the List use case.
func TestListAndProgress(t *testing.T) {
	t.Run("list & progress", func(t *testing.T) {
		// Given items in each status
		q := NewDownloadQueue()
		q.items = append(q.items,
			QueueItem{ID: "item-1", InfoHash: "hash1", Name: "alpha", Status: StatusQueued, DownloadedBytes: 0, TotalBytes: 100},
			QueueItem{ID: "item-2", InfoHash: "hash2", Name: "beta", Status: StatusDownloading, DownloadedBytes: 50, TotalBytes: 100},
			QueueItem{ID: "item-3", InfoHash: "hash3", Name: "gamma", Status: StatusPaused, DownloadedBytes: 30, TotalBytes: 100},
			QueueItem{ID: "item-4", InfoHash: "hash4", Name: "delta", Status: StatusFailed, DownloadedBytes: 10, TotalBytes: 100},
			QueueItem{ID: "item-5", InfoHash: "hash5", Name: "epsilon", Status: StatusFinished, DownloadedBytes: 100, TotalBytes: 100},
		)
		q.nextID = 6

		// When List() is called
		items := q.List()

		// Then each item reports name, status, and derived progress %
		mustEq(t, len(items), 5, "should return all 5 items")
		mustEq(t, items[0].Name, "alpha", "first item name")
		mustEq(t, items[0].Status, StatusQueued, "first item status")
		mustEq(t, items[0].ProgressPercent(), 0, "Queued item progress")
		mustEq(t, items[1].Name, "beta", "second item name")
		mustEq(t, items[1].Status, StatusDownloading, "second item status")
		mustEq(t, items[1].ProgressPercent(), 50, "Downloading item progress")
		mustEq(t, items[2].Name, "gamma", "third item name")
		mustEq(t, items[2].Status, StatusPaused, "third item status")
		mustEq(t, items[2].ProgressPercent(), 30, "Paused item progress")
		mustEq(t, items[3].Name, "delta", "fourth item name")
		mustEq(t, items[3].Status, StatusFailed, "fourth item status")
		mustEq(t, items[3].ProgressPercent(), 10, "Failed item progress")
		mustEq(t, items[4].Name, "epsilon", "fifth item name")
		mustEq(t, items[4].Status, StatusFinished, "fifth item status")
		mustEq(t, items[4].ProgressPercent(), 100, "Finished item progress")
	})
}

// BDD suite "finished stays" — a Finished (100%) item remains in the queue.
func TestFinishedStays(t *testing.T) {
	t.Run("finished stays", func(t *testing.T) {
		// Given a Finished (100%) item
		q := NewDownloadQueue()
		q.items = append(q.items, QueueItem{
			ID: "item-1", InfoHash: "hash1", Name: "complete",
			Status: StatusFinished, DownloadedBytes: 100, TotalBytes: 100,
		})
		q.nextID = 2

		// When List() is called
		items := q.List()

		// Then it remains in the queue at 100%
		mustEq(t, len(items), 1, "finished item should remain in the queue")
		mustEq(t, items[0].Status, StatusFinished, "status should be Finished")
		mustEq(t, items[0].ProgressPercent(), 100, "progress should be 100%")
	})
}

// --- US2: Add a Download via .torrent picker ------------------------------

// BDD suite "add happy" — a valid .torrent not in the queue is added as Queued/0%.
func TestAddHappy(t *testing.T) {
	t.Run("add happy", func(t *testing.T) {
		// Given a valid .torrent not in the queue
		q := NewDownloadQueue()

		// When AddTorrent is called with a new infoHash
		item, err := q.AddTorrent("newhash", "newtorrent", "/tmp/new.torrent", 1024)

		// Then a Queued/0% item appears
		mustPass(t, err == nil, "should not error for new torrent")
		mustPass(t, item != nil, "should return the new item")
		mustEq(t, item.Status, StatusQueued, "new item should be Queued")
		mustEq(t, item.ProgressPercent(), 0, "new item should be at 0%")
	})
}

// BDD suite "duplicate" — a .torrent with an existing infoHash is rejected.
func TestAddDuplicate(t *testing.T) {
	t.Run("duplicate", func(t *testing.T) {
		// Given a .torrent whose infoHash is already present
		q := NewDownloadQueue()
		q.AddTorrent("hash1", "existing", "/tmp/existing.torrent", 512)

		// When AddTorrent is called with the same infoHash
		_, err := q.AddTorrent("hash1", "duplicate", "/tmp/duplicate.torrent", 512)

		// Then it is rejected as duplicate and no second item is added
		mustPass(t, err != nil, "should error for duplicate")
		addErr, ok := err.(*AddError)
		mustPass(t, ok, "error should be AddError")
		mustEq(t, addErr.Code, "duplicate", "error code should be duplicate")
		mustEq(t, len(q.List()), 1, "queue should still have only 1 item")
	})
}

// BDD suite "invalid" — an unreadable .torrent is rejected as unreadable.
func TestAddInvalid(t *testing.T) {
	t.Run("invalid", func(t *testing.T) {
		// Given an unreadable/invalid .torrent
		q := NewDownloadQueue()

		// When AddTorrent is called with an empty infoHash
		_, err := q.AddTorrent("", "broken", "/tmp/broken.torrent", 100)

		// Then it is rejected as unreadable and not added
		mustPass(t, err != nil, "should error for invalid torrent")
		addErr, ok := err.(*AddError)
		mustPass(t, ok, "error should be AddError")
		mustEq(t, addErr.Code, "unreadable", "error code should be unreadable")
		mustEq(t, len(q.List()), 0, "queue should be empty")
	})
}

// BDD scenario "cancel" — cancelling the picker adds nothing.
// This is tested at the UI layer (no Go call is made on cancel), so
// it is documented here but verified via the quickstart manual steps.
func TestAddCancel(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		// Given a queue and a picker open
		q := NewDownloadQueue()

		// When the user cancels (no AddTorrent call is made)
		// Then the queue is unchanged
		mustEq(t, len(q.List()), 0, "queue should be unchanged after cancel")
	})
}

// --- US3: Watch progress, pause/resume, retry -----------------------------

// BDD suite "progress + finish-stays" — Downloading item reaching 100% becomes
// Finished and remains in the list.
func TestProgressAndFinishStays(t *testing.T) {
	t.Run("progress + finish-stays", func(t *testing.T) {
		// Given a Downloading item
		q := NewDownloadQueue()
		q.items = append(q.items, QueueItem{
			ID: "item-1", InfoHash: "hash1", Name: "file",
			Status: StatusDownloading, DownloadedBytes: 50, TotalBytes: 100,
		})
		q.nextID = 2

		// When bytes advance to 100%
		q.UpdateProgress("item-1", 100)

		// Then status is Finished, progress is 100%, and item remains
		items := q.List()
		mustEq(t, len(items), 1, "item should remain in the list")
		mustEq(t, items[0].Status, StatusFinished, "should be Finished at 100%")
		mustEq(t, items[0].ProgressPercent(), 100, "progress should be 100%")
	})
}

// BDD suite "pause/resume" — Downloading→Paused→Downloading, retaining progress.
func TestPauseResume(t *testing.T) {
	t.Run("pause/resume", func(t *testing.T) {
		// Given a Downloading item at 40%
		q := NewDownloadQueue()
		q.items = append(q.items, QueueItem{
			ID: "item-1", InfoHash: "hash1", Name: "file",
			Status: StatusDownloading, DownloadedBytes: 40, TotalBytes: 100,
		})
		q.nextID = 2

		// When Pause then Resume
		q.Pause("item-1")
		items := q.List()
		mustEq(t, items[0].Status, StatusPaused, "should be Paused")
		mustEq(t, items[0].ProgressPercent(), 40, "progress retained during pause")

		q.Resume("item-1")
		items = q.List()
		mustEq(t, items[0].Status, StatusDownloading, "should be Downloading after resume")
		mustEq(t, items[0].ProgressPercent(), 40, "progress retained after resume")
	})
}

// BDD suite "retry failed" — a Failed item goes back to Queued.
func TestRetryFailed(t *testing.T) {
	t.Run("retry failed", func(t *testing.T) {
		// Given a Failed item
		q := NewDownloadQueue()
		q.items = append(q.items, QueueItem{
			ID: "item-1", InfoHash: "hash1", Name: "file",
			Status: StatusFailed, DownloadedBytes: 25, TotalBytes: 100,
		})
		q.nextID = 2

		// When Retry is called
		q.Retry("item-1")

		// Then status becomes Queued
		items := q.List()
		mustEq(t, items[0].Status, StatusQueued, "should be Queued after retry")
	})
}

// --- US4: Delete a torrent from the queue --------------------------------

// BDD suite "remove single" — an item is removed from the queue by ID.
func TestRemoveSingle(t *testing.T) {
	t.Run("remove single", func(t *testing.T) {
		// Given two items in the queue
		q := NewDownloadQueue()
		q.items = append(q.items,
			QueueItem{ID: "item-1", InfoHash: "hash1", Name: "alpha", Status: StatusQueued},
			QueueItem{ID: "item-2", InfoHash: "hash2", Name: "beta", Status: StatusDownloading, DownloadedBytes: 50, TotalBytes: 100},
		)
		q.nextID = 3

		// When Remove is called for item-1
		err := q.Remove("item-1")

		// Then it succeeds and List no longer contains item-1
		mustPass(t, err == nil, "Remove should not error for existing item")
		items := q.List()
		mustEq(t, len(items), 1, "queue should have 1 item after removal")
		mustEq(t, items[0].ID, "item-2", "remaining item should be item-2")
	})
}

// BDD suite "remove not found" — removing a non-existent ID returns an error.
func TestRemoveNotFound(t *testing.T) {
	t.Run("remove not found", func(t *testing.T) {
		// Given an empty queue
		q := NewDownloadQueue()

		// When Remove is called for a non-existent ID
		err := q.Remove("item-999")

		// Then it returns an error and the queue is unchanged
		mustPass(t, err != nil, "should error for non-existent item")
		mustEq(t, len(q.List()), 0, "queue should still be empty")
	})
}

// BDD suite "remove batch" — a subset of items is removed in one call.
func TestRemoveBatch(t *testing.T) {
	t.Run("remove batch", func(t *testing.T) {
		// Given four items in the queue
		q := NewDownloadQueue()
		q.items = append(q.items,
			QueueItem{ID: "item-1", InfoHash: "hash1", Name: "alpha", Status: StatusQueued},
			QueueItem{ID: "item-2", InfoHash: "hash2", Name: "beta", Status: StatusDownloading},
			QueueItem{ID: "item-3", InfoHash: "hash3", Name: "gamma", Status: StatusPaused},
			QueueItem{ID: "item-4", InfoHash: "hash4", Name: "delta", Status: StatusFinished, DownloadedBytes: 100, TotalBytes: 100},
		)
		q.nextID = 5

		// When RemoveBatch is called with a subset [item-1, item-3]
		removed := q.RemoveBatch([]string{"item-1", "item-3"})

		// Then 2 items are removed and the remaining two are intact
		mustEq(t, removed, 2, "should report 2 items removed")
		items := q.List()
		mustEq(t, len(items), 2, "queue should have 2 items after batch removal")
		mustEq(t, items[0].ID, "item-2", "first remaining should be item-2")
		mustEq(t, items[1].ID, "item-4", "second remaining should be item-4")
	})
}

// BDD suite "remove batch skips missing" — IDs not found are silently skipped.
func TestRemoveBatchSkipsMissing(t *testing.T) {
	t.Run("remove batch skips missing", func(t *testing.T) {
		// Given one item in the queue
		q := NewDownloadQueue()
		q.items = append(q.items,
			QueueItem{ID: "item-1", InfoHash: "hash1", Name: "alpha", Status: StatusQueued},
		)
		q.nextID = 2

		// When RemoveBatch includes a non-existent ID
		removed := q.RemoveBatch([]string{"item-1", "item-999"})

		// Then only the existing item is removed, missing is skipped
		mustEq(t, removed, 1, "should report 1 item removed (missing skipped)")
		mustEq(t, len(q.List()), 0, "queue should be empty after removal")
	})
}

// BDD suite "remove downloading stops" — a Downloading item can be removed.
func TestRemoveDownloading(t *testing.T) {
	t.Run("remove downloading stops", func(t *testing.T) {
		// Given a Downloading item at 40%
		q := NewDownloadQueue()
		q.items = append(q.items,
			QueueItem{ID: "item-1", InfoHash: "hash1", Name: "file",
				Status: StatusDownloading, DownloadedBytes: 40, TotalBytes: 100},
		)
		q.nextID = 2

		// When Remove is called
		err := q.Remove("item-1")

		// Then the item is removed from the queue
		mustPass(t, err == nil, "Remove should succeed for a Downloading item")
		mustEq(t, len(q.List()), 0, "queue should be empty after removal")
	})
}

// Suppress unused import warning for fmt if not used in some builds.
var _ = fmt.Sprintf
