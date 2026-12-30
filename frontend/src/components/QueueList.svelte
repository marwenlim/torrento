<script lang="ts">
  import type { QueueItem } from "../../bindings/torrento/internal/domain/queue/models.js";
  import QueueItemRow from "./QueueItemRow.svelte";

  const {
    items = [],
    onDelete,
    selection,
    onToggle,
  }: {
    items?: QueueItem[];
    onDelete: (id: string) => void;
    selection?: Set<string>;
    onToggle?: (id: string) => void;
  } = $props();
</script>

<div class="queue-list">
  {#if items.length === 0}
    <div class="empty-state">
      <svg
        class="empty-icon"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
        <polyline points="17 8 12 3 7 8" />
        <line x1="12" y1="3" x2="12" y2="15" />
      </svg>
      <p class="empty-message">No downloads yet</p>
      <p class="empty-hint">Click "Add" to pick a .torrent file</p>
    </div>
  {:else}
    {#each items as item (item.ID)}
      <QueueItemRow
        {item}
        {onDelete}
        checked={selection ? selection.has(item.ID) : false}
        onToggle={onToggle ? () => onToggle(item.ID) : undefined}
      />
    {/each}
  {/if}
</div>

<style>
  .queue-list {
    flex: 1;
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    box-shadow: var(--shadow-sm);
    min-height: 200px;
  }

  .empty-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: var(--space-xl) var(--space-lg);
    gap: var(--space-sm);
    color: var(--text-muted);
  }

  .empty-icon {
    width: 48px;
    height: 48px;
    opacity: 0.4;
  }

  .empty-message {
    font-size: 1.1rem;
    font-weight: 600;
    color: var(--text-secondary);
    margin: 0;
  }

  .empty-hint {
    font-size: 0.85rem;
    margin: 0;
  }
</style>
