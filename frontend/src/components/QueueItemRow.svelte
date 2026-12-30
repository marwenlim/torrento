<script lang="ts">
  import type { QueueItem } from "../../bindings/torrento/internal/domain/queue/models.js";
  import { Pause, Resume, Retry } from "../../bindings/torrento/app/queueservice.js";

  const { item }: { item: QueueItem } = $props();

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
</script>

<div class="row">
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
      <button class="btn-action" aria-label={`Pause ${item.Name}`} onclick={onPause}>
        Pause
      </button>
    {:else if item.Status === "Paused"}
      <button class="btn-action" aria-label={`Resume ${item.Name}`} onclick={onResume}>
        Resume
      </button>
    {:else if item.Status === "Failed"}
      <button class="btn-action btn-retry" aria-label={`Retry ${item.Name}`} onclick={onRetry}>
        Retry
      </button>
    {/if}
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
</style>
