<script lang="ts">
  // Who may sign in: the allow-list with its accounts. Admins add people (one-field dialog), grant or
  // remove admin, disable or enable accounts, reset a sign-in binding and remove people after seeing
  // what ends with them (sessions, agents, device requests and the app's own credentials). The filter is a
  // Combobox: the table follows what the admin types (after a pause) and the list suggests people; choosing one
  // filters the table to that person.
  import { ApiError, errorText, type ApiClient } from '../lib/api';
  import { confirmAction } from '../lib/confirm.svelte';
  import { toast } from '../lib/toast.svelte';
  import Badge from './Badge.svelte';
  import Button from './Button.svelte';
  import Combobox, { type ComboboxOption, type ComboboxPage } from './Combobox.svelte';
  import Dialog from './Dialog.svelte';
  import Empty from './Empty.svelte';
  import Field from './Field.svelte';
  import Icon from './Icon.svelte';
  import Menu from './Menu.svelte';
  import Pager from './Pager.svelte';
  import Skeleton from './Skeleton.svelte';
  import Status from './Status.svelte';
  import Tag from './Tag.svelte';
  import Time from './Time.svelte';

  interface AccountView {
    id: number;
    name: string;
    admin: boolean;
    disabled: boolean;
    last_login_at: string | null;
  }
  interface Entry {
    email: string;
    source: string;
    added_by: string;
    added_at: string;
    note: string;
    account: AccountView | null;
  }
  interface Impact {
    sessions: number;
    agents: number;
    device_requests: number;
    app: { kind: string; label: string; count: number; items: { name: string; hint: string }[] }[];
    last_admin: boolean;
  }
  interface Props {
    client: ApiClient;
    /** The signed-in admin. */
    me: { email: string };
    /** Called after every change. */
    onchange?: () => void;
  }
  let { client, me, onchange }: Props = $props();

  let entries = $state<Entry[]>([]);
  let cursor = $state<string | null>(null);
  let loaded = $state(false);
  let busy = $state(false);
  let error = $state('');
  let applied = '';

  let adding = $state(false);
  let addEmail = $state('');
  let addError = $state('');
  let addBusy = $state(false);

  const enc = encodeURIComponent;

  /** problemText adds the server's suggestion to its message. */
  function problemText(e: unknown): string {
    const s = e instanceof ApiError ? e.problem?.suggestion : undefined;
    return s ? `${errorText(e)} (${s})` : errorText(e);
  }

  async function load(more = false) {
    busy = true;
    try {
      const path = `/allowlist?q=${enc(applied)}` + (more && cursor ? `&cursor=${enc(cursor)}` : '');
      const page = await client.get<{ items: Entry[]; next_cursor: string | null }>(path);
      // Entries added meanwhile can shift a page; show each person once.
      const seen = new Set(entries.map((x) => x.email));
      entries = more ? [...entries, ...page.items.filter((x) => !seen.has(x.email))] : page.items;
      cursor = page.next_cursor;
    } catch (e) {
      error = problemText(e);
    } finally {
      loaded = true;
      busy = false;
    }
  }
  void load();

  async function changed(message: string) {
    toast(message);
    await load();
    onchange?.();
  }

  /**
   * suggest answers the people matching what the admin types, for the filter's list. The first page of an
   * answer also becomes the table: the filter applies live, after the Combobox's pause in typing, with one
   * request for both.
   */
  async function suggest(q: string, from: string | null): Promise<ComboboxPage> {
    const path = `/allowlist?q=${enc(q.trim())}` + (from ? `&cursor=${enc(from)}` : '');
    const page = await client.get<{ items: Entry[]; next_cursor: string | null }>(path);
    if (from === null) {
      applied = q.trim();
      entries = page.items;
      cursor = page.next_cursor;
      error = '';
    }
    return {
      items: page.items.map((x) => ({ value: x.email, label: x.email, detail: x.account?.name || undefined })),
      next_cursor: page.next_cursor,
    };
  }

  /** applyFilter shows the table for a chosen person, typed text (Enter) or everyone (cleared). */
  function applyFilter(q: string) {
    applied = q.trim();
    cursor = null;
    void load();
  }

  function openAdd() {
    addEmail = '';
    addError = '';
    adding = true;
  }

  async function add() {
    addBusy = true;
    addError = '';
    try {
      await client.post('/allowlist', { email: addEmail.trim() });
      adding = false;
      await changed(`${addEmail.trim()} can now sign in.`);
    } catch (e) {
      addError = problemText(e);
    } finally {
      addBusy = false;
    }
  }

  async function patch(entry: Entry, body: { admin?: boolean; disabled?: boolean }, done: string) {
    if (!entry.account) return;
    error = '';
    try {
      await client.patch(`/accounts/${entry.account.id}`, body);
      await changed(done);
    } catch (e) {
      error = problemText(e);
    }
  }

  async function resetBinding(entry: Entry) {
    const ok = await confirmAction({
      title: 'Reset sign-in',
      question: 'Reset the sign-in of {}?',
      object: entry.email,
      consequence: 'Their next sign-in binds the account to the identity they use then.',
      severity: 'warning',
      confirm: 'Reset',
      icon: 'rotate-ccw',
    });
    if (!ok) return;
    error = '';
    try {
      await client.post(`/allowlist/${enc(entry.email)}/binding-reset`);
      await changed(`The sign-in of ${entry.email} was reset.`);
    } catch (e) {
      error = problemText(e);
    }
  }

  function count(n: number, word: string): string {
    return `${n} ${word}${n === 1 ? '' : 's'}`;
  }

  function impactText(i: Impact): string {
    const parts = [count(i.sessions, 'session'), count(i.agents, 'agent'), count(i.device_requests, 'device request')];
    for (const a of i.app) {
      const names = a.items.map((it) => it.name).join(', ');
      parts.push(`${a.count} ${a.label.toLowerCase()}${names ? ` (${names})` : ''}`);
    }
    return `Their access ends now: ${parts.join(', ')}.`;
  }

  async function remove(entry: Entry) {
    error = '';
    let impact: Impact;
    try {
      impact = await client.get<Impact>(`/allowlist/${enc(entry.email)}/impact`);
    } catch (e) {
      error = problemText(e);
      return;
    }
    if (impact.last_admin) {
      error = `${entry.email} is the last admin. (grant admin to someone else first)`;
      return;
    }
    const ok = await confirmAction({
      title: 'Remove person',
      question: 'Remove {} from the allow-list?',
      object: entry.email,
      consequence: impactText(impact),
      severity: 'danger',
      confirm: 'Remove',
      icon: 'trash-2',
    });
    if (!ok) return;
    try {
      await client.del(`/allowlist/${enc(entry.email)}`);
      await changed(`${entry.email} was removed.`);
    } catch (e) {
      error = problemText(e);
    }
  }
