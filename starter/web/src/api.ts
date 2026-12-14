// One API client for the whole app: the session cookie authenticates, unsafe requests carry the CSRF
// token from GET /api/v1/me, and a 401 forgets the session (the app then shows the sign-in card).
// Sign-out is not an API call: AppShell's Sign out uses the kit's signOut().
import { clearSession, createClient, session } from '@webmcp-kit/ui';

export const api = createClient({ onUnauthorized: () => clearSession(), csrf: () => session.csrfToken });
