<script lang="ts">
  const {
    open,
    count,
    onConfirm,
    onCancel,
  }: {
    open: boolean;
    count: number;
    onConfirm: () => void;
    onCancel: () => void;
  } = $props();

  // Count-aware message (FR-006: singular vs plural).
  function message(): string {
    if (count === 1) return "Delete 1 torrent from the queue?";
    return `Delete ${count} torrents from the queue?`;
  }

  // Focus management refs (FR-013).
  let cancelBtn = $state<HTMLButtonElement | undefined>(undefined);
  let deleteBtn = $state<HTMLButtonElement | undefined>(undefined);

  // Focus the Cancel button when the dialog opens.
  $effect(() => {
    if (open && cancelBtn) {
      cancelBtn.focus();
    }
  });

  // Keydown handler: Escape closes (FR-012), Tab traps focus between buttons (FR-013).
  function onKeydown(e: KeyboardEvent) {
    if (e.key === "Escape") {
      e.preventDefault();
      onCancel();
      return;
    }
    if (e.key === "Tab") {
      // Focus trap: cycle between Cancel and Delete buttons.
      if (!cancelBtn || !deleteBtn) return;
      const active = document.activeElement;
      if (e.shiftKey && active === cancelBtn) {
        e.preventDefault();
        deleteBtn.focus();
      } else if (!e.shiftKey && active === deleteBtn) {
        e.preventDefault();
        cancelBtn.focus();
      }
    }
  }
</script>

{#if open}
  <div
    class="backdrop"
    role="dialog"
    aria-modal="true"
    aria-label="Confirm deletion"
    tabindex="-1"
    onkeydown={onKeydown}
    onclick={(e) => {
      // Backdrop click triggers cancel (FR-008).
      if (e.target === e.currentTarget) {
        onCancel();
      }
    }}
  >
    <div class="dialog">
      <p class="dialog-message">{message()}</p>
      <p class="dialog-warning">This will not delete the downloaded files from your disk.</p>
      <div class="dialog-actions">
        <button bind:this={cancelBtn} class="btn-cancel" onclick={onCancel}>Cancel</button>
        <button bind:this={deleteBtn} class="btn-delete" onclick={onConfirm}>Delete</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 100;
    display: flex;
    align-items: center;
    justify-content: center;
    background: rgba(0, 0, 0, 0.4);
    animation: fade-in 0.15s ease;
    outline: none;
  }

  .dialog {
    background: var(--bg-surface, #fff);
    border-radius: var(--radius-lg, 12px);
    padding: var(--space-xl, 24px);
    max-width: 400px;
    width: 90%;
    box-shadow: var(--shadow-lg, 0 8px 32px rgba(0, 0, 0, 0.18));
    animation: scale-in 0.15s ease;
  }

  .dialog-message {
    font-size: 1.05rem;
    font-weight: 600;
    color: var(--text-primary, #1a1a1a);
    margin: 0 0 var(--space-sm, 8px);
  }

  .dialog-warning {
    font-size: 0.85rem;
    color: var(--text-muted, #888);
    margin: 0 0 var(--space-lg, 16px);
    line-height: 1.4;
  }

  .dialog-actions {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-sm, 8px);
  }

  .btn-cancel {
    padding: 8px 16px;
    border: 1px solid var(--border, #ddd);
    border-radius: var(--radius-sm, 6px);
    background: var(--bg-surface, #fff);
    color: var(--text-secondary, #555);
    font-size: 0.9rem;
    font-weight: 500;
    cursor: pointer;
    transition: background 0.15s ease;
  }

  .btn-cancel:hover {
    background: var(--bg-secondary, #f5f5f5);
  }

  .btn-delete {
    padding: 8px 16px;
    border: 1px solid var(--status-failed-text, #d32f2f);
    border-radius: var(--radius-sm, 6px);
    background: var(--status-failed-text, #d32f2f);
    color: #fff;
    font-size: 0.9rem;
    font-weight: 600;
    cursor: pointer;
    transition: opacity 0.15s ease;
  }

  .btn-delete:hover {
    opacity: 0.9;
  }

  @keyframes fade-in {
    from { opacity: 0; }
    to { opacity: 1; }
  }

  @keyframes scale-in {
    from {
      opacity: 0;
      transform: scale(0.95);
    }
    to {
      opacity: 1;
      transform: scale(1);
    }
  }
</style>
