import type { components } from './schema.gen';

/*
 * The single typed client of the session-authenticated portal API (AGENTS.md §8.5; owner decision
 * G3-6). Types come from schema.gen.ts, generated from contracts/openapi/portal-api-v1.yaml.
 *
 * Security:
 * - The session lives in an HttpOnly cookie set by the server; this code never sees or stores it,
 *   and nothing is written to browser storage.
 * - Every state-changing request carries the session's CSRF token in X-CSRF-Token.
 * - The tenant is never sent: the server derives it from the session.
 * - Requests go to the page's own origin only (relative URLs; the CSP allows connect-src 'self').
 */

type Schemas = components['schemas'];
export type Session = Schemas['Session'];
export type Message = Schemas['Message'];
export type MessageDetail = Schemas['MessageDetail'];
export type MessageList = Schemas['MessageList'];
export type MessageEstimate = Schemas['MessageEstimate'];
export type MessageCreateRequest = Schemas['MessageCreateRequest'];
export type MessageStatus = Schemas['MessageStatus'];
export type StatusCategory = Schemas['StatusCategory'];
export type StatusChange = Schemas['StatusChange'];
export type Permission = Schemas['Permission'];
export type Role = Schemas['Role'];
export type ApiKey = Schemas['ApiKey'];
export type ApiKeyScope = Schemas['ApiKeyScope'];
export type ApiKeyCreateRequest = Schemas['ApiKeyCreateRequest'];
export type ApiKeyCreated = Schemas['ApiKeyCreated'];
export type AuditEvent = Schemas['AuditEvent'];
export type AuditEventList = Schemas['AuditEventList'];
export type AuditAction = Schemas['AuditAction'];
export type AuditOutcome = Schemas['AuditOutcome'];
export type AuditParty = Schemas['AuditParty'];
export type UsageSummary = Schemas['UsageSummary'];
export type UsagePeriod = Schemas['UsagePeriod'];
export type UsageQuota = Schemas['UsageQuota'];
export type CostEstimate = Schemas['CostEstimate'];
export type BillingSummary = Schemas['BillingSummary'];
export type BillingEntry = Schemas['BillingEntry'];
export type BillingEntryList = Schemas['BillingEntryList'];
export type BillingEntryType = Schemas['BillingEntryType'];
export type Blast = Schemas['Blast'];
export type BlastSummary = Schemas['BlastSummary'];
export type BlastList = Schemas['BlastList'];
export type BlastCreateRequest = Schemas['BlastCreateRequest'];
export type BlastPreview = Schemas['BlastPreview'];
export type BlastRecipient = Schemas['BlastRecipient'];
export type BlastRecipientList = Schemas['BlastRecipientList'];
export type InvalidRecipient = Schemas['InvalidRecipient'];
export type OptOut = Schemas['OptOut'];
export type OptOutList = Schemas['OptOutList'];
export type OptOutAddResult = Schemas['OptOutAddResult'];
export type WebhookEndpoint = Schemas['WebhookEndpoint'];
export type WebhookEndpointList = Schemas['WebhookEndpointList'];
export type WebhookEndpointCreateRequest = Schemas['WebhookEndpointCreateRequest'];
export type WebhookEndpointUpdateRequest = Schemas['WebhookEndpointUpdateRequest'];
export type WebhookEndpointWithSecret = Schemas['WebhookEndpointWithSecret'];
export type WebhookDelivery = Schemas['WebhookDelivery'];
export type WebhookDeliveryList = Schemas['WebhookDeliveryList'];
export type Problem = Schemas['Problem'];
export type FieldError = Schemas['FieldError'];

/** Sends one HTTP request; the browser's fetch in production, a fake in tests. */
export type Transport = (url: string, init: RequestInit) => Promise<Response>;

/** The browser transport: same-origin fetch that never caches. */
export const browserTransport: Transport = (url, init) =>
  fetch(url, { ...init, credentials: 'same-origin', cache: 'no-store' });

/** The server answered with an error (RFC 9457 problem details when available). */
export class ApiError extends Error {
  readonly status: number;
  readonly problem: Problem | undefined;
  /** Seconds to wait before retrying, from a valid Retry-After header (429, 409, 503). */
  readonly retryAfterSeconds: number | undefined;

