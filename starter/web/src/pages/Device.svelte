<script lang="ts">
  // Device sign-in for scripts: the person confirms the code and labels the script credential.
  import { DeviceApprove, PageHead } from '@webmcp-kit/ui';
  import { api } from '../api';

  let { code, ondone }: { code: string; ondone: (result: 'approved' | 'denied') => void } = $props();
</script>

<PageHead title="Sign in a device" />
<section class="page-body">
  <DeviceApprove client={api} {code} {ondone} />
</section>
