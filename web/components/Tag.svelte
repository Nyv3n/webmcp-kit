<script lang="ts">
  // Plain label for a fact (scope, kind); no colour meaning.
  import type { Snippet } from 'svelte';
  import type { IconName } from '../icons';
  import Icon from './Icon.svelte';

  let { icon, title, children }: { icon?: IconName; title?: string; children: Snippet } = $props();
</script>

<span class="tag" {title}>{#if icon}<Icon name={icon} />{/if}{@render children()}</span>
