<script lang="ts">
  // The app frame: skip link, glass header with brand, main navigation, admin menu and account menu,
  // closed by the gradient band; then the page in <main>. After each route change focus moves to the
  // page's h1 (or main) and the document title becomes "<h1 text> · <product>"; an h1 that appears
  // up to 10 seconds later (a page that loads its data first) still sets both. Below 640px the
  // navigation moves into a full-height panel behind a Menu button; from 640 to 1024px the items after
  // the third move into "More". The account menu ends with Switch account and Sign out, which call the kit's
  // signOut():
  // when the server does not confirm, the menu stays open with the error and the person stays signed in.
  // Every page has the same width as the header; paragraphs and form fields cap their own length.
  import type { Snippet } from 'svelte';
  import type { Icon as IconEntry, IconName } from '../icons';
  import { errorText } from '../lib/api';
  import { pageTitle } from '../lib/router';
  import { signOut } from '../lib/session.svelte';
  import { navigate } from '../lib/navigate';
  import Badge from './Badge.svelte';
  import ConfirmHost from './ConfirmHost.svelte';
  import Icon from './Icon.svelte';
  import Menu from './Menu.svelte';
  import Status from './Status.svelte';
  import ThemeSelect from './ThemeSelect.svelte';
  import ToastHost from './ToastHost.svelte';

  interface NavItem {
    id: string;
    label: string;
    icon: IconName;
    href: string;
    /** Shown only to admins. */
    admin?: boolean;
  }
  interface Props {
    product: { name: string; logo: IconEntry; home: string };
    nav: NavItem[];
    /** id of the current navigation item. */
    current: string;
    account: { name: string; email: string; admin: boolean } | null;
    /**
     * App items for the account menu; receives a function that closes the menu. Keep it to one "Account"
     * link to the app's account page; the page shows its sections as Tabs.
     */
    accountMenu?: Snippet<[() => void]>;
    /** Admin pages, shown to admins in an "Admin" menu. */
    adminMenu?: { label: string; icon: IconName; href: string }[];
    /** Changes with every route; focus and title follow it. */
    routeKey: string;
    children: Snippet;
    /** Called after the server confirmed the sign-out and the session was cleared (e.g. go to "#/"). */
    onsignedout?: () => void;
  }
  let { product, nav, current, account, accountMenu, adminMenu = [], routeKey, children, onsignedout }: Props = $props();

  const MAIN_ITEMS = 3;
  /** How long after a route change the shell waits for the page's h1 to appear. */
  const H1_WAIT_MS = 10_000;
  const id = $props.id();
  const visible = $derived(nav.filter((n) => !n.admin || account?.admin));
  const overflow = $derived(visible.slice(MAIN_ITEMS));
  const admin = $derived(account?.admin ? adminMenu : []);
  const currentLabel = $derived(visible.find((n) => n.id === current)?.label ?? '');

  let main: HTMLElement | undefined = $state();
  let phoneButton: HTMLButtonElement | undefined = $state();
  let panel: HTMLElement | undefined = $state();
  let phoneOpen = $state(false);
  let firstRoute = true;
  let signingOut = $state(false);
  let signOutError = $state('');

  // endSession signs out through the kit; on success then() runs: onsignedout for "Sign out", the provider's
  // account chooser for "Switch account" (the provider would otherwise sign the person in again at once).
  async function endSession(then: () => void) {
    if (signingOut) return;
    signingOut = true;
    signOutError = '';
    try {
      await signOut();
    } catch (e) {
      signOutError = `Sign-out failed: ${errorText(e)}. You are still signed in.`;
      return;
    } finally {
      signingOut = false;
    }
    then();
  }
  const onsignout = () => endSession(() => onsignedout?.());
  const onswitch = () => endSession(() => navigate('/auth/login?account=choose&return_to=%2F'));

  // Route change: close the phone panel, set the title, move focus to the page heading. A page that
  // loads its data first has no h1 yet: focus goes to main, and the first h1 that appears in main
  // within H1_WAIT_MS sets the title and takes focus, unless the person has moved focus meanwhile.
  $effect(() => {
    void routeKey;
    phoneOpen = false;
    const first = firstRoute;
    firstRoute = false;
    const el = main;
    if (!el) return;
    const name = product.name;
    const h1 = el.querySelector<HTMLElement>('h1');
    document.title = pageTitle(h1?.textContent?.trim() ?? '', name);
    if (!first) (h1 ?? el).focus();
    if (h1) return;

    const observer = new MutationObserver(() => {
      const late = el.querySelector<HTMLElement>('h1');
      if (!late) return;
      stop();
      document.title = pageTitle(late.textContent?.trim() ?? '', name);
      const active = document.activeElement;
      if (!first && (active === el || active === null || active === document.body)) late.focus();
    });
    const timer = setTimeout(() => stop(), H1_WAIT_MS);
    function stop() {
      observer.disconnect();
      clearTimeout(timer);
    }
    observer.observe(el, { childList: true, subtree: true });
    return stop;
  });

  // The phone panel: focus its first link, keep focus inside, close on Escape.
  $effect(() => {
    if (!phoneOpen || !panel) return;
    const el = panel;
    const focusables = () => [...el.querySelectorAll<HTMLElement>('a[href], button')];
    focusables()[0]?.focus();
    const onTab = (e: KeyboardEvent) => {
      if (e.key !== 'Tab') return;
      const list = focusables();
      const first = list[0];
      const last = list.at(-1);
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last?.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first?.focus();
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      phoneOpen = false;
      phoneButton?.focus();
    };
    el.addEventListener('keydown', onTab);
    document.addEventListener('keydown', onKey);
    return () => {
      el.removeEventListener('keydown', onTab);
      document.removeEventListener('keydown', onKey);
    };
  });

  function skip(e: MouseEvent) {
    e.preventDefault(); // the hash belongs to the router
    main?.focus();
  }

  function initials(a: { name: string; email: string }): string {
    const words = (a.name.trim() || a.email).split(/[^\p{L}\p{N}]+/u).filter((w) => w !== '');
    return words
      .slice(0, 2)
      .map((w) => w[0]?.toUpperCase() ?? '')
      .join('');
  }
