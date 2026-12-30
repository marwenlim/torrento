<script lang="ts">
  import type { QueueItem } from "../../bindings/torrento/internal/domain/queue/models.js";
  import { Pause, Resume, Retry } from "../../bindings/torrento/app/queueservice.js";

  const {
    item,
    onDelete,
    checked,
    onToggle,
  }: {
    item: QueueItem;
    onDelete: (id: string) => void;
    checked?: boolean;
    onToggle?: (id: string) => void;
  } = $props();

  // Derive progress percentage from byte counts (FR-002, FR-008).
  function progress(item: QueueItem): number {
    if (item.TotalBytes <= 0) return 0;
    const pct = Math.floor((item.DownloadedBytes / item.TotalBytes) * 100);
    return Math.min(100, Math.max(0, pct));
  }

  // Status badge CSS class.
  function statusClass(status: string): string {
    return `status status--${status.toLowerCase()}`;
  }

  // Action handlers.
  function onPause() {
    Pause(item.ID).catch(console.error);
  }
  function onResume() {
    Resume(item.ID).catch(console.error);
  }
  function onRetry() {
    Retry(item.ID).catch(console.error);
  }
  function onDeleteClick() {
    onDelete(item.ID);
  }
</script>

<div class="row">
  <!-- Checkbox for multi-selection (FR-002) -->
  {#if onToggle}
    <input
      type="checkbox"
      class="row-checkbox"
      checked={checked}
      onchange={() => onToggle(item.ID)}
      aria-label={`Select ${item.Name}`}
    />
  {/if}
  <div class="row-main">
    <div class="name" title={item.Name}>{item.Name}</div>
    <span class={statusClass(item.Status)}>{item.Status}</span>
    <div class="progress">
      <div class="progress-track">
        <div class="progress-fill" style={`width: ${progress(item)}%`}></div>
      </div>
      <span class="progress-pct">{progress(item)}%</span>
    </div>
  </div>

  <div class="row-actions">
    {#if item.Status === "Downloading"}
      <button class="btn-action btn-icon" aria-label={`Pause ${item.Name}`} onclick={onPause}>
        <svg class="icon-pause" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
          <rect x="6" y="4" width="4" height="16" rx="1" />
          <rect x="14" y="4" width="4" height="16" rx="1" />
        </svg>
      </button>
    {:else if item.Status === "Paused"}
      <button class="btn-action btn-icon" aria-label={`Resume ${item.Name}`} onclick={onResume}>
        <svg class="icon-play" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
          <polygon points="6 4 20 12 6 20" />
        </svg>
      </button>
    {:else if item.Status === "Failed"}
      <button class="btn-action btn-retry" aria-label={`Retry ${item.Name}`} onclick={onRetry}>
        Retry
      </button>
    {/if}

    <!-- Trash-bin icon button (FR-001, FR-015: always visible, any status) -->
    <button
      class="btn-action btn-delete"
      aria-label={`Delete ${item.Name}`}
      onclick={onDeleteClick}
    >
      <svg
        class="icon-delete"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <polyline points="3 6 5 6 21 6" />
        <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
        <line x1="10" y1="11" x2="10" y2="17" />
        <line x1="14" y1="11" x2="14" y2="17" />
      </svg>
    </button>
  </div>
</div>

<style>
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: var(--space-sm) var(--space-md);
    border-bottom: 1px solid var(--border);
    gap: var(--space-md);
    min-height: 48px;
  }

  .row-main {
    display: flex;
    align-items: center;
    gap: var(--space-md);
    flex: 1;
    min-width: 0;
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 500;
    font-size: 0.95rem;
  }

  .status {
    display: inline-block;
    padding: 2px 10px;
    border-radius: 999px;
    font-size: 0.75rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.03em;
    white-space: nowrap;
  }

  .status--queued {
    background: var(--status-queued-bg);
    color: var(--status-queued-text);
  }

  .status--downloading {
    background: var(--status-downloading-bg);
    color: var(--status-downloading-text);
  }

  .status--paused {
    background: var(--status-paused-bg);
    color: var(--status-paused-text);
  }

  .status--failed {
    background: var(--status-failed-bg);
    color: var(--status-failed-text);
  }

  .status--finished {
    background: var(--status-finished-bg);
    color: var(--status-finished-text);
  }

  .progress {
    display: flex;
    align-items: center;
    gap: var(--space-sm);
    min-width: 100px;
  }

  .progress-track {
    flex: 1;
    height: 6px;
    background: var(--progress-track);
    border-radius: 3px;
    overflow: hidden;
  }

  .progress-fill {
    height: 100%;
    background: var(--progress-fill);
    border-radius: 3px;
    transition: width 0.3s ease;
  }

  .progress-pct {
    font-size: 0.8rem;
    color: var(--text-muted);
    min-width: 32px;
    text-align: right;
  }

  .row-actions {
    display: flex;
    gap: var(--space-xs);
    flex-shrink: 0;
  }

  .btn-action {
    padding: 4px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-secondary);
    font-size: 0.8rem;
    font-weight: 500;
    cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease;
  }

  .btn-action:hover {
    background: var(--accent-light);
    border-color: var(--accent);
  }

  .btn-retry {
    color: var(--status-failed-text);
    border-color: var(--status-failed-bg);
  }

  .btn-retry:hover {
    background: var(--status-failed-bg);
  }

  .btn-delete {
    padding: 4px 8px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--text-muted);
  }

  .btn-delete:hover {
    color: var(--status-failed-text, #d32f2f);
    background: var(--status-failed-bg, #ffebee);
    border-color: var(--status-failed-text, #d32f2f);
  }

  .icon-delete {
    width: 16px;
    height: 16px;
  }

  .btn-icon {
    padding: 4px 8px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--text-muted);
  }

  .btn-icon:hover {
    background: var(--accent-light);
    border-color: var(--accent);
  }

  .icon-pause,
  .icon-play {
    width: 16px;
    height: 16px;
  }

  .row-checkbox {
    flex-shrink: 0;
    width: 16px;
    height: 16px;
    cursor: pointer;
    accent-color: var(--accent, #6c5ce7);
  }
</style>
