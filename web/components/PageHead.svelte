<script lang="ts">
  // Page head: the page's only h1 with the gradient title bar, a lead sentence and the primary actions.
  // The h1 takes focus after navigation (AppShell), so it has tabindex="-1".
  import type { Snippet } from 'svelte';

  interface Props {
    title: string;
    /** Monospace title (versions, ids). */
    mono?: boolean;
    /** Badges and tags next to the title. */
    badges?: Snippet;
    lead?: Snippet;
    actions?: Snippet;
  }
  let { title, mono = false, badges, lead, actions }: Props = $props();
</script>

<header class="page-head">
  <div class="page-title">
    <div class="page-title-row">
      <h1 class:mono tabindex="-1">{title}</h1>
      {#if badges}{@render badges()}{/if}
    </div>
    <div class="title-bar" aria-hidden="true"></div>
    {#if lead}<p class="lead">{@render lead()}</p>{/if}
  </div>
  {#if actions}<div class="page-actions">{@render actions()}</div>{/if}
</header>
