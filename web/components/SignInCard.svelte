<script lang="ts">
  // The sign-in screen: product name and logo, one sentence, and one button to the identity provider; "Use another
  // account" asks the provider for its account chooser instead of the account it remembers.
  import type { Snippet } from 'svelte';
  import type { Icon as IconEntry } from '../icons';
  import Button from './Button.svelte';
  import Icon from './Icon.svelte';
  import Status from './Status.svelte';

  interface Props {
    product: { name: string; logo: IconEntry };
    /** One sentence on what the app is for. */
    lead: string;
    /** Why sign-in is needed again (for example the session ended). */
    reason?: Snippet;
    /** Same-origin path to return to after sign-in. */
    returnTo?: string;
  }
  let { product, lead, reason, returnTo = '/' }: Props = $props();

  const id = $props.id();
  const login = $derived(`/auth/login?return_to=${encodeURIComponent(returnTo)}`);
  const other = $derived(`/auth/login?account=choose&return_to=${encodeURIComponent(returnTo)}`);
</script>

<main class="signin-page" id="main">
  <section class="signin-card" aria-labelledby="{id}-title">
    <div class="band" aria-hidden="true"></div>
    <div class="signin-body">
      <div class="signin-brand"><Icon name={product.logo} size={28} /><h1 id="{id}-title">Sign in to {product.name}</h1></div>
      <p class="lead">{lead}</p>
      {#if reason}<Status kind="warning">{@render reason()}</Status>{/if}
      <Button icon="key-round" variant="primary" full href={login}>Sign in</Button>
      <a class="btn btn-link" href={other}>Use another account</a>
      <p class="muted">Only people an administrator allowed can sign in.</p>
    </div>
  </section>
</main>
