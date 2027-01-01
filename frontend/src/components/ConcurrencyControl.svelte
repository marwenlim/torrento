<script lang="ts">
  import { onMount } from "svelte";
  import {
    GetMaxActiveDownloads,
    SetMaxActiveDownloads,
  } from "../lib/wails/index.js";

  const {
    onToast = () => {},
  }: {
    onToast?: (message: string) => void;
  } = $props();

  let cap = $state(5);
  let pending = $state<number | undefined>(undefined);

  // Load the current cap on mount (FR-008).
  onMount(async () => {
    try {
      cap = await GetMaxActiveDownloads();
    } catch (e) {
      console.error("Failed to load cap", e);
    }
  });

  // Persist a cap change; on rejection keep the previous value and toast (FR-008).
  async function apply(next: number): Promise<void> {
    if (next < 1) {
      onToast("Max active downloads must be at least 1");
      return;
    }
    const previous = cap;
    pending = next;
    cap = next; // optimistic update
    try {
      await SetMaxActiveDownloads(next);
    } catch (e: unknown) {
      // Rejected (e.g. n < 1): revert and surface the reason.
      cap = previous;
      const err = e as { message?: string; Error?: () => string };
      onToast(err.message ?? err.Error?.() ?? "Failed to update max active downloads");
    } finally {
      pending = undefined;
    }
  }

  function increment(): void {
    void apply(cap + 1);
  }
  function decrement(): void {
    void apply(cap - 1);
  }

  // Clamp a typed entry to a positive integer.
  function onInput(event: Event): void {
    const value = Number((event.target as HTMLInputElement).value);
    if (!Number.isNaN(value)) {
      void apply(Math.floor(value));
    }
  }
</script>

<div class="concurrency">
  <span class="concurrency-label">Max active downloads:</span>
  <button
    class="concurrency-btn"
    aria-label="Decrease max active downloads"
    onclick={decrement}
    disabled={pending !== undefined}
  >
    −
  </button>
  <input
    class="concurrency-input"
    type="number"
    min="1"
    aria-label="Max active downloads"
    bind:value={cap}
    oninput={onInput}
    disabled={pending !== undefined}
  />
  <button
    class="concurrency-btn"
    aria-label="Increase max active downloads"
    onclick={increment}
    disabled={pending !== undefined}
  >
    +
  </button>
</div>

<style>
  .concurrency {
    display: flex;
    align-items: center;
    gap: var(--space-xs);
    flex-shrink: 0;
  }

  .concurrency-label {
    font-size: 0.8rem;
    color: var(--text-muted);
    font-weight: 500;
    white-space: nowrap;
  }

  .concurrency-btn {
    width: 28px;
    height: 28px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-secondary);
    font-size: 1rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.15s ease;
  }

  .concurrency-btn:hover:not(:disabled) {
    background: var(--accent-light);
    border-color: var(--accent);
  }

  .concurrency-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .concurrency-input {
    width: 48px;
    height: 28px;
    text-align: center;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 0.85rem;
    font-weight: 600;
    appearance: textfield;
    -moz-appearance: textfield;
  }

  .concurrency-input:focus {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }

  .concurrency-input::-webkit-outer-spin-button,
  .concurrency-input::-webkit-inner-spin-button {
    -webkit-appearance: none;
    margin: 0;
  }
</style>
