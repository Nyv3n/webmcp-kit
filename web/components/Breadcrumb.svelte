<script lang="ts">
  // Path to the current page; the last item is the page itself.
  interface Crumb {
    label: string;
    href?: string;
    mono?: boolean;
  }
  let { items }: { items: Crumb[] } = $props();
</script>

<nav class="crumbs" aria-label="Breadcrumb">
  <ol>
    {#each items as c, i (i)}
      <li>
        {#if i === items.length - 1}<span class:mono={c.mono} aria-current="page">{c.label}</span>
        {:else if c.href}<a href={c.href} class:mono={c.mono}>{c.label}</a>
        {:else}<span class:mono={c.mono}>{c.label}</span>{/if}
      </li>
    {/each}
  </ol>
</nav>
