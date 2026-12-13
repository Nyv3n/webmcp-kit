<script lang="ts">
  // Loading placeholder sized like the expected content, so nothing jumps when data arrives.
  // rows: table rows; cards: a card grid; text: lines of text; block: one tall area such as a chart,
  // an editor or a preview (one shape unless count says otherwise).
  interface Props {
    kind?: 'rows' | 'cards' | 'text' | 'block';
    /** Number of shapes; default 4, for block 1. */
    count?: number;
    /** Announced to screen readers. */
    label?: string;
  }
  let { kind = 'rows', count, label = 'Loading…' }: Props = $props();
  const items = $derived(Array.from({ length: count ?? (kind === 'block' ? 1 : 4) }, (_, i) => i));
</script>

<div class="skeleton-group skeleton-{kind}" role="status" aria-label={label}>
  {#each items as i (i)}<span class="skeleton" aria-hidden="true"></span>{/each}
</div>
