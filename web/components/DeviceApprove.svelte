<script lang="ts" module>
  /** One field of the app's device form (the server's `form` schema). */
  export interface DeviceField {
    name: string;
    label: string;
    type: 'string' | 'enum' | 'int' | 'bool';
    required?: boolean;
    enum?: string[];
    min?: number;
    max?: number;
  }
  /** What an app's own `fields` snippet receives: the schema, the values to fill and field errors. */
  export interface DeviceFormState {
    schema: DeviceField[];
    values: Record<string, unknown>;
    errors: Record<string, string>;
  }
</script>

<script lang="ts">
  // Device sign-in: a script showed the person a code; they confirm it here and approve or deny the
  // script's credential, which then acts with their rights. Deny is the default; Approve is primary.
  import type { Snippet } from 'svelte';
  import { ApiError, errorText, type ApiClient } from '../lib/api';
  import Button from './Button.svelte';
  import Field from './Field.svelte';
  import Icon from './Icon.svelte';
  import PageHead from './PageHead.svelte';
  import Skeleton from './Skeleton.svelte';
  import Status from './Status.svelte';
  import Tag from './Tag.svelte';
  import Time from './Time.svelte';

  interface DeviceRequest {
    user_code: string;
    client_name: string;
    hints: Record<string, unknown>;
    expires_at: string;
    status: string;
    form: DeviceField[];
  }
  interface Props {
    client: ApiClient;
    /** The code from the link (`/#/device?code=…`); without it the person types it. */
    code?: string;
    /** The app's own form; by default the server's `form` schema is rendered. */
    fields?: Snippet<[DeviceFormState]>;
    ondone: (result: 'approved' | 'denied') => void;
  }
  let { client, code = '', fields, ondone }: Props = $props();

  const alphabet = 'BCDFGHJKLMNPQRSTVWXZ23456789';
  /** Upper-cases, keeps code characters and inserts the dash: "wdjb mjht" → "WDJB-MJHT". */
  function normalise(raw: string): string {
    const chars = [...raw.toUpperCase()].filter((c) => alphabet.includes(c)).slice(0, 8).join('');
    return chars.length > 4 ? `${chars.slice(0, 4)}-${chars.slice(4)}` : chars;
  }

  // svelte-ignore state_referenced_locally
  let entered = $state(normalise(code));
  let request = $state<DeviceRequest | null>(null);
  let values = $state<Record<string, unknown>>({});
  let errors = $state<Record<string, string>>({});
  let error = $state('');
  let expired = $state(false);
  let busy = $state(false);
  let loading = $state(false);

  const hints = $derived(request ? Object.entries(request.hints ?? {}).filter(([k]) => k !== 'scope') : []);

  function gone(e: unknown): boolean {
    return e instanceof ApiError && (e.status === 404 || e.status === 410);
  }

  async function load() {
    if (!/^[A-Z0-9]{4}-[A-Z0-9]{4}$/.test(entered)) {
      error = 'Enter the 8-character code the script shows, for example WDJB-MJHT.';
      return;
    }
    loading = true;
    error = '';
    expired = false;
    try {
      request = await client.get<DeviceRequest>(`/device/${entered}`);
      const v: Record<string, unknown> = {};
      for (const f of request.form ?? []) v[f.name] = f.type === 'bool' ? false : '';
      values = v;
    } catch (e) {
      if (gone(e)) expired = true;
      else error = errorText(e);
    } finally {
      loading = false;
    }
  }
  // The code given by the link is loaded once, at mount; later prop changes do not reload.
  // svelte-ignore state_referenced_locally
  if (normalise(code)) void load();

  /** The values to send: empty optional fields left out, numbers as numbers. */
  function payload(): Record<string, unknown> {
    const out: Record<string, unknown> = {};
    for (const f of request?.form ?? []) {
      const v = values[f.name];
      if (f.type === 'bool') out[f.name] = v === true;
      else if (v === '' || v === undefined || v === null) continue;
      else if (f.type === 'int') out[f.name] = typeof v === 'number' ? v : Number(v);
      else out[f.name] = v;
    }
    return out;
  }

  async function decide(action: 'approve' | 'deny') {
    if (!request) return;
    busy = true;
    error = '';
    errors = {};
    try {
      if (action === 'approve') await client.post(`/device/${request.user_code}/approve`, payload());
      else await client.post(`/device/${request.user_code}/deny`);
      ondone(action === 'approve' ? 'approved' : 'denied');
    } catch (e) {
      if (gone(e)) {
        expired = true;
        request = null;
      } else if (e instanceof ApiError && e.problem?.field) {
        errors = { [e.problem.field]: errorText(e) };
      } else {
        error = errorText(e);
      }
    } finally {
      busy = false;
    }
  }