  constructor(status: number, problem: Problem | undefined, retryAfterSeconds?: number) {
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

export type ApiClient = {
  getSession(): Promise<Session>;
  signIn(email: string, password: string): Promise<Session>;
  signOut(): Promise<void>;
  listSenderIds(): Promise<string[]>;
  estimateMessage(body: string): Promise<MessageEstimate>;
  listMessages(params?: {
    cursor?: string;
    limit?: number;
    status?: MessageStatus;
  }): Promise<MessageList>;
  getMessage(id: string): Promise<MessageDetail>;
  createMessage(
    request: MessageCreateRequest,
    idempotencyKey: string,
  ): Promise<{ message: Message; replayed: boolean }>;
  listApiKeys(): Promise<ApiKey[]>;
  /** The response holds the full key once; callers keep it in memory only. */
  createApiKey(request: ApiKeyCreateRequest): Promise<ApiKeyCreated>;
  revokeApiKey(id: string): Promise<ApiKey>;
  listAuditEvents(params?: AuditEventQuery): Promise<AuditEventList>;
  getUsage(): Promise<UsageSummary>;
  /** The organization's prepaid balance and current rate (owners only). */
  getBilling(): Promise<BillingSummary>;
  /** The organization's ledger entries, newest first (owners only). */
  listBillingEntries(params?: { cursor?: string; limit?: number }): Promise<BillingEntryList>;
  /** The review step of a blast: counts, segments and invalid entries; nothing is stored. */
  previewBlast(request: BlastCreateRequest): Promise<BlastPreview>;
  createBlast(
    request: BlastCreateRequest,
    idempotencyKey: string,
  ): Promise<{ blast: Blast; replayed: boolean }>;
  listBlasts(params?: { cursor?: string; limit?: number }): Promise<BlastList>;
  getBlast(id: string): Promise<Blast>;
  listBlastRecipients(
    id: string,
    params?: { cursor?: string; limit?: number; status?: MessageStatus },
  ): Promise<BlastRecipientList>;
  /** The organization's opt-out list, newest first; phoneNumber finds one number. */
  listOptOuts(params?: {
    cursor?: string;
    limit?: number;
    phoneNumber?: string;
  }): Promise<OptOutList>;
  addOptOuts(phoneNumbers: string[]): Promise<OptOutAddResult>;
  removeOptOut(id: string): Promise<void>;
  /** The organization's status callback endpoints (owners only). */
  listWebhookEndpoints(): Promise<WebhookEndpointList>;
  /** The response holds the signing secret once; callers keep it in memory only. */
  createWebhookEndpoint(request: WebhookEndpointCreateRequest): Promise<WebhookEndpointWithSecret>;
  updateWebhookEndpoint(
    id: string,
    request: WebhookEndpointUpdateRequest,
  ): Promise<WebhookEndpoint>;
  deleteWebhookEndpoint(id: string): Promise<void>;
  /** The response holds the new signing secret once; callers keep it in memory only. */
  rotateWebhookEndpointSecret(
    id: string,
    currentPassword: string,
  ): Promise<WebhookEndpointWithSecret>;
  sendWebhookTestEvent(id: string): Promise<string>;
  listWebhookDeliveries(
    id: string,
    params?: { cursor?: string; limit?: number },
  ): Promise<WebhookDeliveryList>;
};

/**
 * The address of a blast's CSV report. It is downloaded by a normal link (same origin, the session
 * cookie), not through this client.
 */
export function blastReportUrl(id: string): string {
  return `${BASE}/blasts/${encodeURIComponent(id)}/reports`;
}

/** Filters and paging of the audit log; times are RFC 3339 (UTC). */
export type AuditEventQuery = {
  cursor?: string;
  limit?: number;
  action?: AuditAction;
  outcome?: AuditOutcome;
  occurredFrom?: string;
  occurredBefore?: string;
};

export type ApiClientOptions = {
  transport: Transport;
  /** The current session's CSRF token, if signed in. */
  csrfToken: () => string | undefined;
  /** Called when a request is refused because there is no valid session (401). */
  onUnauthenticated?: () => void;
};

const BASE = '/portal/v1';

export function createApiClient({
  transport,
  csrfToken,
  onUnauthenticated,
}: ApiClientOptions): ApiClient {
  // Returns the parsed JSON body (typed by the caller from the generated schema) and the response.
  async function request(
    method: 'GET' | 'POST' | 'PATCH' | 'DELETE',
    path: string,
    options: { body?: unknown; headers?: Record<string, string>; signIn?: boolean } = {},
  ): Promise<{ data: unknown; response: Response }> {
    const headers: Record<string, string> = { Accept: 'application/json', ...options.headers };
    if (options.body !== undefined) {
      headers['Content-Type'] = 'application/json';
    }
    const token = csrfToken();
    if (method !== 'GET' && !options.signIn && token !== undefined) {
      headers['X-CSRF-Token'] = token;
    }
    let response: Response;
    try {
      response = await transport(BASE + path, {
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
      if (response.status === 401 && !options.signIn) {
        onUnauthenticated?.();
      }
      throw new ApiError(
        response.status,
        isProblem(data) ? data : undefined,
        retryAfter(response.headers.get('Retry-After')),
      );
    }
    return { data, response };
  }

  return {
    async getSession() {
      return (await request('GET', '/session')).data as Session;
    },
    async signIn(email, password) {
      const { data } = await request('POST', '/session', {
        body: { email, password },
        signIn: true,
      });
      return data as Session;
    },
    async signOut() {
      await request('DELETE', '/session');
    },
    async listSenderIds() {
      return ((await request('GET', '/sender-ids')).data as Schemas['SenderIdList']).data;
    },
    async estimateMessage(body) {
      const { data } = await request('POST', '/message-estimates', { body: { body } });
      return data as MessageEstimate;
    },
    async listMessages(params = {}) {
      const query = new URLSearchParams();
      if (params.limit !== undefined) query.set('limit', String(params.limit));
      if (params.cursor !== undefined) query.set('cursor', params.cursor);
      if (params.status !== undefined) query.set('status', params.status);
      const suffix = query.size > 0 ? `?${query.toString()}` : '';
      return (await request('GET', `/messages${suffix}`)).data as MessageList;
    },
    async getMessage(id) {
      return (await request('GET', `/messages/${encodeURIComponent(id)}`)).data as MessageDetail;
    },
    async createMessage(body, idempotencyKey) {
      const { data, response } = await request('POST', '/messages', {
        body,
        headers: { 'Idempotency-Key': idempotencyKey },
      });
      return {
        message: data as Message,
        replayed: response.headers.get('Idempotent-Replayed') === 'true',
      };
    },
    async listApiKeys() {
      return ((await request('GET', '/api-keys')).data as Schemas['ApiKeyList']).data;
    },
    async createApiKey(body) {
      return (await request('POST', '/api-keys', { body })).data as ApiKeyCreated;
    },
    async revokeApiKey(id) {
      return (await request('DELETE', `/api-keys/${encodeURIComponent(id)}`)).data as ApiKey;
    },
    async listAuditEvents(params = {}) {
      const query = new URLSearchParams();
      if (params.limit !== undefined) query.set('limit', String(params.limit));
      if (params.cursor !== undefined) query.set('cursor', params.cursor);
      if (params.action !== undefined) query.set('action', params.action);
      if (params.outcome !== undefined) query.set('outcome', params.outcome);
      if (params.occurredFrom !== undefined) query.set('occurred_from', params.occurredFrom);
      if (params.occurredBefore !== undefined) query.set('occurred_before', params.occurredBefore);
      const suffix = query.size > 0 ? `?${query.toString()}` : '';
      return (await request('GET', `/audit-events${suffix}`)).data as AuditEventList;
    },
    async getUsage() {
      return (await request('GET', '/usage')).data as UsageSummary;
    },
    async getBilling() {
      return (await request('GET', '/billing')).data as BillingSummary;
    },
    async listBillingEntries(params = {}) {
      const query = new URLSearchParams();
      if (params.limit !== undefined) query.set('limit', String(params.limit));
      if (params.cursor !== undefined) query.set('cursor', params.cursor);
      const suffix = query.size > 0 ? `?${query.toString()}` : '';
      return (await request('GET', `/billing/entries${suffix}`)).data as BillingEntryList;
    },
    async previewBlast(body) {
      return (await request('POST', '/blast-previews', { body })).data as BlastPreview;
    },
    async createBlast(body, idempotencyKey) {
      const { data, response } = await request('POST', '/blasts', {
        body,
        headers: { 'Idempotency-Key': idempotencyKey },
      });
      return {
        blast: data as Blast,
        replayed: response.headers.get('Idempotent-Replayed') === 'true',
      };
    },
    async listBlasts(params = {}) {
      const query = new URLSearchParams();
      if (params.limit !== undefined) query.set('limit', String(params.limit));
      if (params.cursor !== undefined) query.set('cursor', params.cursor);
      const suffix = query.size > 0 ? `?${query.toString()}` : '';
      return (await request('GET', `/blasts${suffix}`)).data as BlastList;
    },
    async getBlast(id) {
      return (await request('GET', `/blasts/${encodeURIComponent(id)}`)).data as Blast;
    },
    async listBlastRecipients(id, params = {}) {
      const query = new URLSearchParams();
      if (params.limit !== undefined) query.set('limit', String(params.limit));
      if (params.cursor !== undefined) query.set('cursor', params.cursor);
      if (params.status !== undefined) query.set('status', params.status);
      const suffix = query.size > 0 ? `?${query.toString()}` : '';
      return (await request('GET', `/blasts/${encodeURIComponent(id)}/recipients${suffix}`))
        .data as BlastRecipientList;
    },
    async listOptOuts(params = {}) {
      const query = new URLSearchParams();
      if (params.limit !== undefined) query.set('limit', String(params.limit));
      if (params.cursor !== undefined) query.set('cursor', params.cursor);
      if (params.phoneNumber !== undefined) query.set('phone_number', params.phoneNumber);
      const suffix = query.size > 0 ? `?${query.toString()}` : '';
      return (await request('GET', `/opt-outs${suffix}`)).data as OptOutList;
    },
    async addOptOuts(phoneNumbers) {
      return (await request('POST', '/opt-outs', { body: { phone_numbers: phoneNumbers } }))
        .data as OptOutAddResult;
    },
    async removeOptOut(id) {
      await request('DELETE', `/opt-outs/${encodeURIComponent(id)}`);
    },
    async listWebhookEndpoints() {
      return (await request('GET', '/webhook-endpoints')).data as WebhookEndpointList;
    },
    async createWebhookEndpoint(body) {
      return (await request('POST', '/webhook-endpoints', { body }))
        .data as WebhookEndpointWithSecret;
    },
    async updateWebhookEndpoint(id, body) {
      return (await request('PATCH', `/webhook-endpoints/${encodeURIComponent(id)}`, { body }))
        .data as WebhookEndpoint;
    },
    async deleteWebhookEndpoint(id) {
      await request('DELETE', `/webhook-endpoints/${encodeURIComponent(id)}`);
    },
    async rotateWebhookEndpointSecret(id, currentPassword) {
      return (
        await request('POST', `/webhook-endpoints/${encodeURIComponent(id)}/secret-rotations`, {
          body: { current_password: currentPassword },
        })
      ).data as WebhookEndpointWithSecret;
    },
    async sendWebhookTestEvent(id) {
      const { data } = await request(
        'POST',
        `/webhook-endpoints/${encodeURIComponent(id)}/test-events`,
      );
      return (data as Schemas['WebhookTestEventQueued']).event_id;
    },
    async listWebhookDeliveries(id, params = {}) {
      const query = new URLSearchParams();
      if (params.limit !== undefined) query.set('limit', String(params.limit));
      if (params.cursor !== undefined) query.set('cursor', params.cursor);
      const suffix = query.size > 0 ? `?${query.toString()}` : '';
      return (
        await request('GET', `/webhook-endpoints/${encodeURIComponent(id)}/deliveries${suffix}`)
      ).data as WebhookDeliveryList;
    },
  };
}

/** Retry-After as whole seconds (the API sends delay-seconds only); undefined if absent or invalid. */
function retryAfter(value: string | null): number | undefined {
  if (value === null || !/^\d{1,9}$/.test(value.trim())) return undefined;
  return Number(value.trim());
}

function isProblem(value: unknown): value is Problem {
  return (
    typeof value === 'object' &&
    value !== null &&
    typeof (value as { type?: unknown }).type === 'string' &&
    typeof (value as { status?: unknown }).status === 'number'
  );
}
