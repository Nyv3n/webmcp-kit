// Typed REST client for the app's JSON API. The session cookie authenticates; unsafe requests carry the
// session-derived CSRF token in X-CSRF-Token.

/** An RFC 9457 problem answer. */
export interface Problem {
  type?: string;
  title?: string;
  status?: number;
  detail?: string;
  field?: string;
  rule?: string;
  value?: string;
  suggestion?: string;
  docs?: string;
  request_id?: string;
}

/** ApiError is thrown for every non-2xx answer (status 0: the request did not reach the server). */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly problem: Problem | null,
    message: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export interface ClientOptions {
  /** The fetch to use; default the global fetch, looked up on every request (not at creation). */
  fetch?: typeof fetch;
  /** Path prefix of every request; default "/api/v1". */
  base?: string;
  /** Called with the server's explanation when a request is rejected with 401. */
  onUnauthorized: (reason: string) => void;
  /** The current CSRF token (GET /me csrf_token), or null while unknown. */
  csrf: () => string | null;
}

export interface ApiClient {
  get<T>(path: string): Promise<T>;
  post<T>(path: string, body?: unknown): Promise<T>;
  put<T>(path: string, body?: unknown): Promise<T>;
  patch<T>(path: string, body?: unknown): Promise<T>;
  del<T>(path: string): Promise<T>;
}

const UNSAFE = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

export function createClient(opts: ClientOptions): ApiClient {
  // Resolved on every request, so a fetch replaced after creation (a test stub, an instrumented fetch)
  // is the one used.
  const fetchFn: typeof fetch = (input, init) => (opts.fetch ?? globalThis.fetch)(input, init);
  const base = opts.base ?? '/api/v1';

  async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const headers = new Headers({ Accept: 'application/json' });
    if (UNSAFE.has(method)) {
      const token = opts.csrf();
      if (token) headers.set('X-CSRF-Token', token);
    }
    const init: RequestInit = { method, headers, credentials: 'same-origin' };
    if (body !== undefined) {
      headers.set('Content-Type', 'application/json');
      init.body = JSON.stringify(body);
    }

    let res: Response;
    try {
      res = await fetchFn(base + path, init);
    } catch (e) {
      throw new ApiError(0, null, `Network error: ${(e as Error).message}`);
    }

    const type = res.headers.get('Content-Type') ?? '';
    const isJSON = type.includes('json');
    if (!res.ok) {
      const problem: Problem | null = isJSON ? ((await res.json().catch(() => null)) as Problem | null) : null;
      const message = problem?.detail ?? problem?.title ?? `HTTP ${res.status}`;
      if (res.status === 401) opts.onUnauthorized(message);
      throw new ApiError(res.status, problem, message);
    }
    if (res.status === 204 || !isJSON) return undefined as T;
    return (await res.json()) as T;
  }

  return {
    get: (p) => request('GET', p),
    post: (p, b) => request('POST', p, b),
    put: (p, b) => request('PUT', p, b),
    patch: (p, b) => request('PATCH', p, b),
    del: (p) => request('DELETE', p),
  };
}

/** errorText turns anything thrown into a sentence for a Status message. */
export function errorText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}