</script>

<PageHead title="Sign in a script" />
{#if expired}
  <Status kind="warning">This code has expired, was already used or is not known; start the script again to get a new code.</Status>
{:else if request}
  <form class="panel stack decision" aria-busy={busy ? 'true' : undefined} onsubmit={(e) => { e.preventDefault(); void decide('approve'); }}>
    <p class="decision-ask">
      <Icon name="key-round" size={20} />
      <span><strong>{request.client_name}</strong> asks for a credential that acts <strong>as you</strong>.</span>
    </p>
    <p class="row">Code: <Tag>{request.user_code}</Tag></p>
    {#if hints.length}
      <dl class="stack-sm">
        {#each hints as [name, value] (name)}
          <div class="row"><dt class="muted">{name}</dt><dd>{String(value)}</dd></div>
        {/each}
      </dl>
    {/if}
    <p class="muted">The code expires <Time iso={request.expires_at} mode="until" />. Approve only if you started this script yourself.</p>
    {#if fields}
      {@render fields({ schema: request.form ?? [], values, errors })}
    {:else}
      {#each request.form ?? [] as f (f.name)}
        <Field label={f.label} error={errors[f.name]}>
          {#snippet children({ id, describedby, invalid })}
            {#if f.type === 'bool'}
              <input {id} class="check" type="checkbox" aria-describedby={describedby} aria-invalid={invalid}
                checked={values[f.name] === true} onchange={(e) => (values[f.name] = e.currentTarget.checked)} />
            {:else if f.type === 'enum'}
              <select {id} class="input" required={f.required} aria-describedby={describedby} aria-invalid={invalid}
                value={values[f.name]} onchange={(e) => (values[f.name] = e.currentTarget.value)}>
                {#if !f.required}<option value="">–</option>{/if}
                {#each f.enum ?? [] as option (option)}<option value={option}>{option}</option>{/each}
              </select>
            {:else if f.type === 'int'}
              <input {id} class="input input-narrow" type="number" step="1" min={f.min} max={f.max} required={f.required}
                aria-describedby={describedby} aria-invalid={invalid} value={values[f.name]}
                oninput={(e) => (values[f.name] = e.currentTarget.value === '' ? '' : Number(e.currentTarget.value))} />
            {:else}
              <input {id} class="input" type="text" minlength={f.min || undefined} maxlength={f.max || undefined} required={f.required}
                aria-describedby={describedby} aria-invalid={invalid} value={values[f.name]}
                oninput={(e) => (values[f.name] = e.currentTarget.value)} />
            {/if}
          {/snippet}
        </Field>
      {/each}
    {/if}
    {#if error}<Status>{error}</Status>{/if}
    <div class="form-actions">
      <Button icon="x" onclick={() => decide('deny')} disabled={busy}>Deny</Button>
      <Button icon="check" variant="primary" onclick={() => decide('approve')} disabled={busy}>Approve</Button>
    </div>
  </form>
{:else if loading}
  <Skeleton kind="text" count={3} label="Loading the request…" />
{:else}
  <form class="panel stack narrow" onsubmit={(e) => { e.preventDefault(); void load(); }}>
    <p>Enter the code the script shows.</p>
    <Field label="Code" error={error || undefined}>
      {#snippet children({ id, describedby, invalid })}
        <input {id} class="input input-narrow mono" type="text" inputmode="text" autocomplete="one-time-code" autocapitalize="characters"
          spellcheck="false" placeholder="XXXX-XXXX" pattern="[A-Za-z0-9]{'{4}'}-?[A-Za-z0-9]{'{4}'}" maxlength="9" required
          aria-describedby={describedby} aria-invalid={invalid} value={entered}
          oninput={(e) => { entered = normalise(e.currentTarget.value); e.currentTarget.value = entered; }} />
      {/snippet}
    </Field>
    <div class="form-actions">
      <Button icon="send" variant="primary" type="submit">Continue</Button>
    </div>
  </form>
{/if}
