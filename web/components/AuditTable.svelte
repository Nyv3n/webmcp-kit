<script lang="ts">
  // The audit log for admins: newest first, filtered by action, outcome and actor, paged by cursor.
  import { errorText, type ApiClient } from '../lib/api';
  import Badge from './Badge.svelte';
  import Button from './Button.svelte';
  import Empty from './Empty.svelte';
  import Field from './Field.svelte';
  import Pager from './Pager.svelte';
  import Skeleton from './Skeleton.svelte';
  import Status from './Status.svelte';
  import Time from './Time.svelte';

  interface Entry {
    id: number;
    at: string;
    actor: string;
    action: string;
    target_type: string;
    target: string;
    outcome: 'ok' | 'denied' | 'failed';
    remote_addr: string;
    request_id: string;
    detail: Record<string, unknown>;
  }
  interface Props {
    client: ApiClient;
    /** Action names offered in the filter; without them the filter is a text field. */
    actions?: string[];
    pageSize?: number;
  }
  let { client, actions, pageSize = 50 }: Props = $props();

  const tones = { ok: 'success', denied: 'warning', failed: 'danger' } as const;

  let entries = $state<Entry[]>([]);
  let cursor = $state<string | null>(null);
  let loaded = $state(false);
  let busy = $state(false);
  let error = $state('');
  let action = $state('');
  let outcome = $state('');
  let actor = $state('');
  let applied = { action: '', outcome: '', actor: '' };

  async function load(more = false) {
    busy = true;
    error = '';
    try {
      const q = new URLSearchParams({ limit: String(pageSize) });
      if (applied.action) q.set('action', applied.action);
      if (applied.outcome) q.set('outcome', applied.outcome);
      if (applied.actor) q.set('actor', applied.actor);
      if (more && cursor) q.set('cursor', cursor);
      const page = await client.get<{ items: Entry[]; next_cursor: string | null }>(`/audit?${q}`);
      // Entries added meanwhile can shift a page; show each entry once.
      const seen = new Set(entries.map((x) => x.id));
      entries = more ? [...entries, ...page.items.filter((x) => !seen.has(x.id))] : page.items;
      cursor = page.next_cursor;
    } catch (e) {
      error = errorText(e);
    } finally {
      loaded = true;
      busy = false;
    }
  }
  void load();

  function submit(e: SubmitEvent) {
    e.preventDefault();
    applied = { action, outcome, actor: actor.trim() };
    void load();
  }

  function detailText(d: Record<string, unknown>): string {
    return Object.entries(d ?? {})
      .filter(([, v]) => v !== '' && v !== null && v !== undefined)
      .map(([k, v]) => `${k}: ${typeof v === 'object' ? JSON.stringify(v) : String(v)}`)
      .join(', ');
  }
</script>

<section class="stack">
  <form class="form-inline" onsubmit={submit}>
    <Field label="Action">
      {#snippet children(f)}
        {#if actions}
          <select class="input" id={f.id} bind:value={action}>
            <option value="">All actions</option>
            {#each actions as a (a)}<option value={a}>{a}</option>{/each}
          </select>
        {:else}
          <input class="input" id={f.id} bind:value={action} placeholder="e.g. signin.ok" />
        {/if}
      {/snippet}
    </Field>
    <Field label="Outcome">
      {#snippet children(f)}
        <select class="input" id={f.id} bind:value={outcome}>
          <option value="">All outcomes</option>
          <option value="ok">ok</option>
          <option value="denied">denied</option>
          <option value="failed">failed</option>
        </select>
      {/snippet}
    </Field>
    <Field label="Actor">
      {#snippet children(f)}
        <input class="input" id={f.id} bind:value={actor} placeholder="Email, system, anonymous" />
      {/snippet}
    </Field>
    <Button icon="list-filter" type="submit">Filter</Button>
  </form>

  {#if error}<Status>{error}</Status>{/if}

  {#if !loaded}
    <Skeleton kind="rows" count={8} label="Loading the audit log…" />
  {:else if entries.length === 0 && !error}
    <Empty>No entries match.</Empty>
  {:else if entries.length > 0}
    <div class="table-wrap">
      <table class="table table-stack">
        <caption class="sr-only">Audit log, newest first</caption>
        <thead>
          <tr>
            <th scope="col">Time</th>
            <th scope="col">Actor</th>
            <th scope="col">Action</th>
            <th scope="col">Target</th>
            <th scope="col">Outcome</th>
            <th scope="col">Details</th>
          </tr>
        </thead>
        <tbody>
          {#each entries as e (e.id)}
            <tr>
              <td data-label="Time" class="nowrap"><Time iso={e.at} mode="exact" /></td>
              <td data-label="Actor"><code>{e.actor}</code></td>
              <td data-label="Action"><strong>{e.action}</strong></td>
              <td data-label="Target">{#if e.target}<code>{e.target}</code>{/if}</td>
              <td data-label="Outcome"><Badge tone={tones[e.outcome] ?? 'neutral'}>{e.outcome}</Badge></td>
              <td data-label="Details" class="muted">{detailText(e.detail)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if cursor}<Pager what="entries" {busy} onclick={() => load(true)} />{/if}
  {/if}
</section>