</script>

<section class="stack" aria-labelledby="allowlist-heading">
  <div class="section-head">
    <h2 id="allowlist-heading">People who may sign in</h2>
    <Button icon="plus" variant="primary" onclick={openAdd}>Add person</Button>
  </div>

  <div class="form-inline" role="search">
    <Field label="Filter">
      {#snippet children(f)}
        <Combobox
          id={f.id}
          describedby={f.describedby}
          label="People"
          placeholder="Email or name"
          search={suggest}
          onselect={(o: ComboboxOption | null) => applyFilter(o?.value ?? '')}
          onsubmit={applyFilter}
        />
      {/snippet}
    </Field>
  </div>

  {#if error}<Status>{error}</Status>{/if}

  {#if !loaded}
    <Skeleton kind="rows" count={4} label="Loading the allow-list…" />
  {:else if entries.length === 0}
    <Empty>Nobody matches.</Empty>
  {:else}
    <div class="table-wrap">
      <table class="table table-stack">
        <caption class="sr-only">People on the allow-list</caption>
        <thead>
          <tr>
            <th scope="col">Person</th>
            <th scope="col">Access</th>
            <th scope="col">Last sign-in</th>
            <th scope="col">Added</th>
            <th scope="col"><span class="sr-only">Actions</span></th>
          </tr>
        </thead>
        <tbody>
          {#each entries as e (e.email)}
            {@const a = e.account}
            <tr class:dim={a?.disabled}>
              <td data-label="Person">
                <strong>{e.email}</strong>{#if e.email === me.email}&nbsp;<Tag>you</Tag>{/if}
                {#if a?.name}<div class="muted">{a.name}</div>{/if}
              </td>
              <td data-label="Access">
                {#if a?.disabled}<Badge tone="warning" icon="ban">Disabled</Badge>
                {:else if a?.admin}<Badge tone="accent" icon="shield">Admin</Badge>
                {:else if a}<Badge>Member</Badge>
                {:else}<Tag>Not signed in yet</Tag>{/if}
              </td>
              <td data-label="Last sign-in" class="muted">
                {#if a?.last_login_at}<Time iso={a.last_login_at} />{:else}never{/if}
              </td>
              <td data-label="Added" class="muted"><Time iso={e.added_at} /> by {e.added_by}</td>
              <td class="actions">
                <Menu label="Actions" icon="ellipsis" triggerClass="btn btn-sm" align="right">
                  {#snippet trigger()}<Icon name="ellipsis" /><span class="sr-only">Actions for {e.email}</span>{/snippet}
                  {#snippet children()}
                    {#if a}
                      {#if a.admin}
                        <button type="button" class="menu-item" onclick={() => patch(e, { admin: false }, `${e.email} is no longer an admin.`)}>
                          <Icon name="shield" size={18} />Remove admin
                        </button>
                      {:else}
                        <button type="button" class="menu-item" onclick={() => patch(e, { admin: true }, `${e.email} is now an admin.`)}>
                          <Icon name="shield" size={18} />Make admin
                        </button>
                      {/if}
                      {#if a.disabled}
                        <button type="button" class="menu-item" onclick={() => patch(e, { disabled: false }, `${e.email} was enabled.`)}>
                          <Icon name="check" size={18} />Enable
                        </button>
                      {:else}
                        <button type="button" class="menu-item" onclick={() => patch(e, { disabled: true }, `${e.email} was disabled.`)}>
                          <Icon name="ban" size={18} />Disable
                        </button>
                      {/if}
                      <button type="button" class="menu-item" onclick={() => resetBinding(e)}><Icon name="rotate-ccw" size={18} />Reset sign-in</button>
                    {/if}
                    <button type="button" class="menu-item danger" onclick={() => remove(e)}><Icon name="trash-2" size={18} />Remove…</button>
                  {/snippet}
                </Menu>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if cursor}<Pager what="people" {busy} onclick={() => load(true)} />{/if}
  {/if}
</section>

{#if adding}
  <Dialog open title="Add person" size="sm" onclose={() => (adding = false)}>
    <Field label="Email" help="The address they sign in with." error={addError}>
      {#snippet children(f)}
        <input
          class="input"
          type="email"
          autocomplete="off"
          id={f.id}
          aria-describedby={f.describedby}
          aria-invalid={f.invalid}
          bind:value={addEmail}
          onkeydown={(ev) => {
            if (ev.key === 'Enter') void add();
          }}
        />
      {/snippet}
    </Field>
    {#snippet actions()}
      <Button icon="x" onclick={() => (adding = false)}>Cancel</Button>
      <Button icon="plus" variant="primary" disabled={addBusy} onclick={add}>Add</Button>
    {/snippet}
  </Dialog>
{/if}
