<script lang="ts">
  import { AddTorrent } from "../../bindings/torrento/app/queueservice.js";
  import type { QueueItem } from "../../bindings/torrento/internal/domain/queue/models.js";

  const {
    onAdd = () => {},
    onError = () => {},
  }: {
    onAdd?: (item: QueueItem) => void;
    onError?: (msg: string) => void;
  } = $props();

  let busy = $state(false);

  async function onClick() {
    if (busy) return;
    busy = true;
    try {
      const item = await AddTorrent();
      if (item) {
        onAdd(item);
      }
      // null result = user cancelled (FR-007): no-op
    } catch (e: unknown) {
      const err = e as { message?: string; Error?: () => string };
      const msg = err.message ?? err.Error?.() ?? "Something went wrong";
      onError(msg);
    } finally {
      busy = false;
    }
  }
</script>

<button class="btn-add" disabled={busy} aria-label="Add a torrent file" onclick={onClick}>
  {#if busy}
    Adding...
  {:else}
    <svg
      class="btn-icon"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <line x1="12" y1="5" x2="12" y2="19" />
      <line x1="5" y1="12" x2="19" y2="12" />
    </svg>
    Add
  {/if}
</button>

<style>
  .btn-add {
    display: inline-flex;
    align-items: center;
    gap: var(--space-xs);
    padding: var(--space-sm) var(--space-md);
    border: none;
    border-radius: var(--radius-md);
    background: var(--accent);
    color: #fff;
    font-size: 0.9rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.15s ease, transform 0.1s ease;
    box-shadow: 0 2px 8px rgba(124, 108, 255, 0.3);
  }

  .btn-add:hover:not(:disabled) {
    background: var(--accent-hover);
    box-shadow: 0 4px 12px rgba(124, 108, 255, 0.4);
  }

  .btn-add:active:not(:disabled) {
    transform: scale(0.97);
  }

  .btn-add:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .btn-icon {
    width: 16px;
    height: 16px;
  }
</style>
