<script lang="ts">
  // OAuth consent: the signed-in person allows or denies an agent, which then acts with their rights
  // within the requested scope. Deny is the default choice; Allow is the primary button.
  import { errorText, type ApiClient } from '../lib/api';
  import Button from './Button.svelte';
  import Icon from './Icon.svelte';
  import PageHead from './PageHead.svelte';
  import Skeleton from './Skeleton.svelte';
  import Status from './Status.svelte';
  import Tag from './Tag.svelte';

  interface ConsentRequest {
    client: { id: string; name: string };
    resource: string;
    resource_name: string;
    scope: string;
    redirect_uri: string;
  }
  interface Props {
    client: ApiClient;
    /** The authorization request's query string (after "?"). */
    query: string;
    /** Called with the address to continue at (back to the agent). */
    ondone: (redirectTo: string) => void;
  }
  let { client, query, ondone }: Props = $props();

  let request = $state<ConsentRequest | null>(null);
  let error = $state('');
  let busy = $state(false);

  const host = $derived.by(() => {
    try {
      return request ? new URL(request.redirect_uri).host : '';
    } catch {
      return '';
    }
  });

  async function load() {
    try {
      request = await client.get<ConsentRequest>(`/oauth/request?${query}`);
    } catch (e) {
      error = errorText(e);
    }
  }
  void load();

  async function decide(action: 'approve' | 'deny') {
    busy = true;
    error = '';
    try {
      const res = await client.post<{ redirect_to: string }>(`/oauth/${action}`, { query });
      ondone(res.redirect_to);
    } catch (e) {
      error = errorText(e);
    } finally {
      busy = false;
    }
  }
</script>

<PageHead title="Connect an agent" />
{#if request}
  <div class="panel stack decision" aria-busy={busy ? 'true' : undefined}>
    <p class="decision-ask">
      <Icon name="bot" size={20} />
      <span><strong>{request.client.name}</strong> wants to use <strong class="accent">{request.resource_name}</strong> as you.</span>
    </p>
    <p class="row">Scope: <Tag>{request.scope}</Tag></p>
    <p>If you allow it, the agent acts <strong>with your rights</strong>, limited to this scope. You can revoke it any time.</p>
    {#if host}
      <p class="muted"><Icon name="external-link" /> You return to <code>{host}</code> afterwards.</p>
    {/if}
    {#if error}<Status>{error}</Status>{/if}
    <div class="form-actions">
      <Button icon="x" onclick={() => decide('deny')} disabled={busy}>Deny</Button>
      <Button icon="check" variant="primary" onclick={() => decide('approve')} disabled={busy}>Allow</Button>
    </div>
  </div>
{:else if error}
  <Status>{error}</Status>
{:else}
  <Skeleton kind="text" count={3} label="Loading the request…" />
{/if}
