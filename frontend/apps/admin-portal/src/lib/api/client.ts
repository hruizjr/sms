import { createRequester, type Transport } from '@sms/ui/http';
import type { components } from './schema.gen';

/*
 * The single typed client of the admin API (AGENTS.md §8.5; DG-9.2, DG-9.5). Types come from
 * schema.gen.ts, generated from contracts/openapi/admin-api-v1.yaml; sending, problem details, the CSRF
 * header and Retry-After come from @sms/ui/http.
 *
 * Security:
 * - The session lives in the HttpOnly cookie __Host-sms_admin_session set by cmd/admin; this code never
 *   sees or stores it, and nothing is written to browser storage (G8-35, G8-36).
 * - Every state-changing request carries the session's CSRF token in X-CSRF-Token; the browser adds the
 *   Origin header the server checks.
 * - Requests go to the admin origin only (relative URLs; the CSP allows connect-src 'self').
 * - Setup tokens, TOTP secrets, recovery codes and setup links are returned to the caller once and are
 *   never kept by this client (DG-9.5).
 */

export { ApiError, browserTransport, NetworkError, type Transport } from '@sms/ui/http';

type Schemas = components['schemas'];
export type Session = Schemas['Session'];
export type AdminPermission = Schemas['AdminPermission'];
export type AdminRole = Schemas['AdminRole'];
export type AdminStatus = Schemas['AdminStatus'];
export type AdminUser = Schemas['AdminUser'];
export type TotpEnrolment = Schemas['TotpEnrolment'];
export type EnrolmentResult = Schemas['EnrolmentResult'];
export type SetupStart = Schemas['SetupStart'];
export type SetupLink = Schemas['SetupLink'];
export type Invitation = Schemas['Invitation'];
export type OwnSession = Schemas['OwnSession'];
export type StatusResult = Schemas['StatusResult'];
export type Organization = Schemas['Organization'];
export type OrganizationStatus = Schemas['OrganizationStatus'];
export type OrganizationList = Schemas['OrganizationList'];
export type OrganizationRateLimits = Schemas['OrganizationRateLimits'];
export type ApiKeyRateLimits = Schemas['ApiKeyRateLimits'];
export type RateLimitPolicy = Schemas['RateLimitPolicy'];
export type RateLimitOperation = Schemas['RateLimitOperation'];
export type RateLimitChange = Schemas['RateLimitChange'];
export type Quotas = Schemas['Quotas'];
export type OrganizationQuotas = Schemas['OrganizationQuotas'];
export type QuotaChange = Schemas['QuotaChange'];
export type AuditEvent = Schemas['AuditEvent'];
export type AuditEventList = Schemas['AuditEventList'];
export type AuditAction = Schemas['AuditAction'];
export type AuditOutcome = Schemas['AuditOutcome'];
export type SecurityEvent = Schemas['SecurityEvent'];
export type SecurityEventList = Schemas['SecurityEventList'];
export type SecurityEventAction = Schemas['SecurityEventAction'];
export type SecurityEventOutcome = Schemas['SecurityEventOutcome'];
export type SenderIdStatus = Schemas['SenderIdStatus'];
export type SenderIdQueue = Schemas['SenderIdQueue'];
export type SenderIdQueueEntry = Schemas['SenderIdQueueEntry'];
export type SenderIdConflict = Schemas['SenderIdConflict'];
export type OrganizationSenderIds = Schemas['OrganizationSenderIds'];
export type OrganizationSenderId = Schemas['OrganizationSenderId'];
export type OrganizationSenderIdRequest = Schemas['OrganizationSenderIdRequest'];
export type SenderIdLifecycleEvent = Schemas['SenderIdLifecycleEvent'];
export type SenderIdChange = Schemas['SenderIdChange'];
export type SenderIdSharingAuthorization = Schemas['SenderIdSharingAuthorization'];
export type SenderIdSharingTerms = Schemas['SenderIdSharingTerms'];
export type SenderIdSharingOperationResult = Schemas['SenderIdSharingOperationResult'];
export type SenderIdSharingAbandonResult = Schemas['SenderIdSharingAbandonResult'];

/** A new sharing authorization of a held sender ID (Super Admin; G8-69, TD-3). */
export type SharingRecordInput = {
  senderId: string;
  organizationIds: string[];
  terms: SenderIdSharingTerms;
  provisioningReference: string;
};

/** New terms of an active authorization; the provisioning reference is needed for new members. */
export type SharingRenewInput = {
  organizationIds: string[];
  terms: SenderIdSharingTerms;
  provisioningReference: string | undefined;
};

