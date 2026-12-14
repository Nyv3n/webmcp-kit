<script lang="ts">
  // An audit log, newest first, filtered by action, outcome and actor, paged by cursor. By default the
  // admin log at /audit; apps point it at their own endpoint with the same query and page shape.
  import { untrack } from 'svelte';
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
    /**
     * API path of the audit endpoint (default the admin log, `/audit`), e.g. `/projects/tools/audit`. It answers
     * GET <path>?limit=&action=&outcome=&actor=&cursor= with { items, next_cursor }; the table reloads when it changes.
     */
    path?: string;
    /** Show the action, outcome and actor filters (default true); false for an endpoint without them. */
    filters?: boolean;
    /** Action names offered in the filter; without them the filter is a text field. */
    actions?: string[];
    pageSize?: number;
  }
  let { client, path = '/audit', filters = true, actions, pageSize = 50 }: Props = $props();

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
  // Only the latest request may update the table (a path change can overtake an answer in flight).
  let latest = 0;

  async function load(more = false) {
    const mine = ++latest;
    busy = true;
    error = '';
    try {
      const q = new URLSearchParams({ limit: String(pageSize) });
      if (applied.action) q.set('action', applied.action);
      if (applied.outcome) q.set('outcome', applied.outcome);
      if (applied.actor) q.set('actor', applied.actor);
      if (more && cursor) q.set('cursor', cursor);
      const page = await client.get<{ items: Entry[]; next_cursor: string | null }>(`${path}?${q}`);
      if (mine !== latest) return;
      // Entries added meanwhile can shift a page; show each entry once.
      const seen = new Set(entries.map((x) => x.id));
      entries = more ? [...entries, ...page.items.filter((x) => !seen.has(x.id))] : page.items;
      cursor = page.next_cursor;
    } catch (e) {
      if (mine === latest) error = errorText(e);
    } finally {
      if (mine === latest) {
        loaded = true;
        busy = false;
      }
    }
  }
  // Load on start and again from the first page whenever the endpoint changes.
  $effect(() => {
    void path;
    untrack(() => {
      entries = [];
      cursor = null;
      loaded = false;
      void load();
    });
  });

  // Filters apply live: a choice at once, typed text after a pause (the same 250 ms as Combobox), Enter at once.
  let timer: ReturnType<typeof setTimeout> | undefined;
  function apply() {
    clearTimeout(timer);
    const next = { action, outcome, actor: actor.trim() };
    if (next.action === applied.action && next.outcome === applied.outcome && next.actor === applied.actor) return;
    applied = next;
    cursor = null;
    void load();
  }
  function applySoon() {
    clearTimeout(timer);
    timer = setTimeout(apply, 250);
  }
  function submit(e: SubmitEvent) {
    e.preventDefault();
    apply();
  }
  $effect(() => () => clearTimeout(timer));

  function detailText(d: Record<string, unknown>): string {
    return Object.entries(d ?? {})
      .filter(([, v]) => v !== '' && v !== null && v !== undefined)
      .map(([k, v]) => `${k}: ${typeof v === 'object' ? JSON.stringify(v) : String(v)}`)
      .join(', ');
  }
</script>

<section class="stack">
  {#if filters}
    <form class="form-inline" onsubmit={submit}>
      <Field label="Action">
        {#snippet children(f)}
          {#if actions}
            <select class="input" id={f.id} bind:value={action} onchange={apply}>
              <option value="">All actions</option>
              {#each actions as a (a)}<option value={a}>{a}</option>{/each}
            </select>
          {:else}
            <input class="input" id={f.id} bind:value={action} oninput={applySoon} placeholder="e.g. signin.ok" />
          {/if}
        {/snippet}
      </Field>
      <Field label="Outcome">
        {#snippet children(f)}
          <select class="input" id={f.id} bind:value={outcome} onchange={apply}>
            <option value="">All outcomes</option>
            <option value="ok">ok</option>
            <option value="denied">denied</option>
            <option value="failed">failed</option>
          </select>
        {/snippet}
      </Field>
      <Field label="Actor">
        {#snippet children(f)}
          <input class="input" id={f.id} bind:value={actor} oninput={applySoon} placeholder="Email, system, anonymous" />
        {/snippet}
      </Field>
    </form>
  {/if}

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
              <td data-label="Target">
                {#if e.target}<code>{e.target}</code>{/if}
              </td>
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
