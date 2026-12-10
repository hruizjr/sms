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
  };
}

/** The address an administrator opens to accept a setup link; the token stays in the fragment. */
export function setupLinkUrl(origin: string, token: string): string {
  return `${origin}/setup#${token}`;
}
