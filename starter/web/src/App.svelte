<script lang="ts">
  // The app frame: loads who is signed in, shows the sign-in card to everyone else, and renders the
  // current hash route inside the kit's AppShell.
  import { AppShell, SignInCard, Skeleton, Status, clearSession, loadSession, matchRoute, session, toast } from '@webmcp-kit/ui';
  import type { IconEntry } from '@webmcp-kit/ui';
  import logo from '../logo.json';
  import { api, auth } from './api';
  import { routes } from './routes';
  import Account from './pages/Account.svelte';
  import AllowList from './pages/AllowList.svelte';
  import Audit from './pages/Audit.svelte';
  import Authorize from './pages/Authorize.svelte';
  import Device from './pages/Device.svelte';
  import Home from './pages/Home.svelte';
  import NotFound from './pages/NotFound.svelte';

  // web/logo.json is shared with the server (sign-in pages); JSON imports are typed loosely, hence the cast.
  const product = { name: 'App Name', logo: logo as unknown as IconEntry, home: '#/' };
  const lead = 'App Name: replace this sentence with what the app is for.';
  const nav = [{ id: 'home', label: 'Home', icon: 'inbox' as const, href: '#/' }];
  const adminMenu = [
    { label: 'Allow-list', icon: 'users' as const, href: '#/admin/allowlist' },
    { label: 'Audit log', icon: 'history' as const, href: '#/admin/audit' },
  ];

  let hash = $state(location.hash);
  const route = $derived(matchRoute(routes, hash));
  const query = $derived(hash.includes('?') ? hash.slice(hash.indexOf('?') + 1) : '');

  $effect(() => {
    const onHash = () => (hash = location.hash);
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  });
  $effect(() => {
    void loadSession(api);
  });

  // Pages with a form or prose read better narrow; everything else uses the wide width.
  const readable = new Set(['authorize', 'device']);

  async function signOut() {
    try {
      await auth.post('/auth/logout');
    } finally {
      clearSession();
      location.hash = '#/';
    }
  }
</script>

{#if !session.loaded}
  <main class="app-main"><Skeleton kind="block" label="Loading…" /></main>
{:else if !session.account}
  {#if session.error}<Status kind="error">{session.error}</Status>{/if}
  <SignInCard {product} {lead} returnTo={'/' + hash} />
{:else}
  {@const a = session.account}
  <AppShell
    {product}
    {nav}
    current={route.name}
    account={{ name: a.name, email: a.email, admin: a.admin }}
    {adminMenu}
    routeKey={hash.split('?')[0] ?? ''}
    width={readable.has(route.name) ? 'readable' : 'wide'}
    onsignout={signOut}
  >
    {#snippet accountMenu(close)}
      <a class="menu-item" href="#/account" onclick={close}>Account and agents</a>
    {/snippet}
    {#if route.name === 'home'}
      <Home name={a.name || a.email} />
    {:else if route.name === 'account'}
      <Account />
    {:else if route.name === 'allowlist' && a.admin}
      <AllowList me={{ email: a.email }} />
    {:else if route.name === 'audit' && a.admin}
      <Audit />
    {:else if route.name === 'authorize'}
      <Authorize {query} />
    {:else if route.name === 'device'}
      <Device
        code={new URLSearchParams(query).get('code') ?? ''}
        ondone={(r) => {
          toast(r === 'approved' ? 'Device approved.' : 'Device denied.');
          location.hash = '#/';
        }}
      />
    {:else}
      <NotFound />
    {/if}
  </AppShell>
{/if}
