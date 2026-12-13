<script lang="ts">
  // OAuth consent for an agent (the server's /oauth/authorize sends people here).
  import { ConsentPage, PageHead } from '@webmcp-kit/ui';
  import { api } from '../api';

  let { query }: { query: string } = $props();
</script>

<PageHead title="Connect an agent" />
<section class="page-body">
  <ConsentPage client={api} {query} ondone={(to) => location.assign(to)} />
</section>
