<script lang="ts">
  // Renders toasts (lib/toast) in a polite live region; errors are alerts and stay until dismissed.
  import { dismiss, toasts } from '../lib/toast.svelte';
  import Icon from './Icon.svelte';
</script>

<div class="toasts" role="region" aria-label="Notifications" aria-live="polite">
  {#each toasts.items as t (t.id)}
    <div class="toast status status-{t.kind}" role={t.kind === 'error' ? 'alert' : undefined}>
      <Icon name={t.kind === 'error' ? 'circle-alert' : 'circle-check'} />
      <span class="grow">{t.text}</span>
      {#if t.kind === 'error'}
        <button type="button" class="btn btn-icon" onclick={() => dismiss(t.id)}><Icon name="x" /><span class="sr-only">Dismiss</span></button>
      {/if}
    </div>
  {/each}
</div>
