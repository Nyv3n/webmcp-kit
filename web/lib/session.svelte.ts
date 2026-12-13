// The signed-in person. The server sets an HttpOnly session cookie, so the page never sees a credential;
// GET /me answers the account and the CSRF token for unsafe requests.
import { ApiError, errorText, type ApiClient } from './api';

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
