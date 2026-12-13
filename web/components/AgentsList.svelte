<script lang="ts">
  // The agents the signed-in person approved, with revoke.
  import { errorText, type ApiClient } from '../lib/api';
  import { confirmAction } from '../lib/confirm.svelte';
  import { toast } from '../lib/toast.svelte';
  import Button from './Button.svelte';
  import Empty from './Empty.svelte';
  import Skeleton from './Skeleton.svelte';
  import Status from './Status.svelte';
  import Tag from './Tag.svelte';
  import Time from './Time.svelte';

  interface Agent {
    id: number;
    client_name: string;
    resource: string;
    scope: string;
    created_at: string;
    last_used_at: string | null;
  }
  interface Props {
    client: ApiClient;
    /** Called after a revoke. */
    onchange?: () => void;
  }
  let { client, onchange }: Props = $props();

  let agents = $state<Agent[] | null>(null);
  let error = $state('');
  let busy = $state(0);

  async function load() {
    try {
      agents = (await client.get<{ items: Agent[] }>('/agents')).items;
    } catch (e) {
      error = errorText(e);
    }
  }
  void load();

  async function revoke(a: Agent) {
    const ok = await confirmAction({
      title: 'Revoke agent',
      question: 'Revoke {}?',
      object: a.client_name,
      consequence: 'It loses access immediately and must be approved again.',
      severity: 'danger',
      confirm: 'Revoke',
      icon: 'ban',
    });
    if (!ok) return;
    busy = a.id;
    error = '';
    try {
      await client.del(`/agents/${a.id}`);
      await load();
      toast(`${a.client_name} was revoked.`);
      onchange?.();
    } catch (e) {
      error = errorText(e);
    } finally {
      busy = 0;
    }
  }
</script>

<section class="stack" aria-labelledby="agents-heading">
  <h2 id="agents-heading">Connected agents</h2>
  <p class="muted">
    Agents act <strong>with your rights</strong>, limited to the scope you approved. Revoking ends their access immediately.
  </p>
  {#if error}<Status>{error}</Status>{/if}
  {#if agents && agents.length === 0}
    <Empty>No agents are connected.</Empty>
  {:else if agents}
    <ul class="list">
      {#each agents as a (a.id)}
        <li class="spread">
          <div class="stack-sm">
            <strong>{a.client_name}</strong>
            <span class="muted">{a.resource}</span>
            <span class="row">
              <Tag icon="key-round">{a.scope}</Tag>
              <span class="muted">Last used:</span>
              {#if a.last_used_at}<Time iso={a.last_used_at} />{:else}<span class="muted">never</span>{/if}
            </span>
          </div>
          <Button icon="ban" size="sm" variant="danger" aria-label="Revoke {a.client_name}" onclick={() => revoke(a)} disabled={busy === a.id}
            >Revoke</Button
          >
        </li>
      {/each}
    </ul>
  {:else if !error}
    <Skeleton kind="rows" count={2} label="Loading agents…" />
  {/if}
</section>
