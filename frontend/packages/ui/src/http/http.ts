/*
 * The application-independent part of the typed API clients (DG-9.2): how a request is sent, how an
 * error answer is read, the CSRF header and Retry-After. Each application keeps its own generated
 * types and typed client on top of this (src/lib/api/), because the contracts differ.
 *
 * Security:
 * - The session lives in an HttpOnly cookie set by the server; this code never sees or stores it, and
 *   nothing is written to browser storage.
 * - Every state-changing request carries the session's CSRF token in X-CSRF-Token.
 * - Requests go to the page's own origin only (relative URLs; the CSP allows connect-src 'self').
 */

/** One RFC 9457 field error, as every contract defines it. */
export type ProblemFieldError = {
  pointer?: string;
  parameter?: string;
  code: string;
  detail: string;
};

/**
 * RFC 9457 problem details, as every contract defines them. RFC 9457 allows extension members (the
 * portal API's `reason`, for example); they are read as unknown values.
 */
export type ProblemDetails = {
  type: string;
  title: string;
  status: number;
  detail?: string;
  request_id?: string;
  errors?: ProblemFieldError[];
  [extension: string]: unknown;
};

/** Sends one HTTP request; the browser's fetch in production, a fake in tests. */
export type Transport = (url: string, init: RequestInit) => Promise<Response>;

/** The browser transport: same-origin fetch that never caches. */
export const browserTransport: Transport = (url, init) =>
  fetch(url, { ...init, credentials: 'same-origin', cache: 'no-store' });

/** The server answered with an error (RFC 9457 problem details when available). */
export class ApiError extends Error {
  readonly status: number;
  readonly problem: ProblemDetails | undefined;
  /** Seconds to wait before retrying, from a valid Retry-After header (429, 409, 503). */
  readonly retryAfterSeconds: number | undefined;

  constructor(status: number, problem: ProblemDetails | undefined, retryAfterSeconds?: number) {
    super(problem?.detail ?? problem?.title ?? `Request failed with status ${String(status)}`);
    this.name = 'ApiError';
    this.status = status;
    this.problem = problem;
    this.retryAfterSeconds = retryAfterSeconds;
  }

  /** The problem type's name, for example "invalid-credentials" ("" if unknown). */
  get problemType(): string {
    const type = this.problem?.type ?? '';
    return type.slice(type.lastIndexOf('/') + 1);
  }
}

/** The request did not get an answer (offline, server down, connection reset). */
export class NetworkError extends Error {
  constructor() {
    super('The server could not be reached.');
    this.name = 'NetworkError';
  }
}

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

export type RequestOptions = {
  body?: unknown;
  headers?: Record<string, string>;
  /**
   * A request made without a session (sign-in, setup links): no CSRF token is sent, and a 401 is
   * the answer to this request, not a sign that the session ended.
   */
  anonymous?: boolean;
  /**
   * The request checks a password or a code inside a session (a second factor, a current password): a
   * 401 invalid-credentials is the answer to this request. Only a 401 of another type (unauthenticated)
   * reports an ended session. The CSRF token is sent.
   */
  checksCredentials?: boolean;
};

export type Requester = (
  method: HttpMethod,
  path: string,
  options?: RequestOptions,
) => Promise<{ data: unknown; response: Response }>;

export type RequesterOptions = {
  transport: Transport;
  /** The API's base path on the page's own origin, for example "/portal/v1". */
  basePath: string;
  /** The current session's CSRF token, if signed in. */
  csrfToken: () => string | undefined;
  /** Called when a request is refused because there is no valid session (401). */
  onUnauthenticated?: () => void;
};

/**
 * Returns a function that sends one request below basePath and returns the parsed JSON body (typed
 * by the caller from its generated schema) and the response. Error answers throw ApiError, failed
 * connections NetworkError.
 */
export function createRequester({
  transport,
  basePath,
  csrfToken,
  onUnauthenticated,
}: RequesterOptions): Requester {
  return async (method, path, options = {}) => {
    const headers: Record<string, string> = { Accept: 'application/json', ...options.headers };
    if (options.body !== undefined) {
      headers['Content-Type'] = 'application/json';
    }
    const token = csrfToken();
    if (method !== 'GET' && options.anonymous !== true && token !== undefined) {
      headers['X-CSRF-Token'] = token;
    }
    let response: Response;
    try {
      response = await transport(basePath + path, {
        method,
        headers,
        body: options.body === undefined ? undefined : JSON.stringify(options.body),
      });
    } catch {
      throw new NetworkError();
    }
    let data: unknown = undefined;
    if (response.status !== 204) {
      try {
        data = await response.json();
      } catch {
        data = undefined;
      }
    }
    if (!response.ok) {
      const error = new ApiError(
        response.status,
        isProblem(data) ? data : undefined,
        retryAfter(response.headers.get('Retry-After')),
      );
      if (
        response.status === 401 &&
        options.anonymous !== true &&
        !(options.checksCredentials === true && error.problemType === 'invalid-credentials')
      ) {
        onUnauthenticated?.();
      }
      throw error;
    }
    return { data, response };
  };
}

/** Builds "?a=1&b=2" from the defined values, or "" when there are none. */
export function queryString(params: Record<string, string | number | undefined>): string {
  const query = new URLSearchParams();
  for (const [name, value] of Object.entries(params)) {
    if (value !== undefined) query.set(name, String(value));
  }
  return query.size > 0 ? `?${query.toString()}` : '';
}

/** Retry-After as whole seconds (the APIs send delay-seconds only); undefined if absent or invalid. */
export function retryAfter(value: string | null): number | undefined {
  if (value === null || !/^\d{1,9}$/.test(value.trim())) return undefined;
  return Number(value.trim());
}

function isProblem(value: unknown): value is ProblemDetails {
  return (
    typeof value === 'object' &&
    value !== null &&
    typeof (value as { type?: unknown }).type === 'string' &&
    typeof (value as { status?: unknown }).status === 'number'
  );
}
