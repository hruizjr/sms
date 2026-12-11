import type {
  AdminPermission,
  AdminRole,
  AdminUser,
  Organization,
  Session,
  Transport,
} from '../lib/api/client';

/*
 * A fake admin API for tests: a transport that answers from a handler function and records every
 * request. Tests never touch the real network (the network guard in setup.ts blocks it).
 */

export type FakeRequest = {
  method: string;
  path: string;
  headers: Record<string, string>;
  body: unknown;
};

export type Handler = (request: FakeRequest) => Response | Promise<Response>;

export type FakeTransport = Transport & { calls: FakeRequest[] };

export function fakeTransport(handler: Handler): FakeTransport {
  const calls: FakeRequest[] = [];
  const transport = async (url: string, init: RequestInit): Promise<Response> => {
    const request: FakeRequest = {
      method: init.method ?? 'GET',
      path: url,
      headers: { ...(init.headers as Record<string, string> | undefined) },
      body: typeof init.body === 'string' ? JSON.parse(init.body) : undefined,
    };
    calls.push(request);
    return handler(request);
  };
  return Object.assign(transport, { calls });
}

export function json(
  status: number,
  body: unknown,
  headers: Record<string, string> = {},
): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  });
}

export function noContent(): Response {
  return new Response(null, { status: 204 });
}

export function problem(
  status: number,
  type: string,
  extra: Record<string, unknown> = {},
  headers: Record<string, string> = {},
): Response {
  return new Response(
    JSON.stringify({
      type: `https://api.example.invalid/problems/${type}`,
      title: type,
      status,
      detail: `${type} detail`,
      ...extra,
    }),
    { status, headers: { 'Content-Type': 'application/problem+json', ...headers } },
  );
}

export const CSRF = 'csrf-token-for-tests';

const PERMISSIONS: Record<AdminRole, AdminPermission[]> = {
  super_admin: [
    'tenants:read',
    'tenants:create',
    'tenants:change_status',
    'sender_ids:read',
    'sender_ids:approve',
    'sender_ids:authorize_sharing',
    'rate_limits:read',
    'rate_limits:manage',
    'quotas:read',
    'quotas:manage',
    'security_events:read',
    'security_events:reveal_source_ip',
    'platform_audit:read',
    'platform_audit:reveal_source_ip',
    'admin_users:read',
    'admin_users:manage',
  ],
  operations: [
    'tenants:read',
    'tenants:create',
    'tenants:change_status',
    'sender_ids:read',
    'sender_ids:approve',
    'rate_limits:read',
    'rate_limits:manage',
    'quotas:read',
    'quotas:manage',
    'security_events:read',
    'security_events:reveal_source_ip',
  ],
  finance: ['tenants:read', 'quotas:read'],
};

export const OWN_ID = '01930000-0000-7000-8000-000000000001';

/** A full session of a synthetic administrator with the given role. */
export function sessionFor(role: AdminRole = 'super_admin', extra: Partial<Session> = {}): Session {
  return {
    admin_user_id: OWN_ID,
    email: `${role.replace('_', '-')}@example.invalid`,
    role,
    permissions: PERMISSIONS[role],
    csrf_token: CSRF,
    environment: 'test',
    stage: 'full',
    mfa_enrolled: true,
    mfa_method: 'totp',
    restricted_mode: false,
    recovery_codes_remaining: 10,
    expires_at: '2026-12-10T12:00:00Z',
    idle_expires_at: '2026-12-10T04:30:00Z',
    ...extra,
  };
}

/** A pre-MFA session (after a correct password). */
export function preMfaSession(mfaEnrolled = true): Session {
  return sessionFor('super_admin', {
    stage: 'pre_mfa',
    mfa_enrolled: mfaEnrolled,
    permissions: [],
    mfa_method: undefined,
    recovery_codes_remaining: undefined,
  });
}

export function adminUser(extra: Partial<AdminUser> & { id: string; email: string }): AdminUser {
  return {
    role: 'operations',
    status: 'active',
    mfa_enrolled: true,
    created_at: '2026-12-01T01:00:00Z',
    activated_at: '2026-12-01T02:00:00Z',
    last_sign_in_at: '2026-12-09T03:00:00Z',
    ...extra,
  };
}

/** Ten synthetic recovery codes. */
export function recoveryCodes(prefix = 'rc'): string[] {
  return Array.from({ length: 10 }, (_, i) => `${prefix}${String(i).padStart(2, '0')}-abcd-efgh`);
}

/** A synthetic TOTP key (not a real secret) and its otpauth URI. */
export const TOTP_SECRET = 'JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP';
export const TOTP_URI = `otpauth://totp/SMS%20Platform:super-admin%40example.invalid?secret=${TOTP_SECRET}&issuer=SMS%20Platform`;

export const ORG_ID = '01930000-0000-7000-8000-0000000000a1';

/** A synthetic organization (active unless extra says otherwise). */
export function organization(extra: Partial<Organization> = {}): Organization {
  return {
    id: ORG_ID,
    display_name: 'Example Retail Co',
    status: 'active',
    created_at: '2026-12-01T01:00:00Z',
    updated_at: '2026-12-02T01:00:00Z',
    ...extra,
  };
}
