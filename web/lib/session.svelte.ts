// The signed-in person. The server sets an HttpOnly session cookie, so the page never sees a credential;
// GET /me answers the account and the CSRF token for unsafe requests.
import { ApiError, errorText, type ApiClient, type Problem } from './api';

export interface Account {
  id: number;
  email: string;
  name: string;
  admin: boolean;
}

interface Me {
  account: Account;
  csrf_token: string;
}

const state = $state<{ account: Account | null; csrfToken: string | null; loaded: boolean; error: string }>({
  account: null,
  csrfToken: null,
  loaded: false,
  error: '',
});

/** loadSession asks the server who is signed in; a 401 means nobody is. */
export async function loadSession(client: ApiClient): Promise<void> {
  try {
    const me = await client.get<Me>('/me');
    state.account = me.account;
    state.csrfToken = me.csrf_token;
    state.error = '';
  } catch (e) {
    state.account = null;
    state.csrfToken = null;
    state.error = e instanceof ApiError && e.status === 401 ? '' : errorText(e);
  } finally {
    state.loaded = true;
  }
}

/** The kit's sign-out route. It lies outside the API prefix (/api/v1), so it is not called through an ApiClient. */
const SIGN_OUT_PATH = '/auth/logout';

/**
 * signOut ends the session on the server: POST /auth/logout with the session's CSRF token. It resolves only
 * after the server confirmed (2xx); then the page forgets the person. Any other answer, or no answer, throws
 * an ApiError and the person stays signed in (the server still holds the session), so the caller must show
 * the error. A 401 also throws, but forgets the person: the server says there is no session to end.
 */
export async function signOut(): Promise<void> {
  const headers = new Headers({ Accept: 'application/json' });
  if (state.csrfToken) headers.set('X-CSRF-Token', state.csrfToken);
  let res: Response;
  try {
    res = await globalThis.fetch(SIGN_OUT_PATH, { method: 'POST', headers, credentials: 'same-origin' });
  } catch (e) {
    throw new ApiError(0, null, `Network error: ${(e as Error).message}`);
  }
  if (res.ok) {
    clearSession();
    return;
  }
  const isJSON = (res.headers.get('Content-Type') ?? '').includes('json');
  const problem = isJSON ? ((await res.json().catch(() => null)) as Problem | null) : null;
  if (res.status === 401) clearSession();
  throw new ApiError(res.status, problem, problem?.detail ?? problem?.title ?? `HTTP ${res.status}`);
}

/** clearSession forgets the person, for example after sign-out or a 401. */
export function clearSession(): void {
  state.account = null;
  state.csrfToken = null;
  state.error = '';
}

export const session = {
  get account(): Account | null {
    return state.account;
  },
  get csrfToken(): string | null {
    return state.csrfToken;
  },
  /** True once the first GET /me answered (with or without a person). */
  get loaded(): boolean {
    return state.loaded;
  },
  /** Why the session could not be loaded (empty when simply signed out). */
  get error(): string {
    return state.error;
  },
};
