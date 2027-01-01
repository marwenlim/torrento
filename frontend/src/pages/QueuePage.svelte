<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import {
    List,
    GetDownloadFolder,
    ChooseDownloadFolder,
    Remove,
    RemoveBatch,
    onQueueUpdate,
    onQueueRemoved,
    type QueueItem,
    type QueueUpdatePayload,
    type QueueRemovedPayload,
  } from "../lib/wails/index.js";
  import type { Status } from "../../bindings/torrento/internal/domain/queue/models.js";
  import QueueList from "../components/QueueList.svelte";
  import AddTorrentButton from "../components/AddTorrentButton.svelte";
  import ConcurrencyControl from "../components/ConcurrencyControl.svelte";
  import ConfirmDeleteDialog from "../components/ConfirmDeleteDialog.svelte";

  let items = $state<QueueItem[]>([]);
  let toast = $state({ visible: false, message: "" });
  let downloadFolder = $state("");
  let toastTimer: ReturnType<typeof setTimeout> | undefined;
  let deleteDialog = $state({ open: false, ids: [] as string[] });
  let selection = $state<Set<string>>(new Set());

  function showToast(message: string): void {
    toast = { visible: true, message };
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      toast = { ...toast, visible: false };
    }, 3000);
  }

  // Load the initial queue.
  onMount(async () => {
    try {
      const loaded = await List();
      items = loaded ?? [];
      downloadFolder = await GetDownloadFolder();
    } catch (e) {
      console.error("Failed to load queue", e);
    }
  });

  // Subscribe to queue:update events for live progress (SC-002).
  const unsubscribe = onQueueUpdate((data: QueueUpdatePayload) => {
    items = items.map((i) =>
      i.ID === data.id ? { ...i, Status: data.status as Status } : i,
    );
  });

  // Subscribe to queue:removed events to remove items from the local list.
  const unsubscribeRemoved = onQueueRemoved((data: QueueRemovedPayload) => {
    const removedSet = new Set(data.ids);
    items = items.filter((i) => !removedSet.has(i.ID));
  });

  // Clean up.
  onDestroy(() => {
    unsubscribe();
    unsubscribeRemoved();
    clearTimeout(toastTimer);
  });

  // Handle new item added via AddTorrent.
  function handleAdd(item: QueueItem): void {
    items = [...items, item];
  }

  // Handle errors from AddTorrent (duplicate/invalid).
  function handleAddError(msg: string): void {
    showToast(msg);
  }

  // Download folder picker (FR-015).
  async function onChooseFolder() {
    try {
      downloadFolder = await ChooseDownloadFolder();
    } catch (e) {
      console.error("Failed to choose folder", e);
    }
  }

  // Handle delete request from a row's trash-bin icon (FR-003).
  function handleDelete(id: string): void {
    deleteDialog = { open: true, ids: [id] };
  }

  // Toggle checkbox selection (FR-002, FR-010).
  function toggleSelection(id: string): void {
    const next = new Set(selection);
    if (next.has(id)) {
      next.delete(id);
    } else {
      next.add(id);
    }
    selection = next;
  }

  // Handle "Delete Selected" button click (FR-004, FR-010).
  function handleDeleteSelected(): void {
    deleteDialog = { open: true, ids: [...selection] };
  }

  // Confirm deletion from the dialog.
  async function confirmDelete(): Promise<void> {
    const ids = deleteDialog.ids;
    deleteDialog = { open: false, ids: [] };
    // Clear checkbox selections after a batch delete (FR-011).
    selection = new Set();
    try {
      if (ids.length === 1) {
        await Remove(ids[0]);
      } else {
        await RemoveBatch(ids);
      }
    } catch (e) {
      console.error("Failed to delete", e);
      showToast("Failed to delete torrent(s)");
    }
  }

  // Cancel deletion from the dialog.
  function cancelDelete(): void {
    deleteDialog = { open: false, ids: [] };
  }
</script>

<div class="page">
  <header class="header">
    <h1 class="title">torrento</h1>
    <div class="header-actions">
      {#if selection.size > 0}
        <button
          class="btn-delete-selected"
          aria-label={`Delete ${selection.size} selected torrent(s)`}
          onclick={handleDeleteSelected}
        >
          Delete Selected ({selection.size})
        </button>
      {/if}
      <AddTorrentButton onAdd={handleAdd} onError={handleAddError} />
    </div>
  </header>

  <div class="folder-bar">
    <span class="folder-label">Download folder:</span>
    <span class="folder-path" title={downloadFolder}>{downloadFolder || "Not set"}</span>
    <button class="btn-folder" aria-label="Choose download folder" onclick={onChooseFolder}>
      Choose
    </button>
    <ConcurrencyControl onToast={showToast} />
  </div>

  <main class="content">
    <QueueList {items} onDelete={handleDelete} {selection} onToggle={toggleSelection} />
  </main>
</div>

<ConfirmDeleteDialog
  open={deleteDialog.open}
  count={deleteDialog.ids.length}
  onConfirm={confirmDelete}
  onCancel={cancelDelete}
/>

{#if toast.visible}
  <div class="toast" role="status" aria-live="polite">
    {toast.message}
  </div>
{/if}

<style>
  .page {
    display: flex;
    flex-direction: column;
    height: 100vh;
    height: 100dvh;
    padding: var(--space-lg);
    gap: var(--space-md);
  }

  .header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-shrink: 0;
  }

  .header-actions {
    display: flex;
    align-items: center;
    gap: var(--space-sm);
  }

  .btn-delete-selected {
    padding: 6px 14px;
    border: 1px solid var(--status-failed-text, #d32f2f);
    border-radius: var(--radius-sm);
    background: var(--status-failed-bg, #ffebee);
    color: var(--status-failed-text, #d32f2f);
    font-size: 0.85rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.15s ease, opacity 0.15s ease;
  }

  .btn-delete-selected:hover {
    background: var(--status-failed-text, #d32f2f);
    color: #fff;
  }

  .title {
    font-size: 1.5rem;
    font-weight: 700;
    color: var(--text-primary);
    margin: 0;
  }

  .folder-bar {
    display: flex;
    align-items: center;
    gap: var(--space-sm);
    padding: var(--space-xs) var(--space-md);
    background: var(--bg-secondary);
    border-radius: var(--radius-sm);
    flex-shrink: 0;
  }

  .folder-label {
    font-size: 0.8rem;
    color: var(--text-muted);
    font-weight: 500;
  }

  .folder-path {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.85rem;
    color: var(--text-secondary);
  }

  .btn-folder {
    padding: 4px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-secondary);
    font-size: 0.8rem;
    font-weight: 500;
    cursor: pointer;
    transition: background 0.15s ease;
  }

  .btn-folder:hover {
    background: var(--accent-light);
    border-color: var(--accent);
  }

  .content {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  .toast {
    position: fixed;
    top: var(--space-lg);
    right: var(--space-lg);
    z-index: 20;
    padding: var(--space-sm) var(--space-md);
    background: var(--bg-surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-md);
    font-size: 0.9rem;
    color: var(--text-primary);
    max-width: 360px;
    animation: toast-in 0.25s ease;
  }

  @keyframes toast-in {
    from {
      opacity: 0;
      transform: translateY(-8px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }
</style>
