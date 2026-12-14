<script lang="ts" module>
  /** One match: value is what the app stores, label what the person reads, detail a muted second part. */
  export interface ComboboxOption {
    value: string;
    label: string;
    detail?: string;
  }
  /** One page of matches from an async search; next_cursor is null on the last page. */
  export interface ComboboxPage {
    items: ComboboxOption[];
    next_cursor: string | null;
  }
  /** search answers the matches for query, from cursor on (null: the first page); limit is the page size. */
  export type ComboboxSearch = (
    query: string,
    cursor: string | null,
    opts: { limit: number; signal: AbortSignal },
  ) => Promise<ComboboxPage>;
</script>

<script lang="ts">
  // Type-to-filter input with a list of matches (ARIA 1.2 combobox with a listbox popup). Matches come
  // from a sync list (options) or an async search(query, cursor, { limit, signal }); async calls wait for a
  // pause in typing (debounce) and a late answer to an older query is dropped. At most pageSize matches
  // show; "Show more" pages on (from the loaded matches, then with the cursor). Keys: ArrowDown/ArrowUp
  // open and move (wrapping), Home/End jump once a match is highlighted, Enter chooses the highlighted
  // match or, with none, calls onsubmit with the text, Escape closes the list (a second Escape clears the
  // text) without closing a dialog around it. Use it inside Field (id, describedby, invalid) or with label.
  import { errorText } from '../lib/api';
  import { anchorPopup } from '../lib/position';
  import Status from './Status.svelte';

  interface Props {
    /** Accessible name when the combobox is not inside a Field; also names the list. */
    label?: string;
    /** From Field: the control's id, the ids that describe it, and whether it is invalid. */
    id?: string;
    describedby?: string;
    invalid?: 'true';
    /** Sync matches: filtered by label, value and detail, ignoring case. */
    options?: ComboboxOption[];
    /** Async matches; takes precedence over options. */
    search?: ComboboxSearch;
    /** Matches per page (default 10). */
    pageSize?: number;
    /** Milliseconds to wait after typing before search is called (default 250; 0 calls at once). */
    debounce?: number;
    /** The text in the field. */
    query?: string;
    /** The value of the chosen match; '' when none or after the field was cleared. */
    value?: string;
    placeholder?: string;
    disabled?: boolean;
    /** Shown when nothing matches (default "No matches."). */
    emptyText?: string;
    /** A match was chosen, or null when the field was cleared. */
    onselect?: (option: ComboboxOption | null) => void;
    /** Enter with no highlighted match, with the text as typed. */
    onsubmit?: (query: string) => void;
  }
  let {
    label,
    id,
    describedby,
    invalid,
    options,
    search,
    pageSize = 10,
    debounce = 250,
    query = $bindable(''),
    value = $bindable(''),
    placeholder,
    disabled = false,
    emptyText = 'No matches.',
    onselect,
    onsubmit,
  }: Props = $props();

  const uid = $props.id();
  const inputId = $derived(id ?? `${uid}-input`);
  const listId = `${uid}-list`;

  let open = $state(false);
  /** Every match loaded for the current text; the first `shown` are visible. */
  let buffer = $state<ComboboxOption[]>([]);
  let shown = $state(0);
  let cursor = $state<string | null>(null);
  let loading = $state(false);
  let error = $state('');
  /** Highlighted row: an index into the visible matches, or visible.length for "Show more"; -1 for none. */
  let active = $state(-1);

  const visible = $derived(buffer.slice(0, shown));
  const hasMore = $derived(buffer.length > shown || cursor !== null);
  /** The "Show more" row, hidden while a page loads. */
  const moreRow = $derived(hasMore && !loading);
  const rows = $derived(visible.length + (moreRow ? 1 : 0));
  let input: HTMLInputElement | undefined = $state();
  let pop: HTMLElement | undefined = $state();

  let seq = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let ctrl: AbortController | null = null;

  function cancel() {
    clearTimeout(timer);
    ctrl?.abort();
    ctrl = null;
    seq++;
    loading = false;
  }

  function filter(q: string): ComboboxOption[] {
    const needle = q.trim().toLowerCase();
    if (!needle) return options ?? [];
    return (options ?? []).filter((o) =>
      [o.label, o.value, o.detail ?? ''].some((s) => s.toLowerCase().includes(needle)),
    );
  }

  async function fetchPage(q: string, from: string | null) {
    if (!search) return;
    ctrl?.abort();
    const my = ++seq;
    const c = new AbortController();
    ctrl = c;
    loading = true;
    error = '';
    try {
      const page = await search(q, from, { limit: pageSize, signal: c.signal });
      if (my !== seq) return;
      if (from === null) {
        buffer = page.items;
        shown = pageSize;
      } else {
        const seen = new Set(buffer.map((o) => o.value));
        buffer = [...buffer, ...page.items.filter((o) => !seen.has(o.value))];
        shown += pageSize;
      }
      cursor = page.next_cursor;
    } catch (e) {
      if (my !== seq) return;
      error = errorText(e);
      if (from === null) {
        buffer = [];
        cursor = null;
      }
    } finally {
      if (my === seq) loading = false;
    }
  }

  /** refresh loads the first page of matches for the current text. */
  function refresh() {
    active = -1;
    error = '';
    if (!search) {
      cancel();
      buffer = filter(query);
      shown = pageSize;
      cursor = null;
      return;
    }
    cancel();
    const q = query;
    if (debounce <= 0) void fetchPage(q, null);
    else {
      loading = true;
      timer = setTimeout(() => void fetchPage(q, null), debounce);
    }
  }

  async function more() {
    const first = visible.length;
    if (buffer.length > shown) shown += pageSize;
    else if (cursor !== null) await fetchPage(query, cursor);
    active = Math.min(first, rows - 1);
  }

  function choose(o: ComboboxOption) {
    cancel();
    query = o.label;
    value = o.value;
    open = false;
    active = -1;
    onselect?.(o);
  }

  function close() {
    cancel();
    open = false;
    active = -1;
  }

  function oninput(e: Event) {
    query = (e.currentTarget as HTMLInputElement).value;
    open = true;
    if (query === '' && value !== '') {
      value = '';
      onselect?.(null);
    }
    refresh();
  }

  function onkeydown(e: KeyboardEvent) {
    switch (e.key) {
      case 'ArrowDown':
      case 'ArrowUp': {
        e.preventDefault();
        if (!open) {
          open = true;
          refresh();
          if (!search && rows > 0) active = e.key === 'ArrowDown' ? 0 : rows - 1;
          return;
        }
        if (rows === 0) return;
        if (e.key === 'ArrowDown') active = (active + 1) % rows;
        else active = active <= 0 ? rows - 1 : active - 1;
        return;
      }
      case 'Home':
      case 'End':
        if (!open || active < 0 || rows === 0) return; // move the caret in the text
        e.preventDefault();
        active = e.key === 'Home' ? 0 : rows - 1;
        return;
      case 'Enter': {
        if (open && active >= 0) {
          e.preventDefault();
          const o = visible[active];
          if (o) choose(o);
          else void more();
          return;
        }
        if (onsubmit) {
          e.preventDefault();
          close();
          onsubmit(query);
        }
        return;
      }
      case 'Escape':
        if (open) {
          e.preventDefault();
          e.stopPropagation();
          close();
        } else if (query !== '') {
          e.preventDefault();
          e.stopPropagation();
          query = '';
          if (value !== '') {
            value = '';
            onselect?.(null);
          }
        }
        return;
      case 'Tab':
        if (open) close();
        return;
    }
  }

  // Keep the highlighted match in view.
  $effect(() => {
    if (active < 0) return;
    document.getElementById(`${uid}-opt-${active}`)?.scrollIntoView?.({ block: 'nearest' });
  });

  // A direct listener, not a delegated one: Escape must stop before it reaches a dialog around the field.
  $effect(() => {
    const el = input;
    if (!el) return;
    el.addEventListener('keydown', onkeydown);
    return () => el.removeEventListener('keydown', onkeydown);
  });

  // The list is fixed under the field, so a dialog body or a scrolling table cannot clip it.
  $effect(() => {
    if (!open || !pop || !input) return;
    return anchorPopup(input, pop, { align: 'stretch', gap: 4 });
  });

  $effect(() => () => cancel());
