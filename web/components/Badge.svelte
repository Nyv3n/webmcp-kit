<script lang="ts">
  // Pill badge for a status or tone. It always carries a word, never colour alone. Tones other than the
  // kit's render class badge-<tone>, which an app defines in its own colour file.
  import type { Snippet } from 'svelte';
  import type { IconName } from '../icons';
  import Icon from './Icon.svelte';

  interface Props {
    tone?: 'neutral' | 'accent' | 'success' | 'warning' | 'danger' | 'info' | (string & {});
    icon?: IconName;
    href?: string;
    title?: string;
    children: Snippet;
  }
  let { tone = 'neutral', icon, href, title, children }: Props = $props();
  const cls = $derived(tone === 'neutral' || !/^[a-z][a-z0-9-]*$/.test(tone) ? 'badge' : `badge badge-${tone}`);
</script>

{#if href}
  <a class="{cls} above" {href} {title}>{#if icon}<Icon name={icon} />{/if}{@render children()}</a>
{:else}
  <span class={cls} {title}>{#if icon}<Icon name={icon} />{/if}{@render children()}</span>
{/if}
