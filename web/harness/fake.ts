// An in-memory API for the harness: answers the kit's REST calls with sample data.
import type { ApiClient } from '../lib/api';

const now = Date.now();
const iso = (minutesAgo: number) => new Date(now - minutesAgo * 60_000).toISOString();

const allowlist = [
  { email: 'ada@example.org', source: 'env', added_by: 'system', added_at: iso(9000), note: '', account: { id: 1, name: 'Ada Lovelace', admin: true, disabled: false, last_login_at: iso(30) } },
  { email: 'bob@example.org', source: 'admin', added_by: 'ada@example.org', added_at: iso(5000), note: '', account: { id: 2, name: 'Bob', admin: false, disabled: false, last_login_at: null } },
  { email: 'carol@example.org', source: 'admin', added_by: 'ada@example.org', added_at: iso(100), note: '', account: null },
];

function answer(method: string, path: string): unknown {
  if (path.startsWith('/allowlist?')) return { items: allowlist, next_cursor: null };
  if (path.endsWith('/impact')) return { sessions: 1, agents: 1, device_requests: 0, app: [], last_admin: false };
  if (path.startsWith('/oauth/request')) {
    return { client: { id: 'dyn_1', name: 'Desktop agent' }, resource: 'https://app.example.org/mcp', resource_name: 'Sample MCP', scope: 'read', redirect_uri: 'http://127.0.0.1:33418/callback' };
  }
  if (path.startsWith('/oauth/')) return { redirect_to: '#/' };
  if (path === '/agents') {
    return { items: [{ id: 1, client_name: 'Desktop agent', resource: 'https://app.example.org/mcp', scope: 'read', created_at: iso(3000), last_used_at: iso(12) }] };
  }
  if (path.startsWith('/audit')) {
    return {
      items: [
        { id: 2, at: iso(5), actor: 'ada@example.org', action: 'allowlist.add', target_type: 'allowlist', target: 'carol@example.org', outcome: 'ok', remote_addr: '192.0.2.1', request_id: 'r2', detail: {} },
        { id: 1, at: iso(50), actor: 'anonymous', action: 'signin.refused', target_type: 'account', target: 'mallory@example.org', outcome: 'denied', remote_addr: '192.0.2.9', request_id: 'r1', detail: { reason: 'not-allow-listed' } },
      ],
      next_cursor: null,
    };
  }
  return method === 'GET' ? {} : undefined;
}

const delay = <T>(v: T) => new Promise<T>((r) => setTimeout(() => r(v), 300));

export const fakeClient: ApiClient = {
  get: (p) => delay(answer('GET', p)) as never,
  post: (p) => delay(answer('POST', p)) as never,
  put: (p) => delay(answer('PUT', p)) as never,
  patch: (p) => delay(answer('PATCH', p)) as never,
  del: (p) => delay(answer('DELETE', p)) as never,
};
