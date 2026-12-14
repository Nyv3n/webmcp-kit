<script lang="ts">
  // A menu that opens on click, never on hover. It closes on Escape, on a click outside and when an item
  // is chosen, and returns focus to its button. ArrowDown/ArrowUp move between items. Links and buttons
  // in the menu become menu items; elements with their own role (such as theme radios) keep it. An item
  // marked data-menu-keep leaves the menu open when chosen (for an action that reports its result there).
  import { tick, type Snippet } from 'svelte';
  import type { IconName } from '../icons';
  import { anchorPopup } from '../lib/position';
  import Icon from './Icon.svelte';

  interface Props {
    label: string;
    icon: IconName;
    /** Custom content of the trigger instead of icon and label. */
    trigger?: Snippet;
    /** Class of the trigger button. */
    triggerClass?: string;
    align?: 'left' | 'right';
    current?: boolean;
    disabled?: boolean;
    /** Tooltip of the trigger. */
    title?: string;
    /** The items; receives a function that closes the menu. */
    children: Snippet<[() => void]>;
  }
  let { label, icon, trigger, triggerClass = 'btn', align = 'left', current = false, disabled = false, title, children }: Props = $props();

  const id = $props.id();
  let open = $state(false);
  let root: HTMLElement | undefined = $state();
  let button: HTMLButtonElement | undefined = $state();
  let pop: HTMLElement | undefined = $state();

  function close(refocus = true) {
    if (!open) return;
    open = false;
    if (refocus) button?.focus();
  }

  function items(): HTMLElement[] {
    return pop ? [...pop.querySelectorAll<HTMLElement>('[role="menuitem"]')] : [];
  }

  // The popup is fixed next to its button, so a scrolling table or other overflow container cannot clip it.
  $effect(() => {
    if (!open || !pop || !button) return;
    return anchorPopup(button, pop, { align, gap: 8 });
  });

  // Links and buttons inside the menu are its items.
  $effect(() => {
    if (!open || !pop) return;
    for (const el of pop.querySelectorAll<HTMLElement>('a, button')) {
      if (!el.hasAttribute('role')) el.setAttribute('role', 'menuitem');
    }
  });

  $effect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      if (root && !root.contains(e.target as Node)) close(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close();
    };
    document.addEventListener('pointerdown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('pointerdown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  });

  async function onkeydown(e: KeyboardEvent) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    e.preventDefault();
    if (!open) {
      open = true;
      await tick();
    }
    const list = items();
    if (list.length === 0) return;
    const at = list.indexOf(document.activeElement as HTMLElement);
    const step = e.key === 'ArrowDown' ? 1 : -1;
    const next = at < 0 ? (step > 0 ? 0 : list.length - 1) : (at + step + list.length) % list.length;
    list[next]?.focus();
  }

  $effect(() => {
    const el = root;
    if (!el) return;
    const handler = (e: KeyboardEvent) => void onkeydown(e);
    el.addEventListener('keydown', handler);
    return () => el.removeEventListener('keydown', handler);
  });

  function onchoose(e: MouseEvent) {
    const item = (e.target as Element).closest('[role="menuitem"]');
    if (item && !item.hasAttribute('data-menu-keep')) close();
  }
</script>

<div class="menu" bind:this={root}>
  <button
    bind:this={button}
    type="button"
    class={triggerClass}
    aria-haspopup="menu"
    aria-expanded={open}
    aria-controls={open ? id : undefined}
    aria-current={current ? 'page' : undefined}
    {disabled}
    {title}
    onclick={() => (open = !open)}
  >
    {#if trigger}{@render trigger()}{:else}<Icon name={icon} size={triggerClass === 'btn' || triggerClass.includes('btn-sm') ? 16 : 18} /><span>{label}</span>{/if}
    <Icon name="chevron-down" />
  </button>
  {#if open}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="menu-pop" role="menu" tabindex="-1" aria-label={label} {id} data-align={align} bind:this={pop} onclick={onchoose}>
      {@render children(() => close())}
    </div>
  {/if}
</div>
