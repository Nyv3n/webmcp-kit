<script lang="ts">
  // Theme choice as a radio group: System, Light, Dark. Writes the "theme" key read by theme.js.
  import type { IconName } from '../icons';
  import { setTheme, theme, type Theme } from '../lib/theme.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    label?: string;
    onchange?: (theme: Theme) => void;
  }
  let { label = 'Theme', onchange }: Props = $props();

  const id = $props.id();
  const options: { value: Theme; label: string; icon: IconName }[] = [
    { value: 'system', label: 'System', icon: 'monitor' },
    { value: 'light', label: 'Light', icon: 'sun' },
    { value: 'dark', label: 'Dark', icon: 'moon' },
  ];
  let group: HTMLElement | undefined = $state();

  function choose(t: Theme) {
    setTheme(t);
    onchange?.(t);
  }

  function onkeydown(e: KeyboardEvent) {
    const step = e.key === 'ArrowDown' || e.key === 'ArrowRight' ? 1 : e.key === 'ArrowUp' || e.key === 'ArrowLeft' ? -1 : 0;
    if (step === 0) return;
    e.preventDefault();
    e.stopPropagation();
    const i = options.findIndex((o) => o.value === theme.current);
    const next = options[(i + step + options.length) % options.length];
    if (!next) return;
    choose(next.value);
    queueMicrotask(() => group?.querySelector<HTMLElement>('[aria-checked="true"]')?.focus());
  }
</script>

<div class="theme-select" role="radiogroup" aria-labelledby="{id}-label" bind:this={group}>
  <div class="menu-label eyebrow" id="{id}-label">{label}</div>
  {#each options as o (o.value)}
    <button
      type="button"
      class="menu-item"
      role="radio"
      aria-checked={theme.current === o.value}
      tabindex={theme.current === o.value ? 0 : -1}
      onclick={() => choose(o.value)}
      {onkeydown}
    >
      <Icon name={o.icon} size={18} /><span class="grow">{o.label}</span>
      {#if theme.current === o.value}<Icon name="check" />{/if}
    </button>
  {/each}
</div>
