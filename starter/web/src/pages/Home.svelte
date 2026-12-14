<script lang="ts">
  // The first page after sign-in. Replace it with the app's own start page.
  import { PageHead } from '@webmcp-kit/ui';

  let { name }: { name: string } = $props();
</script>

<PageHead title="Home" />
<section class="page-body stack home-intro">
  <p class="lead">Welcome, {name}.</p>
  <p>
    This is the App Name starter. Agents connect to the MCP endpoint at <code class="mono">/mcp</code> with OAuth;
    scripts sign in with the device grant and receive a script credential.
  </p>
</section>
