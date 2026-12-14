<script lang="ts">
  // Admins: the audit log of security-relevant events.
  import { AuditTable, PageHead } from '@webmcp-kit/ui';
  import { api } from '../api';
</script>

<PageHead title="Audit log" />
<section class="page-body"><AuditTable client={api} /></section>
