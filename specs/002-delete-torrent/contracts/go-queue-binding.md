# Go Queue Binding Contract: Delete Operations

**Feature**: [spec.md](../spec.md) | **Date**: 2026-12-30

## New Domain Methods

### DownloadQueue.Remove(id string) error

Removes a single item from the queue by ID. Returns an error if the ID is not
found.

```go
func (q *DownloadQueue) Remove(id string) error
```

- Acquires the mutex.
- Finds the item by ID; returns `fmt.Errorf("queue: item %q not found", id)` if absent.
- Removes the item from the slice.
- Returns `nil` on success.

### DownloadQueue.RemoveBatch(ids []string) int

Removes multiple items from the queue in a single lock acquisition. Returns the
count of items actually removed (IDs not found are skipped).

```go
func (q *DownloadQueue) RemoveBatch(ids []string) int
```

- Acquires the mutex once.
- Builds a set of IDs to remove.
- Filters the slice, removing all matching items.
- Returns the count of removed items.

## New Wails Service Methods

### QueueService.Remove(id string) error

Wraps `DownloadQueue.Remove`. Emits a `queue:removed` event with the removed ID.
The service layer is responsible for stopping any active download before removal
(FR-009).

```go
func (s *QueueService) Remove(id string) error
```

### QueueService.RemoveBatch(ids []string) int

Wraps `DownloadQueue.RemoveBatch`. Emits a `queue:removed` event with the list
of removed IDs.

```go
func (s *QueueService) RemoveBatch(ids []string) int
```

## New Event

### queue:removed

Emitted after a successful removal.

```go
type QueueRemoved struct {
    IDs []string `json:"ids"`
}
```

The frontend listens for `queue:removed` and removes the corresponding rows from
its item list.

## Binding Regeneration

After adding the new methods to `QueueService`, run `wails3 dev` or
`wails3 build` to regenerate `frontend/bindings/torrento/app/queueservice.ts`
with the new `Remove` and `RemoveBatch` functions.