</script>

<div class="combobox">
  <input
    class="input"
    type="text"
    role="combobox"
    id={inputId}
    aria-label={id ? undefined : label}
    aria-describedby={describedby}
    aria-invalid={invalid}
    aria-autocomplete="list"
    aria-expanded={open}
    aria-controls={listId}
    aria-activedescendant={open && active >= 0 ? `${uid}-opt-${active}` : undefined}
    autocomplete="off"
    spellcheck="false"
    {placeholder}
    {disabled}
    value={query}
    {oninput}
    onblur={close}
    bind:this={input}
  />
  {#if open}
    <!-- Pressing in the list keeps the focus in the field. -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="combobox-pop" bind:this={pop} onmousedown={(e) => e.preventDefault()}>
      <ul role="listbox" id={listId} aria-label={label}>
        {#each visible as o, i (o.value)}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <li
            role="option"
            id="{uid}-opt-{i}"
            class="combobox-option"
            aria-selected={i === active}
            tabindex="-1"
            onclick={() => choose(o)}
          >
            <span>{o.label}</span>{#if o.detail}<span class="combobox-detail">{o.detail}</span>{/if}
          </li>
        {/each}
        {#if moreRow}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <li
            role="option"
            id="{uid}-opt-{visible.length}"
            class="combobox-option combobox-more"
            aria-selected={active === visible.length}
            tabindex="-1"
            onclick={() => void more()}
          >
            Show more
          </li>
        {/if}
      </ul>
      {#if loading}
        <p class="combobox-msg" role="status">Searching…</p>
      {:else if error}
        <div class="combobox-msg"><Status>{error}</Status></div>
      {:else if rows === 0}
        <p class="combobox-msg" role="status">{emptyText}</p>
      {/if}
    </div>
  {/if}
</div>
