<script lang="ts">
  // Admins: who may sign in, with impact preview before a removal.
  import { AllowListAdmin, PageHead } from '@webmcp-kit/ui';
  import { api } from '../api';

  let { me }: { me: { email: string } } = $props();
</script>

<PageHead title="Allow-list" />
<section class="page-body"><AllowListAdmin client={api} {me} /></section>
