<script lang="ts">
  // Underline tabs. Items with an href are links (the selected tab is part of the URL); items without
  // are buttons in a tablist with roving focus: ArrowLeft/ArrowRight wrap, Home/End jump.
  import type { IconName } from '../icons';
  import Icon from './Icon.svelte';

  interface Item {
    id: string;
    label: string;
    icon: IconName;
    href?: string;
  }
  interface Props {
    items: Item[];
    selected: string;
    label: string;
    onselect?: (id: string) => void;
  }
  let { items, selected, label, onselect }: Props = $props();
  const links = $derived(items.every((i) => i.href !== undefined));

  function onkeydown(e: KeyboardEvent) {
    const i = items.findIndex((t) => t.id === selected);
    const n = items.length;
    let next: number;
    if (e.key === 'ArrowRight') next = (i + 1) % n;
    else if (e.key === 'ArrowLeft') next = (i + n - 1) % n;
    else if (e.key === 'Home') next = 0;
    else if (e.key === 'End') next = n - 1;
    else return;
    e.preventDefault();
    const item = items[next];
    if (!item) return;
    onselect?.(item.id);
    const list = e.currentTarget as HTMLElement;
    queueMicrotask(() => list.querySelector<HTMLElement>('[aria-selected="true"]')?.focus());
  }
</script>

{#if links}
  <nav class="tabs" aria-label={label}>
    {#each items as t (t.id)}
      <a class="tab" href={t.href} aria-current={t.id === selected ? 'page' : undefined}><Icon name={t.icon} size={18} />{t.label}</a>
    {/each}
  </nav>
{:else}
  <div class="tabs" role="tablist" aria-label={label} tabindex="-1" {onkeydown}>
    {#each items as t (t.id)}
      <button
        class="tab"
        type="button"
        role="tab"
        aria-selected={t.id === selected}
        tabindex={t.id === selected ? 0 : -1}
        onclick={() => onselect?.(t.id)}><Icon name={t.icon} size={18} />{t.label}</button
      >
    {/each}
  </div>
{/if}
