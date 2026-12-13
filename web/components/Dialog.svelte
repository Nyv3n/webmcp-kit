<script lang="ts">
  // Modal dialog on the native <dialog>: the browser traps focus, Escape closes it and focus returns to
  // the control that opened it. Use it for create and edit forms of up to about six fields; longer
  // editors and detail views stay pages. The dialog is solid; only its backdrop is glass.
  import { onDestroy, type Snippet } from 'svelte';
  import Icon from './Icon.svelte';

  interface Props {
    open: boolean;
    title: string;
    children: Snippet;
    /** Buttons, right-aligned (stacked on phones). */
    actions?: Snippet;
    size?: 'sm' | 'md';
    /** alertdialog for confirmations. */
    role?: 'dialog' | 'alertdialog';
    onclose: () => void;
  }
  let { open, title, children, actions, size = 'md', role = 'dialog', onclose }: Props = $props();

  const id = $props.id();
  let el: HTMLDialogElement | undefined = $state();

  // The control that opened the dialog gets the focus back, also when the dialog is removed from the
  // page without being closed first.
  let opener: HTMLElement | null = null;
  onDestroy(() => {
    if (opener?.isConnected) opener.focus();
  });

  $effect(() => {
    if (!el) return;
    if (open && !el.open) {
      opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      // jsdom has no showModal; the attribute keeps the content reachable in tests.
      if (typeof el.showModal === 'function') el.showModal();
      else el.setAttribute('open', '');
      // A marked safe choice first (so a stray Enter never confirms), else the first field.
      const target =
        el.querySelector<HTMLElement>('[data-autofocus]') ??
        el.querySelector<HTMLElement>('.dialog-body input, .dialog-body select, .dialog-body textarea');
      target?.focus();
    } else if (!open && el.open) {
      if (typeof el.close === 'function') el.close();
      else el.removeAttribute('open');
    }
  });
</script>

<dialog
  bind:this={el}
  class="dialog"
  class:dialog-sm={size === 'sm'}
  role={role === 'alertdialog' ? 'alertdialog' : undefined}
  aria-modal="true"
  aria-labelledby="{id}-title"
  {onclose}
  oncancel={(e) => {
    e.preventDefault();
    onclose();
  }}
>
  <div class="dialog-head">
    <h2 id="{id}-title">{title}</h2>
    <button type="button" class="btn btn-icon" onclick={onclose}><Icon name="x" /><span class="sr-only">Close</span></button>
  </div>
  <div class="dialog-body">{@render children()}</div>
  {#if actions}<div class="dialog-actions">{@render actions()}</div>{/if}
</dialog>
