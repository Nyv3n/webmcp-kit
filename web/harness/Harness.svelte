<script lang="ts">
  // Every kit component on one page, inside the app shell. Sections are routes so focus handling and
  // the document title can be tried with the keyboard.
  import type { Icon as IconEntry } from '../icons';
  import { confirmAction } from '../lib/confirm.svelte';
  import { toast } from '../lib/toast.svelte';
  import AgentsList from '../components/AgentsList.svelte';
  import AllowListAdmin from '../components/AllowListAdmin.svelte';
  import AppShell from '../components/AppShell.svelte';
  import AuditTable from '../components/AuditTable.svelte';
  import Badge from '../components/Badge.svelte';
  import Breadcrumb from '../components/Breadcrumb.svelte';
  import Button from '../components/Button.svelte';
  import Combobox from '../components/Combobox.svelte';
  import ConsentPage from '../components/ConsentPage.svelte';
  import CopyButton from '../components/CopyButton.svelte';
  import Dialog from '../components/Dialog.svelte';
  import Empty from '../components/Empty.svelte';
  import Field from '../components/Field.svelte';
  import Menu from '../components/Menu.svelte';
  import PageHead from '../components/PageHead.svelte';
  import Pager from '../components/Pager.svelte';
  import Secret from '../components/Secret.svelte';
  import SignInCard from '../components/SignInCard.svelte';
  import Skeleton from '../components/Skeleton.svelte';
  import Status from '../components/Status.svelte';
  import Tabs from '../components/Tabs.svelte';
  import Tag from '../components/Tag.svelte';
  import ThemeSelect from '../components/ThemeSelect.svelte';
  import Time from '../components/Time.svelte';
  import { fakeClient } from './fake';

  const logo: IconEntry = [
    ['rect', { x: '3', y: '3', width: '18', height: '18', rx: '4' }],
    ['path', { d: 'M8 12h8' }],
    ['path', { d: 'M12 8v8' }],
  ];
  const product = { name: 'Harness', logo, home: '#/' };
  const nav = [
    { id: 'basics', label: 'Basics', icon: 'boxes' as const, href: '#/' },
    { id: 'forms', label: 'Forms', icon: 'pencil' as const, href: '#/forms' },
    { id: 'feedback', label: 'Feedback', icon: 'info' as const, href: '#/feedback' },
    { id: 'auth', label: 'Sign-in', icon: 'key-round' as const, href: '#/auth' },
    { id: 'admin', label: 'Admin', icon: 'shield' as const, href: '#/admin', admin: true },
  ];

  let hash = $state(location.hash);
  window.addEventListener('hashchange', () => (hash = location.hash));
  const route = $derived(hash.replace(/^#\/?/, '').split('?')[0] || 'basics');

  let tab = $state('one');
  let dialogOpen = $state(false);
  let secretShown = $state(true);
  let busy = $state(false);
  const fruit = ['Apple', 'Apricot', 'Banana', 'Blackberry', 'Blueberry', 'Cherry', 'Date', 'Fig', 'Grape', 'Kiwi', 'Lemon', 'Lime'].map((f) => ({
    value: f.toLowerCase(),
    label: f,
  }));
</script>

{#if route === 'signin'}
  <SignInCard product={{ name: 'Harness', logo }} lead="Sample workspace for the kit's components." returnTo="/#/" />
{:else}
<AppShell
  {product}
  {nav}
  current={route}
  account={{ name: 'Ada Lovelace', email: 'ada@example.org', admin: true }}
  adminMenu={[{ label: 'Allow-list', icon: 'users', href: '#/admin' }]}
  routeKey={route}
  width={route === 'forms' ? 'readable' : 'wide'}
  onsignedout={() => toast('Signed out (harness).')}
>
  {#if route === 'basics'}
    <Breadcrumb items={[{ label: 'Harness', href: '#/' }, { label: 'Basics' }]} />
    <PageHead title="Basics">
      {#snippet badges()}<Badge tone="accent">Kit</Badge>{/snippet}
      {#snippet lead()}Buttons, badges, tags, tabs and menus in <strong>one look</strong>.{/snippet}
      {#snippet actions()}<Button icon="plus" variant="primary" onclick={() => (dialogOpen = true)}>Open dialog</Button>{/snippet}
    </PageHead>
    <div class="panel stack">
      <div class="row">
        <Button icon="check">Default</Button>
        <Button icon="send" variant="primary">Primary</Button>
        <Button icon="trash-2" variant="danger">Danger</Button>
        <Button icon="ban" variant="danger-solid">Danger solid</Button>
        <Button icon="external-link" variant="link" href="#/forms">Link</Button>
        <Button icon="x" iconOnly>Close</Button>
        <Button icon="download" size="sm" disabled>Disabled</Button>
      </div>
      <div class="row">
        <Badge>Neutral</Badge><Badge tone="accent">Accent</Badge><Badge tone="success" icon="circle-check">Success</Badge>
        <Badge tone="warning">Warning</Badge><Badge tone="danger">Danger</Badge><Badge tone="info">Info</Badge>
        <Tag icon="tag">read</Tag><Time iso={new Date(Date.now() - 7_200_000).toISOString()} />
      </div>
      <Tabs label="Example tabs" selected={tab} onselect={(id) => (tab = id)} items={[
        { id: 'one', label: 'One', icon: 'list-filter' },
        { id: 'two', label: 'Two', icon: 'history' },
        { id: 'three', label: 'Three', icon: 'settings' },
      ]} />
      <div class="row">
        <Menu label="Actions" icon="ellipsis">
          {#snippet children()}
            <button type="button" class="menu-item"><span>Rename</span></button>
            <button type="button" class="menu-item danger"><span>Delete</span></button>
          {/snippet}
        </Menu>
        <ThemeSelect />
      </div>
    </div>
  {:else if route === 'forms'}
    <PageHead title="Forms" back={{ href: '#/', label: 'Basics' }} />
    <form class="panel form-grid" onsubmit={(e) => e.preventDefault()}>
      <Field label="Fruit" help="Type to filter; arrows, Enter and Escape work.">
        {#snippet children(f)}
          <Combobox id={f.id} describedby={f.describedby} label="Fruit" pageSize={5} options={fruit} />
        {/snippet}
      </Field>
      <Field label="Attachment">
        {#snippet children(f)}<input class="input" type="file" id={f.id} />{/snippet}
      </Field>
      <Field label="Name" help="Shown to other people.">
        {#snippet children(f)}<input class="input" id={f.id} aria-describedby={f.describedby} />{/snippet}
      </Field>
      <Field label="Email" error="Not an email address.">
        {#snippet children(f)}<input class="input" id={f.id} aria-describedby={f.describedby} aria-invalid={f.invalid} value="nope" />{/snippet}
      </Field>
    </form>
    <div class="copy-block"><pre><code>pnpm --dir web exec vitest run</code></pre><CopyButton text="pnpm --dir web exec vitest run" label="Copy" /></div>
  {:else if route === 'feedback'}
    <PageHead title="Feedback" />
    <Status kind="error">Something failed.</Status>
    <Status kind="warning">Something needs a look.</Status>
    <Status kind="success">Saved.</Status>
    <Status kind="info">For your information.</Status>
    <div class="row">
      <Button icon="check" onclick={() => toast('Saved.')}>Toast</Button>
      <Button icon="circle-alert" onclick={() => toast('Could not save.', 'error')}>Error toast</Button>
      <Button icon="trash-2" variant="danger" onclick={() => confirmAction({ title: 'Delete item', question: 'Delete {}?', object: 'sample', consequence: 'This cannot be undone.', confirm: 'Delete', icon: 'trash-2' })}>Confirm</Button>
    </div>
    {#if secretShown}
      <Secret secret="abc_0123456789" copyLabel="Copy token" ondone={() => (secretShown = false)}>New token for <strong>the build server</strong></Secret>
    {/if}
    <Empty>Nothing here yet.{#snippet action()}<Button icon="plus">Add</Button>{/snippet}</Empty>
    <Skeleton kind="text" count={3} />
    <Pager what="entries" {busy} onclick={() => (busy = !busy)} />
  {:else if route === 'auth'}
    <p><a href="#/signin">Show the sign-in card</a> (outside the shell).</p>
    <ConsentPage client={fakeClient} query="client_id=dyn_1" ondone={() => toast('Consent answered.')} />
  {:else if route === 'admin'}
    <PageHead title="Admin" />
    <AllowListAdmin client={fakeClient} me={{ email: 'ada@example.org' }} />
    <AgentsList client={fakeClient} />
    <AuditTable client={fakeClient} actions={['allowlist.add', 'signin.refused']} />
  {:else}
    <PageHead title="Page not found" />
  {/if}
</AppShell>
{/if}

<Dialog open={dialogOpen} title="Add item" onclose={() => (dialogOpen = false)}>
  <Field label="Name">{#snippet children(f)}<input class="input" id={f.id} />{/snippet}</Field>
  {#snippet actions()}
    <Button icon="x" onclick={() => (dialogOpen = false)}>Cancel</Button>
    <Button icon="plus" variant="primary" onclick={() => (dialogOpen = false)}>Add</Button>
  {/snippet}
</Dialog>