</script>

<a class="skip-link" href="#main" onclick={skip}>Skip to content</a>

<header class="app-header">
  <div class="app-header-inner">
    <a class="brand" href={product.home}><Icon name={product.logo} size={24} /><span>{product.name}</span></a>
    <span class="page-name" aria-hidden="true">{currentLabel}</span>

    <nav class="main-nav" aria-label="Main">
      {#each visible as item, i (item.id)}
        <a class="nav-item" class:nav-overflow={i >= MAIN_ITEMS} href={item.href} aria-current={item.id === current ? 'page' : undefined}>
          <Icon name={item.icon} size={18} /><span>{item.label}</span>
        </a>
      {/each}
      {#if overflow.length > 0}
        <div class="nav-more">
          <Menu label="More" icon="ellipsis" triggerClass="nav-item" current={overflow.some((n) => n.id === current)}>
            {#snippet children()}
              {#each overflow as item (item.id)}
                <a class="menu-item" href={item.href} aria-current={item.id === current ? 'page' : undefined}>
                  <Icon name={item.icon} size={18} />{item.label}
                </a>
              {/each}
            {/snippet}
          </Menu>
        </div>
      {/if}
      {#if admin.length > 0}
        <Menu label="Admin" icon="shield" triggerClass="nav-item">
          {#snippet children()}
            {#each admin as item (item.href)}
              <a class="menu-item" href={item.href}><Icon name={item.icon} size={18} />{item.label}</a>
            {/each}
          {/snippet}
        </Menu>
      {/if}
    </nav>

    <button
      bind:this={phoneButton}
      type="button"
      class="btn phone-menu-btn"
      aria-expanded={phoneOpen}
      aria-controls="{id}-panel"
      onclick={() => (phoneOpen = !phoneOpen)}
    >
      <Icon name={phoneOpen ? 'x' : 'menu'} /><span>Menu</span>
    </button>

    {#if account}
      {@const a = account}
      <Menu label="Account" icon="circle-user" triggerClass="account-btn" align="right" title={a.email}>
        {#snippet trigger()}
          <span class="avatar" aria-hidden="true">{initials(a)}</span>
          <span class="account-name">{a.name || a.email}</span>
          <span class="sr-only">Account menu</span>
        {/snippet}
        {#snippet children(close)}
          <div class="menu-head">
            <strong>{a.name || a.email}</strong>
            {#if a.name}<span>{a.email}</span>{/if}
            {#if a.admin}<span><Badge tone="accent" icon="shield">Admin</Badge></span>{/if}
          </div>
          {#if accountMenu}{@render accountMenu(close)}<hr class="menu-sep" />{/if}
          <ThemeSelect />
          <hr class="menu-sep" />
          {#if signOutError}<div class="menu-status"><Status>{signOutError}</Status></div>{/if}
          <button type="button" class="menu-item" data-menu-keep aria-busy={signingOut} aria-disabled={signingOut || undefined} onclick={onswitch}>
            <Icon name="users" size={18} />Switch account
          </button>
          <button type="button" class="menu-item" data-menu-keep aria-busy={signingOut} aria-disabled={signingOut || undefined} onclick={onsignout}>
            <Icon name="log-out" size={18} />Sign out
          </button>
        {/snippet}
      </Menu>
    {/if}
  </div>
  <div class="band" aria-hidden="true"></div>
</header>

<!-- Outside the header: its backdrop filter would otherwise confine this fixed panel to the header. -->
{#if phoneOpen}
  <nav class="nav-panel" id="{id}-panel" aria-label="Menu" bind:this={panel}>
    {#each visible as item (item.id)}
      <a href={item.href} aria-current={item.id === current ? 'page' : undefined} onclick={() => (phoneOpen = false)}>
        <Icon name={item.icon} size={18} />{item.label}
      </a>
    {/each}
    {#if admin.length > 0}
      <div class="eyebrow">Admin</div>
      {#each admin as item (item.href)}
        <a href={item.href} onclick={() => (phoneOpen = false)}><Icon name={item.icon} size={18} />{item.label}</a>
      {/each}
    {/if}
  </nav>
{/if}

<main id="main" class="app-main" tabindex="-1" bind:this={main}>
  {@render children()}
</main>

<ConfirmHost />
<ToastHost />