/** Ends an authorization; keepOrganizationId keeps that holder exclusively. */
export type SharingEndInput = {
  keepOrganizationId: string | undefined;
  customerReason: string | undefined;
};

/** A decision on a pending request (sender_ids:approve; fresh MFA and a reason). */
export type SenderIdRequestDecision =
  | { action: 'approve'; reason: string; provisioningReference: string; customerReason?: string }
  | { action: 'reject'; reason: string; customerReason: string };

/** A change of a held sender ID's status (sender_ids:approve; fresh MFA and a reason). */
export type SenderIdStatusAction = 'suspend' | 'reinstate' | 'revoke';

/** Filters of the platform security events: the time range (at most 31 days) is required. */
export type SecurityEventFilter = {
  from: string;
  before: string;
  action?: SecurityEventAction;
  outcome?: SecurityEventOutcome;
  /** A masked prefix, for example 203.0.113.0/24 (no exact-address search, TD-12). */
  sourcePrefix?: string;
  cursor?: string;
};

/** Filters of the platform administration audit; every field is optional. */
export type AuditFilter = {
  action?: AuditAction;
  outcome?: AuditOutcome;
  from?: string;
  before?: string;
  cursor?: string;
};

/** The organization status changes (tenants:change_status; fresh MFA and a reason). */
export type OrganizationAction = 'activate' | 'suspend' | 'reactivate';

/** Filters of the organization registry; every field is optional. */
export type OrganizationFilter = {
  status?: OrganizationStatus;
  q?: string;
  cursor?: string;
};

/** The second factor of a sign-in: a TOTP code or one recovery code. */
export type SecondFactor = { totpCode: string } | { recoveryCode: string };

/** The administrator actions that need only a reason (and fresh MFA). */
export type ReasonAction =
  'disable' | 'enable' | 'mfa-reset' | 'invitation-revocation' | 'session-revocation';

export type AdminApiClient = {
  getSession(): Promise<Session>;
  signIn(email: string, password: string): Promise<Session>;
  completeSignIn(factor: SecondFactor): Promise<Session>;
  /** A new TOTP secret, shown once (after an MFA reset). */
  startMfaEnrolment(): Promise<TotpEnrolment>;
  /** Confirms the secret; the result holds ten recovery codes, shown once. */
  confirmMfaEnrolment(totpCode: string): Promise<EnrolmentResult>;
  signOut(): Promise<void>;
  /** Opens the 5-minute fresh-MFA window; returns its end. */
  stepUp(totpCode: string): Promise<string>;
  startSetup(token: string): Promise<SetupStart>;
  /** Activates the account; returns ten recovery codes, shown once. No session is created. */
  completeSetup(token: string, password: string, totpCode: string): Promise<string[]>;
  listOwnSessions(): Promise<OwnSession[]>;
  revokeOwnSession(id: string): Promise<void>;
  changeOwnPassword(currentPassword: string, newPassword: string, reason: string): Promise<void>;
  getRecoveryCodeCount(): Promise<number>;
  /** Ten new codes, shown once; every earlier code stops working. */
  regenerateRecoveryCodes(reason: string): Promise<string[]>;
  listAdminUsers(): Promise<AdminUser[]>;
  /** The result holds the setup link's token, shown once. */
  inviteAdminUser(email: string, role: AdminRole, reason: string): Promise<Invitation>;
  changeAdminUserRole(id: string, role: AdminRole, reason: string): Promise<void>;
  /** A new setup link, shown once. */
  resetAdminUserCredentials(id: string, reason: string): Promise<SetupLink>;
  adminUserAction(id: string, action: ReasonAction, reason: string): Promise<void>;
  /** The organization registry, newest first (tenants:read). Not an audited read. */
  listOrganizations(filter: OrganizationFilter): Promise<OrganizationList>;
  /** A new organization, pending (tenants:create; no reason or fresh MFA). */
  createOrganization(displayName: string): Promise<Organization>;
  getOrganization(id: string): Promise<Organization>;
  changeOrganizationStatus(
    id: string,
    action: OrganizationAction,
    reason: string,
  ): Promise<Organization>;
  /** The organization's and its active API keys' rate limits; recorded in the platform audit. */
  getRateLimits(id: string): Promise<OrganizationRateLimits>;
  /** Sets the organization's policy (apiKeyId undefined) or one API key's. */
  setRateLimit(
    id: string,
    apiKeyId: string | undefined,
    operation: RateLimitOperation,
    policy: { requests_per_second: number; capacity: number },
    reason: string,
  ): Promise<RateLimitChange>;
  /** Removes an override: the approved default applies again. */
  resetRateLimit(
    id: string,
    apiKeyId: string | undefined,
    operation: RateLimitOperation,
    reason: string,
  ): Promise<RateLimitChange>;
  /** The quotas and today's and this month's usage; recorded in the platform audit. */
  getQuotas(id: string): Promise<OrganizationQuotas>;
  /** Replaces the four quotas; an absent quota is removed. */
  setQuotas(id: string, quotas: Quotas, reason: string): Promise<QuotaChange>;
  /** Platform security events, newest first, masked addresses; recorded in the platform audit. */
  listSecurityEvents(filter: SecurityEventFilter): Promise<SecurityEventList>;
  /**
   * One security event's full source address (fresh MFA and a justification; audited every time). The
   * caller keeps it only while it is shown (G8-76).
   */
  revealSecurityEventSourceIp(id: string, justification: string): Promise<string>;
  /** The platform administration audit, newest first, masked addresses; the read is audited. */
  listAuditEvents(filter: AuditFilter): Promise<AuditEventList>;
  /** One audit record's full source address (Super Admin; fresh MFA and a justification; audited). */
  revealAuditSourceIp(id: string, justification: string): Promise<string>;
  /** Pending sender ID requests of every organization, oldest first, with conflicts; the read is audited. */
  listSenderIdQueue(cursor?: string): Promise<SenderIdQueue>;
  /** An organization's sender IDs, latest requests and lifecycle history; the read is audited. */
  getOrganizationSenderIds(organizationId: string): Promise<OrganizationSenderIds>;
  decideSenderIdRequest(
    organizationId: string,
    requestId: string,
    decision: SenderIdRequestDecision,
  ): Promise<SenderIdChange>;
  /** Suspends, reinstates or revokes the sender ID with this exact original value. */
  changeSenderIdStatus(
    organizationId: string,
    action: SenderIdStatusAction,
    senderId: string,
    reason: string,
    customerReason: string | undefined,
  ): Promise<SenderIdChange>;
  /** The sharing authorizations, newest first, with their terms, members, holders and operations. */
  listSenderIdSharing(): Promise<SenderIdSharingAuthorization[]>;
  recordSenderIdSharing(
    input: SharingRecordInput,
    reason: string,
  ): Promise<SenderIdSharingOperationResult>;
  renewSenderIdSharing(
    authorizationId: string,
    input: SharingRenewInput,
    reason: string,
  ): Promise<SenderIdSharingOperationResult>;
  endSenderIdSharing(
    authorizationId: string,
    input: SharingEndInput,
    reason: string,
  ): Promise<SenderIdSharingOperationResult>;
  abandonSenderIdSharing(
    authorizationId: string,
    reason: string,
  ): Promise<SenderIdSharingAbandonResult>;
};

