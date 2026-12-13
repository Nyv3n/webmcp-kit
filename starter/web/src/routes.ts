// Hash routes of the web app. The server always serves index.html; routes live after "#".
import type { RouteDef } from '@webmcp-kit/ui';

export const routes: RouteDef[] = [
  { name: 'home', pattern: '/' },
  { name: 'account', pattern: '/account' },
  { name: 'allowlist', pattern: '/admin/allowlist' },
  { name: 'audit', pattern: '/admin/audit' },
  { name: 'authorize', pattern: '/authorize' },
  { name: 'device', pattern: '/device' },
];
