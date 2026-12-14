// @webmcp-kit/ui: the kit's Svelte 5 components, icon types and client helpers. Stylesheets and the
// theme script are separate files: @webmcp-kit/ui/styles/*.css and @webmcp-kit/ui/theme.js.

export { default as AgentsList } from './components/AgentsList.svelte';
export { default as AllowListAdmin } from './components/AllowListAdmin.svelte';
export { default as AppShell } from './components/AppShell.svelte';
export { default as AuditTable } from './components/AuditTable.svelte';
export { default as Badge } from './components/Badge.svelte';
export { default as Breadcrumb } from './components/Breadcrumb.svelte';
export { default as Button } from './components/Button.svelte';
export {
  default as Combobox,
  type ComboboxOption,
  type ComboboxPage,
  type ComboboxSearch,
} from './components/Combobox.svelte';
export { default as ConfirmHost } from './components/ConfirmHost.svelte';
export { default as ConsentPage } from './components/ConsentPage.svelte';
export { default as CopyButton } from './components/CopyButton.svelte';
export {
  default as DeviceApprove,
  type DeviceField,
  type DeviceFormState,
} from './components/DeviceApprove.svelte';
export { default as Dialog } from './components/Dialog.svelte';
export { default as Empty } from './components/Empty.svelte';
export { default as Field } from './components/Field.svelte';
export { default as Icon } from './components/Icon.svelte';
export { default as Menu } from './components/Menu.svelte';
export { default as PageHead } from './components/PageHead.svelte';
export { default as Pager } from './components/Pager.svelte';
export { default as Secret } from './components/Secret.svelte';
export { default as SignInCard } from './components/SignInCard.svelte';
export { default as Skeleton } from './components/Skeleton.svelte';
export { default as Status } from './components/Status.svelte';
export { default as Tabs } from './components/Tabs.svelte';
export { default as Tag } from './components/Tag.svelte';
export { default as ThemeSelect } from './components/ThemeSelect.svelte';
export { default as Time } from './components/Time.svelte';
export { default as ToastHost } from './components/ToastHost.svelte';

export { icons, isIconName, type IconEntry, type IconName, type Shape, type ShapeTag } from './icons';

export { ApiError, createClient, errorText, type ApiClient, type ClientOptions, type Problem } from './lib/api';
export { copyText } from './lib/clipboard';
export { answer, confirmAction, confirmation, questionParts, type ConfirmRequest } from './lib/confirm.svelte';
export { href, hrefQuery, matchRoute, pageTitle, routeQuery, type Route, type RouteDef } from './lib/router';
export { clearSession, loadSession, session, signOut, type Account } from './lib/session.svelte';
export { parseTheme, setTheme, theme, type Theme } from './lib/theme.svelte';
export { relativeTime, timeUntil } from './lib/time';
export { dismiss, toast, toasts, type Toast } from './lib/toast.svelte';
