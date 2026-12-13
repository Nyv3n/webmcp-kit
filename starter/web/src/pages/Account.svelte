<script lang="ts">
  // The signed-in person's agents (OAuth grants), each revocable.
  import { AgentsList, PageHead } from '@webmcp-kit/ui';
  import { api } from '../api';
</script>

<PageHead title="Account" />
<section class="page-body stack">
  <h2>Agents</h2>
  <AgentsList client={api} />
</section>
