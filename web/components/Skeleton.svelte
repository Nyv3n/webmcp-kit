<script lang="ts">
  // Loading placeholder sized like the expected content, so nothing jumps when data arrives.
  interface Props {
    kind?: 'rows' | 'cards' | 'text';
    count?: number;
    /** Announced to screen readers. */
    label?: string;
  }
  let { kind = 'rows', count = 4, label = 'Loading…' }: Props = $props();
  const items = $derived(Array.from({ length: count }, (_, i) => i));
</script>

<div class="skeleton-group skeleton-{kind}" role="status" aria-label={label}>
  {#each items as i (i)}<span class="skeleton" aria-hidden="true"></span>{/each}
</div>