export type AdminApiClientOptions = {
  transport: Transport;
  /** The current session's CSRF token, if signed in. */
  csrfToken: () => string | undefined;
  /** Called when a request is refused because there is no valid session (401). */
  onUnauthenticated?: () => void;
};

const BASE = '/admin/v1';

export function createAdminApiClient({
  transport,
  csrfToken,
  onUnauthenticated,
}: AdminApiClientOptions): AdminApiClient {
  const request = createRequester({ transport, basePath: BASE, csrfToken, onUnauthenticated });
  const user = (id: string) => `/admin-users/${encodeURIComponent(id)}`;
  const organization = (id: string) => `/organizations/${encodeURIComponent(id)}`;
  const rateLimit = (id: string, apiKeyId: string | undefined, operation: RateLimitOperation) =>
    apiKeyId === undefined
      ? `${organization(id)}/rate-limits/${operation}`
      : `${organization(id)}/api-keys/${encodeURIComponent(apiKeyId)}/rate-limits/${operation}`;

  return {
    async getSession() {
      return (await request('GET', '/session')).data as Session;
    },
    async signIn(email, password) {
      const { data } = await request('POST', '/session', {
        body: { email, password },
        anonymous: true,
      });
      return data as Session;
    },
    async completeSignIn(factor) {
      // A wrong code answers 401 invalid-credentials: an answer to this request, not an ended session.
      const body =
        'totpCode' in factor
          ? { totp_code: factor.totpCode }
          : { recovery_code: factor.recoveryCode };
      return (await request('POST', '/session/second-factor', { body, checksCredentials: true }))
        .data as Session;
    },
    async startMfaEnrolment() {
      return (await request('POST', '/session/mfa-enrolment')).data as TotpEnrolment;
    },
    async confirmMfaEnrolment(totpCode) {
      const { data } = await request('POST', '/session/mfa-enrolment/confirmation', {
        body: { totp_code: totpCode },
        checksCredentials: true,
      });
      return data as EnrolmentResult;
    },
    async signOut() {
      await request('DELETE', '/session');
    },
    async stepUp(totpCode) {
      const { data } = await request('POST', '/session/step-up', { body: { totp_code: totpCode } });
      return (data as Schemas['StepUpResult']).fresh_mfa_until;
    },
    async startSetup(token) {
      const { data } = await request('POST', '/setup/start', { body: { token }, anonymous: true });
      return data as SetupStart;
    },
    async completeSetup(token, password, totpCode) {
      const { data } = await request('POST', '/setup/completion', {
        body: { token, password, totp_code: totpCode },
        anonymous: true,
      });
      return (data as Schemas['RecoveryCodes']).recovery_codes;
    },
    async listOwnSessions() {
      return ((await request('GET', '/me/sessions')).data as Schemas['OwnSessionList']).data;
    },
    async revokeOwnSession(id) {
      await request('DELETE', `/me/sessions/${encodeURIComponent(id)}`);
    },
    async changeOwnPassword(currentPassword, newPassword, reason) {
      await request('POST', '/me/password', {
        body: { current_password: currentPassword, new_password: newPassword, reason },
        checksCredentials: true,
      });
    },
    async getRecoveryCodeCount() {
      return ((await request('GET', '/me/recovery-codes')).data as Schemas['RecoveryCodeStatus'])
        .remaining;
    },
    async regenerateRecoveryCodes(reason) {
      const { data } = await request('POST', '/me/recovery-codes', { body: { reason } });
      return (data as Schemas['RecoveryCodes']).recovery_codes;
    },
    async listAdminUsers() {
      return ((await request('GET', '/admin-users')).data as Schemas['AdminUserList']).data;
    },
    async inviteAdminUser(email, role, reason) {
      const { data } = await request('POST', '/admin-users', { body: { email, role, reason } });
      return data as Invitation;
    },
    async changeAdminUserRole(id, role, reason) {
      await request('POST', `${user(id)}/role-change`, { body: { role, reason } });
    },
    async resetAdminUserCredentials(id, reason) {
      const { data } = await request('POST', `${user(id)}/credential-reset`, { body: { reason } });
      return data as SetupLink;
    },
    async adminUserAction(id, action, reason) {
      await request('POST', `${user(id)}/${action}`, { body: { reason } });
    },
    async listOrganizations(filter) {
      const params = new URLSearchParams();
      if (filter.status !== undefined) params.set('status', filter.status);
      if (filter.q !== undefined && filter.q !== '') params.set('q', filter.q);
      if (filter.cursor !== undefined) params.set('cursor', filter.cursor);
      const query = params.toString();
      const { data } = await request(
        'GET',
        query === '' ? '/organizations' : `/organizations?${query}`,
      );
      return data as OrganizationList;
    },
    async createOrganization(displayName) {
      const { data } = await request('POST', '/organizations', {
        body: { display_name: displayName },
      });
      return data as Organization;
    },
    async getOrganization(id) {
      return (await request('GET', organization(id))).data as Organization;
    },
    async changeOrganizationStatus(id, action, reason) {
      const { data } = await request('POST', `${organization(id)}/${action}`, { body: { reason } });
      return data as Organization;
    },
    async getRateLimits(id) {
      return (await request('GET', `${organization(id)}/rate-limits`))
        .data as OrganizationRateLimits;
    },
    async setRateLimit(id, apiKeyId, operation, policy, reason) {
      const { data } = await request('PUT', rateLimit(id, apiKeyId, operation), {
        body: { ...policy, reason },
      });
      return data as RateLimitChange;
    },
    async resetRateLimit(id, apiKeyId, operation, reason) {
      const { data } = await request('POST', `${rateLimit(id, apiKeyId, operation)}/reset`, {
        body: { reason },
      });
      return data as RateLimitChange;
    },
    async getQuotas(id) {
      return (await request('GET', `${organization(id)}/quotas`)).data as OrganizationQuotas;
    },
    async setQuotas(id, quotas, reason) {
      const { data } = await request('PUT', `${organization(id)}/quotas`, {
        body: { ...quotas, reason },
      });
      return data as QuotaChange;
    },
    async listSecurityEvents(filter) {
      const params = new URLSearchParams({ from: filter.from, before: filter.before });
      if (filter.action !== undefined) params.set('action', filter.action);
      if (filter.outcome !== undefined) params.set('outcome', filter.outcome);
      if (filter.sourcePrefix !== undefined) params.set('source_prefix', filter.sourcePrefix);
      if (filter.cursor !== undefined) params.set('cursor', filter.cursor);
      return (await request('GET', `/security-events?${params.toString()}`))
        .data as SecurityEventList;
    },
    async revealSecurityEventSourceIp(id, justification) {
      const { data } = await request(
        'POST',
        `/security-events/${encodeURIComponent(id)}/source-ip`,
        { body: { justification } },
      );
      return (data as { source_ip: string }).source_ip;
    },
    async listAuditEvents(filter) {
      const params = new URLSearchParams();
      if (filter.action !== undefined) params.set('action', filter.action);
      if (filter.outcome !== undefined) params.set('outcome', filter.outcome);
      if (filter.from !== undefined) params.set('from', filter.from);
      if (filter.before !== undefined) params.set('before', filter.before);
      if (filter.cursor !== undefined) params.set('cursor', filter.cursor);
      const query = params.toString();
      return (
        await request(
          'GET',
          query === '' ? '/platform-audit-events' : `/platform-audit-events?${query}`,
        )
      ).data as AuditEventList;
    },
    async revealAuditSourceIp(id, justification) {
      const { data } = await request(
        'POST',
        `/platform-audit-events/${encodeURIComponent(id)}/source-ip`,
        { body: { justification } },
      );
      return (data as { source_ip: string }).source_ip;
    },
    async listSenderIdQueue(cursor) {
      const query = cursor === undefined ? '' : `?${new URLSearchParams({ cursor }).toString()}`;
      return (await request('GET', `/sender-id-requests${query}`)).data as SenderIdQueue;
    },
    async getOrganizationSenderIds(organizationId) {
      return (await request('GET', `${organization(organizationId)}/sender-ids`))
        .data as OrganizationSenderIds;
    },
    async decideSenderIdRequest(organizationId, requestId, decision) {
      const path = `${organization(organizationId)}/sender-id-requests/${encodeURIComponent(requestId)}/${decision.action}`;
      const body =
        decision.action === 'approve'
          ? {
              reason: decision.reason,
              provisioning_reference: decision.provisioningReference,
              ...(decision.customerReason === undefined
                ? {}
                : { customer_reason: decision.customerReason }),
            }
          : { reason: decision.reason, customer_reason: decision.customerReason };
      return (await request('POST', path, { body })).data as SenderIdChange;
    },
    async changeSenderIdStatus(organizationId, action, senderId, reason, customerReason) {
      const { data } = await request(
        'POST',
        `${organization(organizationId)}/sender-ids/${action}`,
        {
          body: {
            sender_id: senderId,
            reason,
            ...(customerReason === undefined ? {} : { customer_reason: customerReason }),
          },
        },
      );
      return data as SenderIdChange;
    },
    async listSenderIdSharing() {
      return (
        (await request('GET', '/sender-id-sharing-authorizations')).data as {
          data: SenderIdSharingAuthorization[];
        }
      ).data;
    },
    async recordSenderIdSharing(input, reason) {
      const { data } = await request('POST', '/sender-id-sharing-authorizations', {
        body: {
          sender_id: input.senderId,
          organization_ids: input.organizationIds,
          terms: input.terms,
          provisioning_reference: input.provisioningReference,
          reason,
        },
      });
      return data as SenderIdSharingOperationResult;
    },
    async renewSenderIdSharing(authorizationId, input, reason) {
      const { data } = await request('POST', `${sharing(authorizationId)}/renew`, {
        body: {
          organization_ids: input.organizationIds,
          terms: input.terms,
          ...(input.provisioningReference === undefined
            ? {}
            : { provisioning_reference: input.provisioningReference }),
          reason,
        },
      });
      return data as SenderIdSharingOperationResult;
    },
    async endSenderIdSharing(authorizationId, input, reason) {
      const { data } = await request('POST', `${sharing(authorizationId)}/end`, {
        body: {
          ...(input.keepOrganizationId === undefined
            ? {}
            : { keep_organization_id: input.keepOrganizationId }),
          ...(input.customerReason === undefined ? {} : { customer_reason: input.customerReason }),
          reason,
        },
      });
      return data as SenderIdSharingOperationResult;
    },
    async abandonSenderIdSharing(authorizationId, reason) {
      const { data } = await request('POST', `${sharing(authorizationId)}/abandon`, {
        body: { reason },
      });
      return data as SenderIdSharingAbandonResult;
    },
  };
}

function sharing(authorizationId: string): string {
  return `/sender-id-sharing-authorizations/${encodeURIComponent(authorizationId)}`;
}

/** The address an administrator opens to accept a setup link; the token stays in the fragment. */
export function setupLinkUrl(origin: string, token: string): string {
  return `${origin}/setup#${token}`;
}
