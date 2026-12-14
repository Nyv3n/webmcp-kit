<script lang="ts">
  import { Empty, PageHead } from '@webmcp-kit/ui';
</script>

<PageHead title="Not found" />
<section class="page-body">
  <Empty>
    This page does not exist.
    {#snippet action()}<a class="btn" href="#/">Back to the start page</a>{/snippet}
  </Empty>
</section>
