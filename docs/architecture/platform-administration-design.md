# Platform Administration Design (Phase 4 Group 8)

| Status | Owner | Last updated |
| ------ | ----- | ------------ |
| **Partly approved.** Scope approved (G8-1 to G8-10, G8-23 to G8-25). Batch 1 (DG-1, DG-7) approved (G8-11 to G8-22). Batch 2 (DG-2, DG-3, DG-8) approved with adjustments (G8-26 to G8-46), and its follow-ups DG-3.7, DG-8.3 and DG-8.5 approved (G8-47 to G8-49). QR-code library `uqr@0.1.3` approved, subject to source review (G8-50). Batch 3 (DG-4, DG-5, DG-6, DG-10) **approved** (G8-51 to G8-71), corrected by the owner (G8-76 to G8-79), with engineering specifications G8-72 to G8-75 (revised after review against the code). Batch 3 closure and its review against Groups 9 to 14 approved (G8-82, G8-83). Batch 4 (DG-9, §8) approved (G8-84). Implementation plan (§11) approved (G8-85). **Implementation:** pull requests 8.1 (identity and audit foundation), 8.2 (admin portal shell) and 8.3 (organizations, limits and quotas) merged; pull request 8.4 (platform security events, with the platform audit page by owner decision G8-86) merged; pull request 8.5 split in two by the owner (G8-88): 8.5a (sender ID lifecycle, dispatcher boundary, review queue and both portals) merged, 8.5b (sharing authorizations and the G8-H1 gate run) implemented ([closure specification §11](platform-administration-batch3-closure.md#11-pull-request-85b-implementation-notes)). Pull request 8.2 details accepted by the owner (G8-87). Remaining open items and production prerequisites in §10 | Project owner | 2026-12-16 |

This document holds the design of **Phase 4 Group 8, platform administration foundation**. Owner decisions are
recorded in [decision log §25](../engineering/decision-log.md#25-phase-4-group-8--platform-administration-foundation-2026-11-29).
**Where this document and the decision log differ, the decision log wins.** Implementation starts only after the
owner approves the remaining decision groups (decision log §25.2).

Labels used throughout:

- **Approved (G8-n)** — an owner decision recorded in decision log §25 (cited).
- **Recommended** — a proposed default for the owner to approve, change or reject.
- **Open** — a question that needs owner input or outside information.

## Contents

1. [Approved scope](#1-approved-scope)
2. [Review batches](#2-review-batches)
3. [Reusable components from Groups 1–7](#3-reusable-components-from-groups-17)
4. [Prerequisites and security gates](#4-prerequisites-and-security-gates)
5. [Batch 1 — admin authorization and deployment (approved)](#5-batch-1--admin-authorization-and-deployment-approved)
6. [Batch 2 — authentication (approved)](#6-batch-2--authentication-approved)
7. [Batch 3 — audit, data access and sender IDs (approved)](#7-batch-3--audit-data-access-and-sender-ids-approved)
8. [Batch 4 — frontend (approved)](#8-batch-4--frontend-approved)
9. [Conflicts and open questions](#9-conflicts-and-open-questions)
10. [Remaining technical decisions and implementation prerequisites](#10-remaining-technical-decisions-and-implementation-prerequisites)
11. [Implementation plan (approved)](#11-implementation-plan-approved)

---

## 1. Approved scope

**Approved** (owner, 2026-11-29; decision log §25.1 and §25.3):

1. A separate internal administrator identity (G8-1).
2. Mandatory MFA for all human administrators (G8-2).
3. Admin RBAC with the roles Super Admin, Operations and Finance (G8-3).
4. Separate admin sessions and authorization (G8-4).
5. A new `frontend/apps/admin-portal`, sharing `packages/ui` (G8-5).
6. Tenant creation, activation, suspension and reactivation (G8-6).
7. A platform administration audit log with authenticated human attribution (G8-7).
8. Rate-limit and quota administration (G8-8), and the **sender ID lifecycle**: a customer request in the client
   portal, a pending-review queue, approval or rejection with a reason, and suspension or revocation with a
   reason, all audited (G8-25, amending G8-8).
9. Appropriately restricted access to platform security events (G8-9).
10. Internal administrator management, restricted to Super Admin (G8-13, G8-23).

**Out of scope** (G8-10):

- cross-tenant access to customer message contents;
- customer impersonation;
- billing, wallet and credit management;
- **client Owner management of customer users**;
- real telco adapter implementation;
- new messaging channels;
- carrier-specific documentary requirements for sender IDs (G8-25).

**Production condition** (G8-24): production admin functionality is not enabled until the external immutable
audit export (S-8) is operational and verified.

**Binding earlier decisions:**

| Requirement | Source |
| ----------- | ------ |
| MFA for every human internal admin account | D-021, MVP-04, security baseline §3 |
| Admin read access to tenant data is logged; impersonation would need justification, a time limit and an audit | Security baseline §3 |
| Cross-tenant reads only through a dedicated role, its own credentials and pool, explicit read-only policies and an application audit; no blanket `BYPASSRLS` | RLS-3 (§12.1), G1-9, `AGENTS.md` §10.7 |
| Platform administration records are kept outside a tenant's log, with a writer role, a reader policy and operator attribution | S-14, G6-25 |
| Sender ID approvals are visible to organization Owners in the tenant log | G6-25 |
| Rate-limit and quota changes are recorded in the organization's log in the same transaction | G7-5, G7-14 |
| An admin-portal outage must not stop message dispatch | `AGENTS.md` §6.2 |
| No email delivery exists; no self-registration | G3-4 |
| Router, data-fetching and form libraries, and the headless primitives library, need separate approval | ADR-0013, D-140 |

## 2. Review batches

| Batch | Decision groups | Status |
| ----- | --------------- | ------ |
| 1 | DG-1 RBAC permission matrix; DG-7 deployment and route separation | **Approved 2026-11-29** (G8-11 to G8-22) |
| 2 | DG-2 TOTP MFA, recovery codes and account recovery; DG-3 sessions, step-up and CSRF; DG-8 first Super Admin bootstrap and administrator invitations | **Approved 2026-11-29 with adjustments** (G8-26 to G8-46); follow-ups DG-3.7, DG-8.3 and DG-8.5 approved (G8-47 to G8-49) |
| 3 | DG-4 platform audit; DG-5 platform security events; DG-6 cross-tenant boundaries; DG-10 sender ID lifecycle (added by G8-25) | **Approved 2026-11-29** (G8-51 to G8-71; sharing rule set by the owner, G8-69); engineering specifications G8-72 to G8-75 |
| 4 | DG-9 frontend architecture and dependencies | **Approved 2026-12-10** (G8-84; §8) |

DG-8 now also covers administrator invitations, because the first Super Admin and every later administrator join
through the same one-time setup mechanism (G8-13).

## 3. Reusable components from Groups 1–7

**As is** means the module can be called unchanged. **Pattern** means the design is reused but the code is
specific to client users or to one tenant.

| Component | Location | Origin | Reuse in Group 8 |
| --------- | -------- | ------ | ---------------- |
| Tenant-context transaction helper (`InTenantTx`) | `backend/internal/database/tenant.go` | Group 1, RLS-2 | **As is.** Required for every tenant-specific operation (G8-19) |
| Role provisioning and role guard | `backend/internal/database/dbroles`, `roleguard.go` | Group 1, RLS-4 | **As is**, extended to `sms_admin` (G8-19) |
| RLS catalog guard | `backend/internal/database/rlsguard` | Group 1 | **As is** |
| Tenant registry and transitions | `backend/internal/tenancy` | Group 1 | **As is** for G8-6 |
| Tenant status enforced on every request; the dispatcher keeps a suspended tenant's messages queued | `internal/apikey/apikey.go:268`, `internal/portal/portal.go:587,693`, `internal/messaging/dispatcher.go:152` | Groups 2, 3 | **As is** |
| Argon2id with bounded concurrency | `backend/internal/portal/password.go` | G3-2, G6-12 | **Moves** to a technical package (DG-7.5, approved with G8-18) |
| Session design: hashed secret, `__Host-` cookie, idle and absolute expiry, revocation, derived CSRF token | `backend/internal/portal/portal.go` | G3-3, G3-5 | **Pattern** (DG-3) |
| Password re-authentication | `backend/internal/portal/portal.go` | G4-7 | **Pattern** (DG-3.9). The client account lockout (G3-3) is **not** used for administrators (G8-38) |
| Per-source sign-in limits | `backend/internal/signinlimit` | G6-11 | **Pattern** for admin throttling: own tables and values, independent of the Group 6 defaults (G8-38, DG-3.7) |
| Middleware: client IP and trusted proxies, request ID, access log, recovery, headers, metrics | `backend/internal/middleware` | Groups 1, 6 | **As is** |
| RFC 9457 problems, body limits, timeouts | `backend/internal/httpserver` | Groups 1–7 | **As is** |
| Tenant audit log rules: append-only, database-assigned identity and time, same transaction, deduplication | `backend/internal/audit`, migration `20261128120000` | G6-2, G6-3, G6-14, G6-16 | **As is** for tenant-visible events; **pattern** for the platform audit (DG-4) |
| Platform security events | migration `20261128120000` | G6-1 | **As is** as the data source (DG-5) |
| Sender ID approval | `messaging.Service.ApproveSenderID` (`internal/messaging/service.go:308`) | Group 2, G6-25 | **Replaced** by the lifecycle (DG-10). The current table holds only approved IDs |
| Rate-limit and quota services | `backend/internal/ratelimit`, `backend/internal/usage` | G7-5, G7-14 to G7-16 | **As is**, with an operator actor |
| API key secret generation and SHA-256 storage | `backend/internal/apikey` | Group 2 | **Pattern** for recovery codes and setup tokens (DG-2.6, DG-8.1) |
| Contract tooling and code generation | `contracts/`, `internal/publicapi`, `internal/portalapi` | ADR-0015 | **Pattern** for `admin-api-v1.yaml` |
| Integration-test harness | `backend/internal/database/dbtest` | Group 1 | **As is** |
| `packages/ui` tokens and primitives | `frontend/packages/ui` | ADR-0013 | **As is** (G8-5) |
| Router, typed API client, layout, table and form components | `frontend/apps/client-portal/src` | G3-6, Groups 4–5 | **After moving to `packages/ui`** (DG-9) |

## 4. Prerequisites and security gates

| Gate | Source | Group 8 action | Status |
| ---- | ------ | -------------- | ------ |
| RBAC design before identity implementation | S-2 | DG-1 | **Approved** (G8-11 to G8-17) |
| MFA, admin sessions, re-authentication | S-3, D-021 | DG-2, DG-3 | **Approved** (G8-26 to G8-39, G8-47) |
| Break-glass procedure | G8-44 | Out of scope; documented and approved procedure before production | **Production prerequisite** |
| Two active Super Admins | G8-45 | Required before normal production administration; enforced by a restricted production mode (G8-49) | **Production prerequisite** |
| Bootstrap credentials | G8-42, S-6 | `sms_admin_bootstrap` and the single-row guard approved (G8-48); issuance and removal per environment open | **Production prerequisite** |
| Platform administration audit with operator attribution | S-14 | DG-4 | **Approved** (G8-51 to G8-56) |
| External immutable audit export | S-8, G6-19 | DG-4 makes the platform audit exportable, with a production interlock (G8-55) that validates a signed, independently verifiable attestation, not just a reference (G8-77); activation conditions in G8-75. **Production admin functionality stays disabled until the export is operational and verified** (G8-24). The exporter, the storage and the tenant-log exporter role are S-8's own work | **Production prerequisite** |
| Cross-tenant access | RLS-3, G1-9 | Writes to one tenant only (G8-19, G8-58); the review queue through `sms_admin_review` (G8-59) and the guard allowlist (G8-60, G8-74) | **Approved** |
| Control/data-plane separation | ADR-0009 (Proposed) | Separate executable approved; ADR-0009 not accepted (G8-22) | **Approved** |
| Frontend libraries | ADR-0013, D-140 | DG-9; QR-code library `uqr@0.1.3` approved (G8-50), source review and exact pin required, not installed | **Approved** (G8-84) |
| TOTP encryption key management | S-6, G8-27 | Mandatory key with version metadata; a secret manager and a rotation procedure before production (DG-2.3) | Production gate |
| Trusted access layer for administrators | G8-21, D-145 | VPN or identity-aware proxy, without assuming fixed addresses | Production gate |
| Edge protection, monitoring, retention, penetration test | S-12, S-13, S-4, S-10 | Apply to the admin application | Production gates |
| Sender ID vetting policy and staffing | S-7, D-022, D-078 | The lifecycle (G8-25) provides the tooling. Vetting criteria and turnaround are not invented | Open |
| Partner ratification of MVP-01 and MVP-04 | §17.2 | None recorded | Open |

---

## 5. Batch 1 — admin authorization and deployment (approved)

The text below records the approved design (G8-11 to G8-22). Items still marked **Recommended** were not part of
the approval and are carried into later batches.

### DG-1 Admin RBAC (approved: G8-11 to G8-17)

- **Role model (G8-11).**
  - One fixed role per administrator, deny by default, no custom roles.
  - Role mapping fixed in code.
  - Administrators and client users are separate identity populations.
- **Permission matrix (G8-12):**

  | Permission | Allows | Super Admin | Operations | Finance |
  | ---------- | ------ | :---------: | :--------: | :-----: |
  | `tenants:read` | List and view organizations (ID, name, status, timestamps) | ✓ | ✓ | ✓ |
  | `tenants:create` | Create an organization (`pending`) | ✓ | ✓ | — |
  | `tenants:change_status` | Activate, suspend, reactivate | ✓ | ✓ | — |
  | `sender_ids:read` | View sender IDs and requests | ✓ | ✓ | — |
  | `sender_ids:approve` | Act on sender IDs (lifecycle permissions refined in DG-10) | ✓ | ✓ | — |
  | `rate_limits:read` | View rate-limit policies and API key metadata (never a secret or hash) | ✓ | ✓ | — |
  | `rate_limits:manage` | Set or reset rate-limit policies | ✓ | ✓ | — |
  | `quotas:read` | View quotas and usage counters | ✓ | ✓ | ✓ |
  | `quotas:manage` | Set or remove quotas | ✓ | ✓ | — |
  | `security_events:read` | Read platform security events (DG-5) | ✓ | ✓ | — |
  | `platform_audit:read` | Read the platform administration audit (DG-4) | ✓ | — | — |
  | `admin_users:read` | List administrators | ✓ | — | — |
  | `admin_users:manage` | Invite, create, disable, re-enable, change roles, reset MFA, revoke sessions (G8-13) | ✓ | — | — |

  Self-service actions need no permission:
  - signing in and out;
  - MFA enrolment;
  - one's own recovery codes, password and sessions.
- **Fresh MFA (G8-14, extended by G8-37):** the full list and mechanism are in DG-3.4.
- **Reasons (G8-15)** for sensitive actions, in particular tenant suspension and sender ID rejection and
  revocation. The recommended set and rules are in DG-3.5.
- **Session revocation (G8-16)** when an administrator is disabled, changes role or has MFA reset.
- **Last active Super Admin (G8-17):**
  - never disabled or demoted;
  - checked in one transaction with the administrator rows locked;
  - nobody changes their own role, disables themselves or resets their own MFA.
- **Enforcement and tests** (proposed in DG-1.6, part of the approval):
  - **Central check.** One central check against the operation's `x-required-permission`.
  - **Contract tests.** Every operation declares a permission from the `AdminPermission` enum.
  - **Authorization matrix test.** Every operation × every role, no session, a client session and an API key,
    derived from the contract and the role mapping.
  - **Guardrail tests.** Concurrent demotion of the last two Super Admins.
  - **Refusals.** Audited and deduplicated (G6-14 pattern).

### DG-7 Deployment and route separation (approved: G8-18 to G8-22)

- **Process and routes (G8-18).**
  - `cmd/admin` serves `/admin/v1` and health endpoints only, from `contracts/openapi/admin-api-v1.yaml`.
  - `cmd/api` never mounts admin routes, and tests prove each router answers `404` for the other's paths.
  - The target organization is named in the path; authorization comes from the permission only.
  - The code lives in `internal/admin`, and other modules are called only through their Go APIs.
  - The Argon2id hasher moves to a technical package, with a separate bounded queue for the admin process.
- **Database role (G8-19).**
  - `sms_admin` has its own credentials and pool.
  - It is not a superuser, has `NOBYPASSRLS` and owns no tables.
  - It has no unrestricted customer-data access and no migration credentials.
  - Tenant-specific operations run in `InTenantTx` under the existing RLS policies.
  - `sms_app` has no access to admin tables.
- **Origins (G8-20).**
  - Separate admin and client origins.
  - A reverse proxy serves the admin application at `/` and forwards `/admin/v1` to `cmd/admin` on the same
    origin.
  - In development, the admin dev server proxies `/admin/v1`.
- **Production access (G8-21).**
  - A trusted access layer (VPN or identity-aware proxy) in front of the admin origin.
  - **No assumption of fixed administrator IP addresses.**
  - The application's own sign-in and MFA remain required behind it.
- **Not implied (G8-22):**
  - ADR-0009 is not accepted;
  - no separate database server.

---

## 6. Batch 2 — authentication (approved)

DG-2, DG-3 and DG-8 were approved on 2026-11-29 with adjustments (G8-26 to G8-46, decision log §25.4).

The text below states the approved design. Items marked **Recommended** or **Open** were not part of the approval:

- two follow-up designs that the approval requires, DG-3.7 throttling and DG-8.3 bootstrap privilege;
- implementation details.

**Dependencies.** No Go dependency is needed: TOTP, AES-GCM, HMAC, SHA-256 and base32 are in the standard library,
and Argon2id is already approved (G3-2). **One frontend dependency needs separate approval:** the QR-code
library (DG-2.4, G8-30).

### DG-2 TOTP MFA, recovery codes and account recovery (approved: G8-26 to G8-32)

#### DG-2.1 Second factor (G8-26)

- **TOTP (RFC 6238).** SMS and email codes are rejected.
- **WebAuthn and passkeys.** A later, phishing-resistant option. It needs its own dependency approval.
  **Recommended:** evaluate it before production.

#### DG-2.2 Parameters (G8-26)

- SHA-1, 6 digits, a 30-second period and ±1 time step.
- Standard library only, with an injected clock.

#### DG-2.3 Secret storage (G8-27)

- **Secret.** 160 random bits per administrator, encrypted with AES-256-GCM.
- **Binding.** The administrator's ID is the additional authenticated data, so a copied ciphertext does not decrypt
  for another administrator.
- **Mandatory key.** `ADMIN_MFA_ENCRYPTION_KEY` has no default; `cmd/admin` refuses to start without a valid
  32-byte key.
- **Key version metadata (G8-27).** Each ciphertext row stores the version of the key that encrypted it.
- **Recommended configuration.**
  - `ADMIN_MFA_ENCRYPTION_KEY_VERSION` (a positive integer) names the current key.
  - New secrets are written with it.
  - Decryption looks up the key by the stored version.
  - This group configures **one** key. **Open:** how older keys are supplied during a rotation, and the
    re-encryption procedure. Both are needed before the first rotation, not for Group 8.
- **Production key management** remains a gate (S-6).

#### DG-2.4 Enrolment (G8-30, G8-32)

- **Mandatory.** Enrolment comes before every other admin endpoint (`403 mfa-enrolment-required`).
- **What is shown.** A **QR code generated locally in the browser**, plus the base32 secret and the `otpauth://`
  URI for manual entry, shown once with `no-store`. No external QR service, and no secret in any URL sent to a
  third party.
- **Confirmation.** A valid code activates the factor and issues the recovery codes.
- **No self-service re-enrolment** in this group. A device change goes through a Super Admin reset.
- **QR-code library: `uqr@0.1.3` approved (G8-50), subject to a source review and exact-version pinning; not
  installed yet.**
  - The implementation PR records the source review: the published package compared with its repository at
    `0.1.3`, no install scripts, no network access and no dynamic code.
  - It pins `0.1.3` exactly in `package.json` and the lockfile.
  - It renders inline SVG without relaxing the CSP.
  - It gives the `AGENTS.md` §2 rule 5 statement.
- The candidates compared before the approval, from the npm registry on 2026-11-29:

  | Package | Latest | Licence | Runtime dependencies | Last release |
  | ------- | ------ | ------- | -------------------- | ------------ |
  | `uqr` (unjs) | 0.1.3 | MIT | 0 | 2026-04-03 |
  | `qrcode-generator` | 2.0.4 | MIT | 0 | 2025-08-07 |
  | `qrcode` (node-qrcode) | 1.5.4 | MIT | 3 | 2024-08-05 |

  The owner selected `uqr` (G8-50). It has no runtime dependencies and can render inline SVG, which suits the strict
  Content-Security-Policy (G8-35).

  A Go-side generator was considered and is not recommended: the secret reaches the browser in either case, and
  a Go dependency gives no benefit.

#### DG-2.5 Replay protection (G8-28)

- The last accepted time step is stored per administrator.
- One conditional `UPDATE … WHERE last_step < $step` accepts a code. Equal or older steps are refused, also under
  concurrency.
- A step-up right after sign-in may need the next code.

#### DG-2.6 Recovery codes (G8-29, G8-31)

- **At least 128 bits per code**, from `crypto/rand`.
- **Stored** as SHA-256 hashes, shown once with `no-store`, single-use through an atomic update.
- **Regeneration** needs fresh MFA and replaces all earlier codes.
- **What a code can do.** **A recovery code completes a sign-in only; it never establishes fresh MFA** (G8-31).
- **Recommended format.**
  - 10 codes of 26 Crockford base32 characters (130 bits), shown in groups of 5 or 6 characters.
  - Input is case-insensitive and ignores separators.
- **Audit.** Each use is audited with the remaining count; a warning is shown at 2 or fewer.

#### DG-2.7 Account recovery (G8-32)

- **MFA reset or credential reset** by another Super Admin, with fresh MFA and a reason (G8-37, G8-15). It is
  never applied to oneself (G8-17).
- **One transaction.** The reset revokes all of the target's sessions (G8-16) and is audited together with the
  change.
- **Credential reset.** It issues a 24-hour setup link (G8-41).
- **Identity check.** Verifying who requests a reset is an operational procedure (D-078).

### DG-3 Admin session lifetimes, step-up authentication and CSRF (approved: G8-33 to G8-39)

#### DG-3.1 Cookie (G8-36)

- `__Host-sms_admin_session`: `HttpOnly`, `Secure`, `SameSite=Strict`, **`Path=/` set explicitly**, **no
  `Domain`**.
- The secret is 256 random bits, and only its hash is stored (G8-35).

#### DG-3.2 Lifetimes (G8-33)

- 15 minutes idle and 8 hours absolute.
- The idle timeout is extended at most once per minute.

#### DG-3.3 Sign-in sequence (G8-34, G8-35)

1. **Password.** A correct password creates a 5-minute server-side pre-MFA state, limited to the MFA and
   enrolment endpoints.
2. **Second factor.** Success discards it and issues a new session identifier and secret.
3. **Uniform responses.** Unknown, wrong-password and disabled accounts get the same response and similar timing,
   with a dummy hash for unknown emails. Throttled responses follow DG-3.7.

#### DG-3.4 Fresh MFA (G8-34, G8-37)

- A fresh authenticator code opens a **5-minute window bound to the session**. A recovery code never opens it
  (G8-31).
- The actions that require it are approved (G8-37):
  - role changes and MFA resets;
  - administrator invitations and credential resets;
  - disabling and re-enabling administrators;
  - revoking another administrator's sessions;
  - tenant activation, suspension and reactivation;
  - sender ID approval, rejection, suspension, reinstatement and revocation;
  - rate-limit and quota changes and resets;
  - one's own recovery-code regeneration and password change.
- Each of these operations carries `x-step-up-required: true` in the admin contract. A contract test checks the
  list, and the server answers `403 step-up-required` outside the window.

#### DG-3.5 Reasons (G8-15; as proposed)

- A required `reason` on fresh-MFA actions, 10 to 500 characters, no control characters, stored in the platform
  audit and rendered as text.
- Customer-facing reasons are designed in DG-10.

#### DG-3.6 Request protection (G8-35)

- A CSRF token in `X-CSRF-Token`, derived from the session secret with an admin-specific label.
- A strict `Origin` check on state-changing requests.
- No CORS headers.
- A CSP of `default-src 'self'; frame-ancestors 'none'`.
- `Cache-Control: no-store` and `Referrer-Policy: no-referrer`.

#### DG-3.7 Admin sign-in throttling (G8-38; **approved as G8-47**, 2026-11-29)

The approved constraints are:

- no global account lockout;
- separate account and source throttling;
- progressive, bounded delays;
- monitoring and alerts;
- values independent of the Group 6 defaults.

The mechanism and values below were **approved as G8-47** on 2026-11-29. They were not measured: they are initial
defaults, like the Group 6 values, and a change needs a measured rationale and owner approval.

**Approved mechanism (G8-47):**

1. **Delays are refusals, not sleeps.** A throttled attempt is answered immediately with `429` and `Retry-After`.
   The server never sleeps on a connection, which would let an attacker tie up connections and memory.
2. **Per source** (IPv4 address or IPv6 /64), counting failed attempts of any factor. After 5 failures in
   15 minutes, each further attempt from that source must wait 2^(n−5) seconds, capped at **5 minutes**. A
   success from the source resets its count.
3. **Per account, per source.** Failures against one account from one source back off from the third failure:
   1, 2, 4 … seconds, capped at **15 minutes**. This slows guessing against one account without affecting the
   same account from other sources.
4. **Per account, all sources.** A distributed guessing attempt against one administrator is slowed but never
   blocked.
   - After 20 failures in an hour, each further attempt for that account, from any source, must wait at least
     **30 seconds** after the previous one, capped at 30 seconds.
   - The real administrator, signing in from a source with no failures, therefore waits at most 30 seconds.
   - Sources without recent failures pass this account-wide delay.
5. **An account can never be locked indefinitely.** Every delay is bounded.
   - Together with the trusted access layer (G8-21), this means an attacker cannot keep an administrator out
     globally.
   - Their own source is throttled hardest, by rules 2 and 3.
6. **Uniform responses.** State is kept for unknown emails as well, keyed by a hash of the normalized email, so
   throttling reveals nothing about which accounts exist.
7. **Shared state.** All state lives in PostgreSQL, like the Group 6 limits: atomic, shared by all instances, and
   cleaned in bounded batches. The `signinlimit` code pattern is reused with its own tables and values.
8. **Monitoring.** Metrics for throttled attempts by layer, failed factor attempts by type, and accounts under
   account-wide delay, with **no email, address or account labels**. The alert conditions are added to security
   baseline §9.1:
   - any account under an account-wide delay;
   - a sustained failure rate;
   - any recovery-code use.

   An alert delivery system does not exist yet. Configuring alerting is part of S-13.

#### DG-3.8 Revocation (G8-39)

| Event | Sessions revoked |
| ----- | ---------------- |
| Disable, role change, MFA reset, credential reset | All of the target's sessions |
| Own password change | The administrator's other sessions |
| Sign-out | The current session |
| Self-service revocation | Any of one's own sessions |

Concurrent sessions are allowed and listed. The role is read on every request.

#### DG-3.9 Passwords (G8-39)

- The same rules and Argon2id parameters as client users.
- Changing one's own password needs the current password and fresh MFA.
- No expiry. A breached-password check stays open.

### DG-8 First Super Admin bootstrap and administrator invitations (approved: G8-40 to G8-46)

#### DG-8.1 Setup links (G8-41)

- Used for invitations, credential resets and the bootstrap.
- **Token.** 256 random bits, stored only as a SHA-256 hash, single-use, revocable, **valid for 24 hours**.
- **Delivery.** Shown once to the issuer and handed over out of band. No email is sent.
- **Acceptance.** The invitee sets a password, enrols and confirms TOTP, and receives recovery codes. Only then is
  the account active.
- **Before acceptance.** An invited account holds no permission and is not counted as an active Super Admin.

#### DG-8.2 Bootstrap (G8-40, G8-43)

- **Operation.** A bootstrap operation of `cmd/admin` creates an invited Super Admin and prints its setup link.
- **When it succeeds.** Only when no administrator record exists. Two concurrent runs cannot both succeed.
- **Credentials.** It uses the restricted bootstrap privilege of DG-8.3, never the runtime `sms_admin`
  credentials (G8-42).
- **Attribution (G8-43).**
  - A distinct actor type, `bootstrap`, never an administrator ID.
  - The initiating operator and a deployment or change reference, supplied as command arguments.
  - Both are stored as **declared, unverified** values in the audit details, and the record says so. This
    records what the operator stated without presenting it as an authenticated identity.
  - **Recommended:** both arguments required in production, optional in development and test.

#### DG-8.3 Restricted bootstrap privilege (G8-42; **option A and the single-row guard approved as G8-48**, 2026-11-29)

| Option | Assessment |
| ------ | ---------- |
| **A. A dedicated bootstrap role (recommended)** | A separate login role, for example `sms_admin_bootstrap`: not a superuser, `NOBYPASSRLS`, owning no table, with only the privileges first-admin creation needs (`INSERT` on administrators, setup tokens and the platform audit, and the `SELECT` the existence check needs). It has its own credentials, issued for the bootstrap and then disabled (`NOLOGIN`) by the database administrator. The role guard checks it the same way. It has no privilege on any tenant table |
| B. A one-time operation run by the database administrator during deployment | No extra role. But it runs with high privileges, bypasses the application's validation unless it calls the same code, and is harder to audit consistently |
| C. A `SECURITY DEFINER` function | Rejected. The project has avoided `SECURITY DEFINER` (G7-25), and it would run with the owner's privileges |

**Approved concurrency guard (G8-48):** a single-row bootstrap table whose primary key allows exactly one row,
inserted in the same transaction as the first administrator. A second bootstrap fails on the key, whatever the
timing, and the bootstrap role needs no table lock privilege.

**Open (production prerequisite, G8-48):**

- how the bootstrap role's credentials are issued and removed in each environment (S-6, D-145);
- whether disabling the role afterwards is verified automatically.

Recommended: a startup check of `cmd/admin` in production that warns while `sms_admin_bootstrap` can still log in
after an administrator exists.

#### DG-8.4 Break-glass (G8-44)

Out of scope; a production prerequisite. A documented, separately approved procedure is needed before
production.

#### DG-8.5 Two Super Admins (G8-45)

At least two active Super Admins are required before normal production administration begins.

**Approved enforcement (G8-49):**

- in production, until two active, MFA-enrolled Super Admins exist, `cmd/admin` allows only sign-in,
  enrolment and administrator management, and refuses every other admin action with `403`;
- the state is shown in the admin application.

Disabling one of exactly two Super Admins is allowed. It returns production to this restricted mode until a second
Super Admin is active again (G8-49; G8-17 protects only the last one).

#### DG-8.6 Development and test (G8-46)

- The same bootstrap and invitation paths are used.
- No `smsctl` command creates administrators.

### Batch 2 acceptance tests

**DG-2:**

1. **TOTP.**
   - The RFC 6238 Appendix B SHA-1 vectors pass, truncated to 6 digits.
   - ±1 step is accepted; ±2 steps is refused.
2. **Replay.**
   - A reused code is refused, and two concurrent requests with one code produce one success.
   - An older step is refused.
3. **Encryption.**
   - The ciphertext decrypts only for its administrator.
   - Tampering fails.
   - The stored key version is written and used.
   - Startup fails without a key or with a malformed one.
   - No plaintext secret is in the database.
4. **Enrolment.**
   - The enrolment gate holds on every admin endpoint.
   - An unconfirmed factor cannot sign in.
   - The enrolment response is `no-store`.
   - The QR code is rendered without network requests, which is checked in the frontend tests.
5. **Recovery codes.**
   - At least 128 bits each.
   - Single use under concurrency.
   - Regeneration invalidates the old set.
   - A recovery-code sign-in does not open the fresh-MFA window.
6. **Resets.** An MFA reset or credential reset needs `admin_users:manage`, fresh MFA and a reason. It is refused on
   oneself, and it revokes sessions in the same transaction as its audit record.
7. **No leakage.** No secret, code, recovery code, token or key appears in logs, audit details, errors or metrics.

**DG-3:**

1. **Cookie.** Exactly `HttpOnly; Secure; SameSite=Strict; Path=/` with no `Domain`. The admin and client cookies are
   each refused by the other application.
2. **Lifetimes.** 15-minute idle and 8-hour absolute expiry, and a 5-minute pre-MFA expiry, with an injected
   clock. The pre-MFA state reaches only the MFA endpoints.
3. **Rotation.** The session secret changes at MFA, and the pre-MFA secret becomes invalid.
4. **Fresh MFA.**
   - Every operation in G8-37 answers `403 step-up-required` without fresh MFA and after 5 minutes.
   - The window is bound to its session.
   - The contract test matches G8-37.
5. **Reasons.** Missing or invalid reasons give `400`, and the reason is stored.
6. **Request protection.**
   - CSRF: a missing or wrong token gives `403`.
   - `Origin`: missing or different gives `403`.
   - No CORS headers on any response.
   - The CSP and `no-store` headers are present.
7. **Throttling** (after DG-3.7 is approved):
   - Each layer's delay grows and is capped.
   - Many failures from source A never prevent a correct sign-in from source B beyond the account-wide bound.
   - Unknown and known emails throttle identically.
   - Throttled requests never check a password.
   - State is shared across two instances.
8. **Revocation.** Each trigger in DG-3.8 revokes the right sessions in the same transaction as the change.

**DG-8:**

1. **Bootstrap.**
   - It succeeds once on an empty database.
   - It is refused when any administrator exists.
   - Two concurrent runs produce one success.
   - It uses the bootstrap role, not `sms_admin`, and `sms_admin` itself cannot bootstrap.
   - The audit record has actor type `bootstrap`, with declared operator and reference values marked unverified.
2. **Setup tokens.**
   - Hash only, single use.
   - Refused after 24 hours, after revocation and after use.
   - Never logged.
3. **Acceptance.**
   - No session exists before password, TOTP confirmation and recovery codes.
   - An abandoned flow stays `invited`.
4. **Invitations.**
   - `admin_users:manage`, fresh MFA and a reason are required.
   - Operations and Finance are refused.
5. **Super Admin count.** An invited Super Admin is not counted. The production two-Super-Admin rule holds (after
   DG-8.5 enforcement is approved).

---

## 7. Batch 3 — audit, data access and sender IDs (approved)

**Status:** approved by the owner on 2026-11-29 (G8-51 to G8-71, decision log §25.6), with every recommendation below
**except DG-10.7**, where the owner set the sharing rule (G8-69). The owner then corrected DG-5.2 (masked source IPs,
G8-76), DG-4.5 (signed attestation, G8-77), TD-2 (normalization, G8-78) and TD-1 (sharing registry, G8-79); the
sections below are updated accordingly. Where this section says "Recommended", "Decision
needed" or "Alternative", the decision log records what was approved. The engineering specifications written with the
approval (G8-72 to G8-75) are in decision log §25.7 and in DG-10.3a below. The labels below are kept as they were
reviewed:

- **Approved (G…-n)** — an earlier owner decision this design must follow;
- **Recommended** — the proposed default;
- **Alternative** — a considered option, with its trade-off;
- **Decision needed** — a question with no safe default.

**No new dependency** is needed for Batch 3. Exact column lists, constraint names and SQL belong to the
implementation PR. The tables and grants below describe intent, not final DDL.

### 7.0 How the four decision groups fit together

| Record | Owner | Who writes | Who reads | Purpose |
| ------ | ----- | ---------- | --------- | ------- |
| `security_audit_events` (exists, G6-1) | Tenant (RLS) | `sms_app`, and `sms_admin` in the tenant's context (new) | Organization Owners (portal); Super Admin only through DG-6 rules | What happened **to an organization**, visible to its Owners |
| `platform_security_events` (exists, G6-1) | Platform | `sms_app`, `sms_admin` | Super Admin and Operations (DG-5) | Security signals **not attributable to an authenticated identity**: unknown-account sign-ins, malformed or throttled attempts |
| Platform administration audit (new, DG-4) | Platform | `sms_admin`, `sms_admin_bootstrap` | Super Admin (`platform_audit:read`) | What **administrators** did and tried, including their sign-ins, with authenticated attribution |
| Sender ID lifecycle tables (new, DG-10) | Tenant (RLS) | `sms_app` (customer requests), `sms_admin` (decisions, in the tenant's context) | The organization (portal); administrators per tenant; the review queue through DG-6 | The request, decision and status history of each sender ID |

An administrative action usually writes **two** records in one transaction:

- the platform administration audit, which is complete and internal;
- the organization's audit log, which customers see and which never names the administrator (DG-10.8).

---

### DG-4 Platform administration audit (S-14, G8-7, G8-24)

#### DG-4.1 Ownership and table

**Approved inputs:**

- platform records stay outside a tenant's log (S-14, G6-25);
- attribution to authenticated administrators (G8-7);
- a distinct bootstrap actor (G8-43);
- reasons (G8-15);
- designed for external export (G8-24).

**Recommended:** one platform-owned, append-only table, `platform_admin_audit_events`, owned by `sms_migrator`.

| Column (intent) | Rule |
| --------------- | ---- |
| `id` | UUIDv7, assigned by PostgreSQL. The application has no privilege on it (G6-16 pattern) |
| `seq` | `bigint GENERATED ALWAYS AS IDENTITY`: the export cursor (DG-4.5). Not gap-free, and not described as gap-free |
| `occurred_at` | `clock_timestamp()`, assigned by PostgreSQL |
| `actor_type` | `admin` \| `bootstrap` \| `anonymous`. `system` is reserved for a future, separately approved scheduled job; none exists |
| `actor_admin_id`, `actor_role` | Required for `admin`; the role **at the time**. Null otherwise |
| `actor_session_id` | The admin session's ID (not its secret), so that actions can be correlated per sign-in |
| `action`, `outcome` | A closed list (CHECK). Outcome is `success` \| `failure` \| `denied` \| `enforced` (throttling applied) |
| `target_type`, `target_id` | For example `tenant`, `admin_user`, `sender_id_request`, `sender_id`, `rate_limit_policy`, `quota` |
| `target_tenant_id` | The organization affected, if any (FK to `tenants`). **Decision needed (DG-4.2)** |
| `fresh_mfa` | Whether the action ran inside a fresh-MFA window (G8-34, G8-37) |
| `reason` | The internal reason, 10–500 characters (G8-15, DG-3.5). Required for every G8-37 action |
| `request_id`, `source_ip`, `user_agent` | As in G6-4, with the same constraints |
| `details` | A closed JSON object of at most 4 KiB: before and after values, filters used for reads, and the bootstrap's declared operator and change reference marked `unverified` (G8-43). Never a secret, password, TOTP secret or code, recovery code, setup token, API key, hash or message text |

**Integrity rules:**

- the Group 6 `reject_audit_event_change()` trigger rejects `UPDATE`, `DELETE` and `TRUNCATE` by any role;
- no application role has `UPDATE`, `DELETE` or `TRUNCATE`;
- an `(actor_admin_id, occurred_at)` index serves the audit page.

**Alternatives:**

| Option | Trade-off |
| ------ | --------- |
| Reuse `platform_security_events` | Mixes attributed actions with anonymous signals, and widens its readers to everything administrators do. Rejected (DG-5.1) |
| Write administrative actions into the tenant log only | Violates S-14 and G6-25. Rejected |
| One table per action type | More tables and joins for no benefit |

#### DG-4.2 The `target_tenant_id` column and the RLS catalog guard — **Decision needed**

- **What the guard checks.** It inspects tables with a column named `tenant_id`.
- **This table is different.** It is platform-owned and must be readable across organizations by Super Admins.
  It cannot carry the tenant RLS policy.
- **Recommended:** name the column `target_tenant_id`. Record explicitly in the decision log that this is a
  platform-owned reference to the affected organization, **not tenant-owned data**. Add a catalog test that lists
  the platform-owned tables allowed to reference `tenants` under another column name, so that a new one cannot
  appear unnoticed.
- **Alternative:** name it `tenant_id` and add the table to the guard's `Exceptions` list, as G3-1 did. That is the
  same exemption in a more visible form.

#### DG-4.3 Writer and reader permissions

**Recommended:**

| Role | Privilege on the platform audit |
| ---- | ------------------------------- |
| `sms_admin` (G8-19) | `INSERT` on every column except `id`, `seq` and `occurred_at`; `SELECT` (the API filters by `platform_audit:read`) |
| `sms_admin_bootstrap` (G8-48) | `INSERT` only. **Recommended:** a `BEFORE INSERT` trigger (`SECURITY INVOKER`) that accepts rows from this role only with `actor_type = 'bootstrap'` and action `admin.bootstrap`, and refuses `bootstrap` rows from any other role. **Decision needed:** this database-enforced restriction, or only a test of the bootstrap code path |
| `sms_app` | **None**. The client API cannot read or write the platform audit |
| `sms_migrator` | Owner. Not used at runtime |
| Future exporter role (DG-4.5) | `SELECT` only, defined with the export |

**Reading in the application:**

- `platform_audit:read` is held by Super Admin only (G8-12).
- Filters: actor, action, outcome, target organization and time range.
- Cursor pages of at most 100 rows. No bulk export in the application.
- Each read is itself audited (DG-4.6).

#### DG-4.4 Atomicity and failure behaviour

**Approved pattern (G6-3):** an action and its audit record commit together. If the record cannot be written, the
action fails.

**Recommended:**

1. **State changes.** Every administrative state change writes, in **one transaction**:
   - the change;
   - its platform audit record;
   - where an organization is affected, its tenant-log record, written inside that tenant's context with
     `InTenantTx` (G8-19);
   - the sender ID transition record (DG-10.9).

   Any failure rolls all of them back, and the client receives `500` (or `503` for lock timeouts, as in Group 7).
2. **Refusals.** A permission denial, a missing fresh-MFA window or a missing reason is refused regardless. Its
   audit record is deduplicated per administrator, action and five minutes (G6-14 pattern). If that record cannot
   be written, the refusal still stands and the failure is logged and counted.
3. **Reads of sensitive data.** These are:
   - security events;
   - the platform audit;
   - the sender ID review queue;
   - one organization's API key metadata, limits, quotas and usage.

   They are audited **before** the data is returned, and **fail closed**: if the record cannot be written, the
   read fails. This follows security baseline §3, "admin read access to tenant data is logged".
4. **Admin authentication events** (sign-in success and failure, MFA failure, recovery-code use, enrolment,
   throttling applied, sign-out, session revocation) are platform audit records for known accounts. Events for
   unknown accounts go to `platform_security_events` (DG-5.1).
5. **No asynchronous audit writes**, no buffering and no application-log substitute.

**Consequence:** a database outage stops administration but cannot hide an action. Dispatch is unaffected (§6.2).

#### DG-4.5 External immutable export and the S-8 production condition (G8-24)

**Approved:**

- production admin functionality is not enabled until the export is operational and verified (G8-24);
- an internal hash chain is not claimed to satisfy S-8 (G6-19).

**Recommended, in Group 8 (design support only):**

1. **Export cursor.**
   - `seq` is an identity column, and export reads `seq > last_exported_seq` with a settle delay.
   - Identity values are not gap-free: a rolled-back transaction consumes one, and a transaction can commit after
     one that took a higher value.
   - So the exporter reads only rows older than a **settle delay**: longer than the maximum transaction time, which
     the admin process bounds with statement and transaction timeouts.
   - It records the gaps it saw, and re-checks them once before treating them as rollbacks.
2. **Never deleted.** No deletion and no retention job (S-4 is open), so every row remains exportable.
3. **Coverage.** The tenant audit log (`security_audit_events`) is covered by S-8 too.
   - Exporting it reads across organizations, which needs its own RLS-3 read-only role (DG-6.3, "future
     exporter").
   - It is **not** created in Group 8, because the export destination does not exist.
4. **Production interlock (G8-55, strengthened by G8-77).** A non-empty `ADMIN_AUDIT_EXPORT_VERIFIED_REF` is **never
   sufficient** on its own.
   - **Evidence: a signed verification attestation.** **Recommended (TD-15):** a JSON document containing:
     - the reference ID;
     - the export destination;
     - the covered `seq` ranges of each exported table;
     - the latest export checkpoint;
     - the head of the export's integrity chain;
     - the database-to-export comparison result;
     - the tamper-test result;
     - the verification time;
     - the verifier.

     It is signed with an Ed25519 key (Go standard library, `crypto/ed25519`; no new dependency). The verifier holds
     the private key, and it is **never available** to the deployment environment or to `cmd/admin`. The attestation
     is stored in the write-once export storage.
   - **Independent check in the release process.** Before a production release enables admin functionality, a
     release step **separate from the deployer's own actions**:
     1. fetches the attestation by its reference;
     2. verifies the signature against a **pinned public key**;
     3. checks that it names the current export destination, is younger than an approved maximum age, and that its
        chain head matches the export storage;
     4. stops the release otherwise.
   - **Runtime check (defence in depth).**
     - In production, `cmd/admin` and the bootstrap verify the attestation's signature and age themselves at
       startup, with `ADMIN_AUDIT_EXPORT_ATTESTATION_PUBLIC_KEY`, and refuse to start if either check fails.
     - At first start with a new attestation, `admin.production_enabled` is recorded with the reference and the
       attestation's hash.
   - **Separation of duties.** The protection holds only if the person who deploys cannot sign. The signing key's
     custodian must therefore be someone else, for example the owner or a security reviewer (D-066, D-078).
   - **Explicit production prerequisites (G8-77):**
     - the exporter itself;
     - the **continuous export check**: `cmd/admin` refuses state-changing actions while the latest export checkpoint
       is older than an approved lag.

     The attestation does not replace either.
   - **Open (TD-15, TD-16):**
     - the exact attestation format;
     - the signing tool. A small command in this repository needs no dependency; an external tool such as a
       code-signing CLI would need approval;
     - who holds the key;
     - the maximum age and re-attestation frequency;
     - where the release step runs. No deployment pipeline exists yet (D-145).

**Not in Group 8:**

- the exporter;
- the write-once storage;
- the external anchoring.

These depend on hosting (D-145) and form S-8's own work.

**Decision needed:**

- confirm that the interlock is acceptable for Group 8, with the continuous check added when the exporter is
  built;
- confirm that the tenant audit export is part of the same S-8 work.

#### DG-4.6 What is recorded

**Recommended actions** (closed list, extended in the same PR as each new admin endpoint):

- **Administrator lifecycle:** `admin.bootstrap`, `admin.invite`, `admin.invite_revoke`, `admin.setup_complete`,
  `admin.credential_reset`, `admin.disable`, `admin.enable`, `admin.role_change`, `admin.mfa_reset`,
  `admin.sessions_revoke`.
- **Authentication:** `admin.sign_in`, `admin.sign_out`, `admin.mfa_failure`, `admin.recovery_code_use`,
  `admin.recovery_codes_regenerate`, `admin.password_change`, `admin.throttled` (`enforced`).
- **Organizations:** `tenant.create`, `tenant.activate`, `tenant.suspend`, `tenant.reactivate`.
- **Sender IDs:** `sender_id.approve`, `sender_id.reject`, `sender_id.suspend`, `sender_id.reinstate`,
  `sender_id.revoke` (DG-10).
- **Limits:** `rate_limit.update`, `rate_limit.reset`, `quota.update`.
- **Audited reads:** `security_events.list`, `platform_audit.list`, `sender_id_queue.list`, `tenant_data.read` (with
  the data area in `details`).
- **Production:** `admin.production_enabled`.

**Deduplication.** Reads are recorded once per administrator, action, target organization and filter set per five
minutes, so paging through results does not flood the log. Every state change is recorded individually.

#### DG-4.7 Retention

**Approved:** retention periods are open (S-4).

**Recommended:**

- Retention class **audit**.
- No automatic deletion.
- The table is time-ordered (UUIDv7, `seq`, `occurred_at`) so that a future retention job could expire whole
  ranges. Partitioning is unnecessary at administrative volumes.

#### DG-4 Database and application implications

- **Migration.** One migration: the table, its trigger, grants and indexes; actor types `platform_operator` and
  `bootstrap` (DG-10.8) and the new actions added to the tenant log's CHECK constraints.
- **Contract (portal API, additive).** `AuditActor` gains `platform_operator`; `AuditAction` gains the sender ID
  and tenant actions visible to customers.
- **Code.** `internal/admin` gets an audit writer used inside every service transaction. The tenant log is still
  written through `internal/audit`.

#### DG-4 Acceptance tests

1. **One transaction.** Every admin state change writes its platform record, and where applicable its tenant
   record, in the same transaction. A forced failure of either rolls back the change; this is checked for each
   action type.
2. **Append-only.** `UPDATE`, `DELETE` and `TRUNCATE` are refused for `sms_admin`, `sms_admin_bootstrap` and
   `sms_app`. `sms_app` cannot `SELECT` or `INSERT`. `id`, `seq` and `occurred_at` cannot be supplied.
3. **Attribution.**
   - `admin` rows carry the administrator, their role at the time and the session.
   - The bootstrap row has actor type `bootstrap` and no administrator ID, with declared values marked
     `unverified`.
   - No row claims an administrator who did not act.
4. **Refusals.** A denied action is recorded once per five minutes. A failure to record it does not turn the denial
   into success.
5. **Audited reads.** A failing audit write fails the read.
6. **No leakage.** No secret or code in `details`; the size limit is enforced.
7. **Export cursor.** `seq` increases with insertion order. A test with two concurrent transactions shows the
   settle-delay rule never skips a committed row.
8. **Production interlock (G8-77).**
   - In production, `cmd/admin` and the bootstrap refuse to start when the reference is missing, or when the
     attestation is missing, has an invalid signature, names another export destination, or is older than the
     maximum age.
   - A non-empty reference alone is refused.
   - `admin.production_enabled` is recorded once per attestation.
9. **Catalog test.** The platform tables allowed to reference organizations are exactly the approved list
   (DG-4.2).

**Depends on:**

- Group 6 (append-only pattern, database-assigned identity, deduplication, the tenant log);
- G8-7, G8-15, G8-19, G8-24 and G8-43;
- G8-37 (which actions need fresh MFA).

---

### DG-5 Platform security events (G8-9, G6-1)

#### DG-5.1 Separation from the platform audit

**Recommended:**

- **`platform_security_events`** keeps anonymous signals, events that identify **no authenticated identity**:
  - client sign-ins for unregistered addresses, malformed sign-ins and rate-limited sign-ins (Group 6);
  - new: admin sign-in attempts for **unknown** accounts (`admin.sign_in`) and throttling applied to them
    (`admin.sign_in_throttled`).
- **The platform administration audit** (DG-4) holds everything attributable to a known administrator account.
  That includes failed sign-ins against a real admin account, because they are part of that account's history.
- **Unknown addresses are not stored.** As G6-4 does for clients, the address tried for an unknown admin account is
  not stored, not even hashed. The throttling state (G8-47) keys on a hash, but that table is not an audit record.

#### DG-5.2 Access and role-based visibility

**Approved:**

- `security_events:read` is held by Super Admin and Operations; Finance has no access (G8-12).
- **Source IP addresses are masked by default** for both roles (G8-76).
- Revealing a full address requires a **separate permission**, **fresh MFA**, an **investigation justification** and
  an **audit record** (G8-76).
- Stored values are unchanged.

**Recommended details (open, §10 TD-11 to TD-14):**

| Element | Super Admin | Operations | Finance |
| ------- | :---------: | :--------: | :-----: |
| Time, action, outcome, request ID, user agent, `details` | ✓ | ✓ | — |
| Source IP, **masked** (IPv4 to /24, for example `203.0.113.0/24`; IPv6 to /48) | ✓ | ✓ | — |
| Source IP, **full**, one event at a time, with `security_events:reveal_source_ip` | ✓ | ✓ (recommended; TD-11) | — |

- **Masking is done by the server** in the admin API response. The browser never receives a full address without a
  reveal. The /24 and /48 widths match the aggregation the sign-in limits already use (G6-11), so patterns stay
  visible.
- **Reveal.**
  - `POST /admin/v1/security-events/{id}/source-ip` with a `justification` of 10–500 characters, inside the
    fresh-MFA window. Recovery codes do not open it (G8-31).
  - It returns the full address of **that event only**, with `no-store`. The frontend keeps it only while the view is
    open.
  - Every reveal writes `security_events.reveal_source_ip` to the platform audit, with the event ID, the
    justification and the fresh-MFA flag. It is **never deduplicated**, and it fails closed (G8-54).
  - **Alternative:** a time-boxed reveal for one investigation's filter set. Less friction, but much wider exposure.
- **Reveal permission (TD-11).** `security_events:reveal_source_ip` is a new permission in the fixed role mapping
  (G8-11), so adding it changes the G8-12 matrix and needs owner approval.
  - **Recommended:** Super Admin and Operations. Operations investigates abuse and gives addresses to the edge or
    WAF (S-12) to block.
  - **Alternative:** Super Admin only. Less exposure, but every block then needs a Super Admin.
- **Search (TD-12).** Filters by masked prefix are allowed. An exact-address search would confirm a full address
  without revealing it, so it is allowed only with the reveal permission, fresh MFA and a justification, and is
  audited like a reveal.
- **User agents (TD-13).** G8-76 covers source IPs only. Recommended: show user agents in full, as plain text.
- **Administrators' own source addresses in the platform audit (TD-14).** G8-76 is about security events.
  Recommended: apply the same masking and reveal rule to the platform audit, for consistency.

#### DG-5.3 Sensitive handling

**Recommended:**

- **Reading.** Read-only, with filters by time range (required, at most 31 days per query), action and outcome.
  Newest first, cursor pages of at most 100 rows.
- **No export.** No CSV, no bulk download and no copy-all.
- **Rendering.** Plain text; user agents can be attacker-controlled.
- **Cache.** `Cache-Control: no-store`.
- **Audited.** Every list request writes `security_events.list` with its filters (DG-4.6). It fails closed
  (DG-4.4). Every reveal of a full address is audited individually (DG-5.2, G8-76).
- **Personal data.** Source IPs and user agents are personal data under RA 10173. Access is limited to the two
  roles and audited, and retention stays open (S-4, S-5).

#### DG-5.4 Database implications

**Recommended:**

- `sms_admin` gets `SELECT` on `platform_security_events`, and `INSERT` (non-identity columns) for `admin.*`
  events.
- `sms_app` stays **insert-only**, so G6-1's "not readable by the application" stays true for the client API.
- The `action` CHECK gains `admin.sign_in` and `admin.sign_in_throttled`.
- The existing `occurred_at` index serves the queries.

#### DG-5 Acceptance tests

1. Operations and Super Admin can list; Finance, a client session and an API key get `403` or `401`.
2. `sms_app` still cannot `SELECT` (a catalog and privilege test).
3. A query without a time range, or wider than 31 days, is refused with `400`.
4. Page size is capped.
5. Every list request writes one platform audit record (deduplicated per DG-4.6). A failing audit write fails the
   request.
6. Unknown-account admin sign-ins are recorded without the address tried. Known-account failures go to the platform
   audit, not to security events.
7. User agents containing markup are shown as text (frontend test).
8. **Masking (G8-76).**
   - List responses never contain a full address, for any role.
   - A reveal without `security_events:reveal_source_ip`, without fresh MFA, after a recovery-code sign-in or
     without a valid justification is refused.
   - A successful reveal returns one event's address with `no-store`, and writes one undeduplicated audit record. A
     failing audit write fails the reveal.
   - An exact-address filter follows the same rules.

**Depends on:** Group 6 (the table and G6-1); G8-12; DG-4.

---

### DG-6 Cross-tenant boundaries (RLS-3, G1-9, G8-19)

#### DG-6.1 Principles

**Approved:**

- cross-tenant reads only through a dedicated read-only role with its own credentials and pool, explicit read-only
  policies and an application audit (RLS-3);
- no blanket `BYPASSRLS` (G1-9);
- tenant-specific operations in the tenant's context (G8-19);
- message contents out of scope (G8-10).

**Recommended additional rules:**

1. **Least privilege by grants first.** `sms_admin` has **no** privilege at all on message, message-body, recipient,
   idempotency, dispatch, submission, receipt, status-history, usage-record, portal-user, session or login-directory
   tables. RLS is the second layer, not the only one.
2. **One organization per transaction.** No admin statement reads or writes more than one organization's rows,
   except through the reviewer role below.
3. **No cross-tenant writes** in Group 8. Every write goes through `InTenantTx` for exactly one organization (G8-19).
4. **Every read of organization data is audited** (DG-4.4).

#### DG-6.2 Data access inventory

| Data | Access path | Permission |
| ---- | ----------- | ---------- |
| Organization registry (`tenants`) | Platform-owned. `sms_admin`: `SELECT`, `INSERT (display_name)`, `UPDATE (status, updated_at)` | `tenants:*` |
| One organization's sender IDs, requests and history | `sms_admin` in `InTenantTx` | `sender_ids:*` |
| **Pending sender ID requests across organizations** (queue) | **`sms_admin_review`** (DG-6.3) | `sender_ids:read` |
| Whether a sender ID is held or requested by other organizations (conflict indicator, DG-10.7) | **`sms_admin_review`** | `sender_ids:read` |
| One organization's rate-limit policies, API key metadata (ID, label, prefix, scopes, status, last use) | `sms_admin` in `InTenantTx`. Column grants exclude secret hashes | `rate_limits:*` |
| One organization's quotas and day and month counters | `sms_admin` in `InTenantTx`. No access to individual usage records | `quotas:*` |
| Organization audit log | **Not accessible** in Group 8 | — |
| Messages, bodies, phone numbers, receipts, usage records | **Not accessible** (G8-10) | — |
| Portal users and sessions | **Not accessible** (client user management is excluded, G8-10) | — |

#### DG-6.3 The review queue: dedicated read-only role — **Recommended**

| Option | Assessment |
| ------ | ---------- |
| **A. `sms_admin_review`, an RLS-3 reviewer role (recommended)** | A login role: not a superuser, `NOBYPASSRLS`, owning nothing, with its own credentials and a small pool (for example 2 connections) in `cmd/admin`. `SELECT` only, on named columns: the pending-request columns of the request table, `(tenant_id, sender_id, status)` of the sender ID table, and `(id, display_name, status)` of `tenants`. Permissive `FOR SELECT TO sms_admin_review` policies: requests `USING (status = 'pending')`; sender IDs `USING (true)` on those columns. It can see the queue and conflict facts, and nothing else of any organization |
| B. Scan organization by organization | The admin process reads each organization's pending requests through `InTenantTx`, as the dispatcher iterates the registry. No new role. Cost grows with the number of organizations on every queue view, and ordering across organizations is built in memory. Acceptable at development scale; a poor fit later |
| C. A platform-owned queue table | Copies tenant data (requested sender IDs, purposes) outside RLS. **Rejected** |
| D. A `SECURITY DEFINER` function | **Rejected** (G7-25, `AGENTS.md` §10.7) |

**Consequences of option A:**

1. **RLS catalog guard change — Decision needed.** The guard reports any policy other than the approved tenant
   policy as a violation (`rlsguard.policyDeviations`). Option A needs an **owner-approved allowlist** in the guard
   of the reviewer policies, by table, policy name, role, command (`SELECT`) and expression, so that any other
   additional policy still fails CI. This is a new kind of guard exception and needs explicit approval.
2. **Third pool.** `cmd/admin` holds two pools (`sms_admin`, `sms_admin_review`). The reviewer pool is used only by
   the queue and conflict endpoints, which a code-structure test checks.
3. **Credentials.** Another set of credentials, managed like `sms_admin`'s (S-6). The role guard checks the
   reviewer role at startup.
4. **Personal data in the queue.** Requests can contain a free-text purpose (DG-10.2), so the queue shows customer
   text to Operations. It is limited to 500 characters, rendered as text and audited on read.

**Not created in Group 8:** the future exporter role for the tenant audit log (DG-4.5). It follows the same
pattern when S-8 is built.

#### DG-6.4 Decisions needed

1. Option A, or option B for now.
2. Approval of the guard allowlist (DG-6.3, item 1) if option A is chosen.
3. Confirmation that organization display names may appear in the queue and in the conflict indicator. Both are
   platform registry data, not tenant-owned.

#### DG-6 Acceptance tests

1. **Privileges.** `sms_admin` gets a permission error on every table in the "not accessible" rows. `sms_app` has no
   access to any admin table. `sms_admin_review` can run only its column-limited `SELECT`s; `INSERT`, `UPDATE` and
   `DELETE` all fail.
2. **Tenant context.** An `sms_admin` statement on a tenant table without a tenant context returns nothing or is
   refused. In tenant A's context it never sees tenant B's rows; every admin repository has this test.
3. **Reviewer role.** It sees only `pending` requests, never decided ones, and only the granted columns. It sees
   nothing from any other table.
4. **Guard.** CI fails on any additional policy not in the allowlist, including a broader reviewer policy, and on
   any role with `BYPASSRLS`.
5. **No cross-tenant writes.** Every admin write goes through `InTenantTx` for one organization. A test drives each
   write with a mismatched tenant context and gets zero rows affected.
6. **Audited reads.** Every read of organization data and every queue view writes its audit record.

**Depends on:** Group 1 (roles, `InTenantTx`, guard, role guard); RLS-3; G1-9; G8-19.

---

### DG-10 Sender ID lifecycle (G8-25)

#### DG-10.1 States and transitions

**Recommended:**

```
request:   pending ──approve──▶ approved (creates or reactivates the sender ID)
           pending ──reject───▶ rejected          (reason required, G8-25)
           pending ──withdraw─▶ withdrawn         (by the customer)

sender ID: approved ──suspend──▶ suspended        (reason required)
           suspended ─reinstate▶ approved         (reason required)
           approved | suspended ──revoke──▶ revoked  (reason required; terminal)
```

- Only `approved` sender IDs can be used for new messages.
- Every administrator transition needs fresh MFA (G8-37) and a reason (G8-15).
- A customer's request and withdrawal are recorded with the portal user as actor.

#### DG-10.2 Requests

**Recommended:**

- **Fields:**
  - the sender ID, validated as today: 1–32 characters, no control characters, with
    `TODO(telco-confirm): carrier sender ID format and length rules` recorded in the telco checklist;
  - a **purpose** of 10–500 characters (what it will be used for);
  - an optional customer reference of up to 64 characters.
- **No documents.** No uploads, and no carrier-specific documentary requirements (G8-25).
- **Uniqueness.** At most **one pending request** per organization and sender ID, enforced by a partial unique
  index.
- **When a request is refused.** A request for a sender ID the organization already holds as `approved` or
  `suspended` is refused with `409`.
- **Limit.** At most **10 pending requests per organization**, a configurable initial default, so that requests
  cannot flood the queue.
- **Withdrawal.** The customer can withdraw a pending request.

#### DG-10.3 Q1 — Messages already queued when a sender ID is suspended or revoked

**Approved inputs:**

- messages are never silently lost (`AGENTS.md` §11.7);
- an ambiguous submission is never retried blindly (§11.5);
- the status model is ADR-0021.

**Recommended:**

- **Suspension.** Messages not yet handed to the provider are **held**.
  - The dispatcher checks the sender ID's status when it claims a message, and leaves it queued if the sender ID is
    suspended, as it already does for a suspended organization (`dispatcher.go:152`).
  - On reinstatement they continue.
  - If the suspension outlasts the configured maximum message age, they fail with the existing
    `failed / expired_before_submission` (`MaxMessageAge`), so no contract change is needed.
- **Revocation.** Messages not yet handed to the provider are **finalized as `rejected` with the existing reason
  `policy_violation`**, in a bounded batch transaction per organization when the revocation commits, with status
  history. No contract change is needed.
- **Messages already handed to the provider** (submitting, submitted, uncertain or later) are **unaffected**.
  Submission cannot be recalled, and their receipts are processed normally.
- **Timing.** Revocation and suspension apply to submissions that **start after** the change commits. A submission
  whose attempt was recorded before then proceeds. This is documented and tested.
- **New messages** with a suspended or revoked sender ID are refused at acceptance exactly as an unapproved one is
  today (`ErrSenderIDNotApproved`, no information about the state).

**Alternatives:**

| Option | Trade-off |
| ------ | --------- |
| Dispatch queued messages anyway (the change applies only to new messages) | Simplest, but a sender ID revoked for impersonation keeps sending |
| Fail held messages at suspension too | Customers lose messages over a temporary suspension |
| A new reason code, `sender_id_revoked` | Clearer for clients. An additive change: the public API contract already says "new codes may be added", but clients that validate reasons strictly could still break. **Decision needed** if preferred over `policy_violation` |

**Implications:**

- The dispatcher needs one indexed lookup per claimed message, or one per organization and cycle, cached within
  the cycle.
- The revocation batch writes status history for each message.
- Messaging reliability tests are extended: hold, resume, expiry, revocation finalization, and an attempt recorded
  just before revocation.

#### DG-10.3a Dispatcher race and the submission-authorization boundary (G8-72, G8-73; revised after review against the code)

**The current code** (`internal/messaging/dispatcher.go`, `status.go`, `queries/messaging.sql`) has three
transactions per hand-off:

1. `ClaimDispatchJobs` leases due jobs (`FOR UPDATE SKIP LOCKED`).
2. `startAttempt` locks the message (`LockMessageForDispatch … FOR UPDATE OF m`). If it is `queued`, past
   `MaxMessageAge` it ends `queued → failed / expired_before_submission`. Otherwise it inserts a submission attempt
   and moves it `queued → submitting`. Then it commits.
3. The provider call runs **outside** any transaction. `finishAttempt` then records the outcome and moves the
   message `submitting → submitted | rejected | failed | submit_uncertain`, or `submitting → queued` with
   `RescheduleDispatchJob` for a retryable not-sent outcome.

**The race.** If the sender ID were read without a lock, a revocation could commit after the read and before the
attempt is recorded. The message would then be submitted although the revocation committed first.

**The boundary (G8-73).** The sender ID check is added **inside `startAttempt`**:

```
startAttempt (InTenantTx, one message)                     status change (InTenantTx, sms_admin)
  LockMessageForDispatch … FOR UPDATE OF m                   UPDATE sender_ids SET status = … (row lock)
  if not queued → nothing (as today)                         platform registry + audit rows
  SELECT status FROM sender_ids … FOR SHARE ◀── conflicts ──▶ never locks message rows
    revoked or missing → queued → rejected / policy_violation; CompleteDispatchJob
    suspended → past MaxMessageAge? queued → failed / expired_before_submission; CompleteDispatchJob
                otherwise RescheduleDispatchJob (hold interval, TD-4); no attempt row
    approved  → MaxMessageAge check (as today); StartSubmissionAttempt; queued → submitting
COMMIT  ◀── authorization boundary (per attempt)
provider call; finishAttempt (no sender ID re-check)
```

**Guarantees:**

1. **No submission is authorized after a suspension or revocation commits.** Every later `startAttempt` waits for or
   sees the committed status.
2. **An attempt authorized before the change finishes.** Its provider call and `finishAttempt` proceed unchanged, and
   their outcome is recorded as usual. If the provider accepted it, it is `submitted`, and receipts are processed
   normally.
3. **Retries are new attempts.** After a retryable not-sent outcome (`submitting → queued`), the next `startAttempt`
   checks the sender ID again. A message is never resubmitted under a revoked or suspended sender ID.
4. **Uncertain submissions** (`submit_uncertain`, recovery of abandoned attempts) are unaffected. They are never
   resubmitted (D-095 interim rule).
5. **History.** Status history is written only by the conditional `transition` (one row changed). A message cannot be
   finalized twice, a final state is never left, and the dispatch job is completed in the same transaction.

**Lock order and deadlock freedom:**

- The dispatcher locks message, then sender ID.
- The status-change transaction locks the sender ID row, registry rows and audit rows, and **never** message rows.
- Revocation's finalization runs in **separate transactions after** the change commits:
  - bounded batches of queued messages with that sender ID (TD-5), locked `FOR UPDATE SKIP LOCKED`, so rows a
    dispatcher holds are skipped and that dispatcher rejects them itself at the boundary;
  - each row gets the conditional `queued → rejected` transition, status history and job completion;
  - each batch writes a summary record.
- Neither path takes the two locks in the opposite order, so there is no lock-order inversion.

**Acceptance.** The acceptance check stays an unlocked read (`IsSenderIDApproved` becomes "exists and `approved`").
A message accepted while a revocation commits is caught at the boundary before any hand-off. The contract already
allows an accepted message to end `rejected`.

**Timeouts.** A status change uses a `lock_timeout`. On timeout it returns `503` and changes nothing; the administrator
retries.

**Tests:**

- Deterministic interleavings, synchronized on PostgreSQL lock waits as in Group 6, for both orders of
  "`startAttempt` versus status change".
- A retry after a not-sent outcome, revoked in between.
- An in-flight attempt whose sender ID is revoked before `finishAttempt` (it finishes normally).
- A batch that skips a message held by a dispatcher.
- A crash and restart.
- An invariant check: no attempt row exists whose `started_at` is later than the commit of the revocation.

**Contract and state machine alignment (G8-72):**

| Case | Internal transition | Customer-visible status / reason | Exists today? |
| ---- | ------------------- | -------------------------------- | ------------- |
| Suspended, within age | `queued` stays `queued` (job rescheduled, no attempt) | `accepted` | Yes (no transition) |
| Suspended, past `MaxMessageAge` | `queued → failed` | `failed / expired_before_submission` | Yes |
| Revoked before an attempt starts | **`queued → rejected`** | `rejected / policy_violation` | **New transition**; status, reason and `ck_messages__status_reason` already allow it |
| Attempt already started (`submitting` or later) | unchanged; the outcome is recorded normally | unchanged | Yes |
| Retryable not-sent outcome, then revoked | `submitting → queued`, then `queued → rejected` at the next attempt start | `rejected / policy_violation` | Uses the new transition |

There is no public API contract change and no new reason code. Messaging reliability §4.1 records the rule.

#### DG-10.4 Q2 — Client roles that may submit requests

**Recommended:**

- **New client permissions:**
  - `sender_ids:read`, for Owner, Sender and Viewer: see the organization's sender IDs, their status and requests;
  - `sender_ids:request`, for **Owner only**: submit or withdraw requests.
- **Why Owner only.** A sender ID represents the organization's identity to recipients, and Owners already hold the
  other accountable actions (API keys, audit log).
- **Alternative:** Owner and Sender may request. Fewer hand-offs, more requests to review.
- **Contract.** A portal API contract change, additive.
- **Scope.** This is the one client RBAC extension approved in scope by G8-25 (`AGENTS.md` §1).

#### DG-10.5 Q3 — Review queue

**Recommended:**

- **How it is read.** DG-6 option A (`sms_admin_review`).
- **What it shows.**
  - Pending requests, oldest first, each with organization name, sender ID, purpose, time and the conflict
    indicator (DG-10.7).
  - Opening a request loads that organization's sender ID history through `sms_admin` in its tenant context.
- **Decisions.** Approve and reject run under `sms_admin` in the organization's context (G8-19), with fresh MFA and
  a reason.
- **Concurrent decisions.** A conditional update `WHERE status = 'pending'` means two reviewers cannot both decide.
  The second gets `409`.

#### DG-10.6 Q4, Q5, Q6 — `smsctl`, reinstatement, re-requests

- **Q4, `smsctl`.**
  - **Recommended:** `smsctl sender-id approve` and `smsctl bootstrap` remain **development and test fixtures**.
    `smsctl` already refuses to run outside `development` and `test`.
  - They are changed to write the lifecycle records: an approved request and an `approved` sender ID, with actor
    `system`, `via: smsctl` and the source marked `fixture`. The data model then stays uniform.
  - They are documented as **outside** the authenticated lifecycle of G8-25.
  - **Alternative:** remove them and seed development data through the admin API. That is purer, but heavier for
    local stacks and tests.
- **Q5, reinstatement.** **Recommended: yes.** `suspended → approved`, with fresh MFA and a reason. `revoked` is
  terminal.
- **Q6, re-requests.**
  - **Recommended: yes**, after a rejection or a revocation, as a **new** request, with no cool-down. The pending
    limit applies.
  - The queue shows the earlier rejections and revocations of that sender ID for the organization.
  - **Alternative:** a cool-down after rejection, for example 7 days. Less repeated noise, more customer friction.

#### DG-10.7 Q7 — One sender ID in several organizations — **Decided by the owner (G8-69, G8-78, G8-79)**

**Approved:**

- **One organization per sender ID by default.** Sharing requires documented authorization and carrier or partner
  approval, and the relationship and its authorization are recorded in the audit history. Conflicts are shown to
  authorized reviewers (G8-69).
- **The registry can represent several organizations sharing a sender ID**, but only through an explicit, approved
  and auditable authorization relationship. No uniqueness constraint may prevent approved sharing (G8-79).
- **Normalization is unresolved until carrier rules are confirmed.** The original submitted value is preserved, and
  the proposed canonical comparison is conditional on partner requirements (G8-78).

**Recommended registry (TD-1; platform-owned tables, intent only, no DDL):**

| Table | Holds | Integrity |
| ----- | ----- | --------- |
| `sender_id_keys` | One row per comparison key, the canonical form of a sender ID: `comparison_key`, `comparison_rule_version` | Primary key `(comparison_key)`. Used as the per-sender-ID lock |
| `sender_id_sharing_authorizations` | One row per approved authorization: the `comparison_key`, a reference to the **documented authorization** (a document identifier and description; no upload, G8-25), the **carrier or partner approval reference**, the approving administrator, fresh MFA, reason, times; ended once, never edited otherwise | Append-only apart from a one-time `ended_at`, set by a separate audited action. FK to `sender_id_keys` |
| `sender_id_sharing_members` | The organizations an authorization covers: `(authorization_id, comparison_key, target_tenant_id)` | Unique per authorization and organization. Composite FK to the authorization **with the same `comparison_key`**, so a member can never name another sender ID |
| `sender_id_holders` | Current holders: `comparison_key`, `target_tenant_id`, the **original value** as submitted, status `approved` or `suspended`, and an optional `sharing_member_id` | Unique `(comparison_key, target_tenant_id)`. **Partial unique index on `comparison_key` WHERE `sharing_member_id IS NULL`**: at most **one** holder without an authorization, while **any number** of authorized holders can exist. Composite FK `(sharing_member_id, comparison_key, target_tenant_id)` to `sender_id_sharing_members`, so a holder can use only an authorization that names **that exact organization and sender ID**. A revoked holder's row is removed in the same transaction; history stays in the platform audit and the lifecycle history |

**Rule enforced in the approval transaction.** Approval, reinstatement and sharing changes run as `sms_admin`, with
the organization's tenant context for its tenant-owned rows:

1. Upsert and lock the `sender_id_keys` row (`FOR UPDATE`), which serializes every holder change for that sender ID.
2. If **any other** current holder exists, the new holder **must** reference a member row of an active authorization
   that covers it. Otherwise the approval is refused with `409` (conflict), and the reviewer sees why.
3. If no other holder exists, the new holder needs no authorization. This is the default exclusive case.
4. Insert the holder row, update `sender_ids`, and write the lifecycle history, the platform audit and the
   organization's audit log, all in one transaction.

**Why this does not prevent approved sharing.**

- The only uniqueness on the sender ID is the partial index over holders **without** an authorization.
- Authorized holders are constrained by the membership FK, not by uniqueness, so sharing never collides with the
  index.
- The database still guarantees that two **unauthorized** holders can never coexist, even if the application check
  were wrong.

**Ending a sharing authorization.**

- A separate audited action, with fresh MFA and a reason, ends the authorization.
- In the same transaction, it suspends or revokes the holders that depend on it, as chosen by the administrator.
- A `BEFORE UPDATE` trigger refuses to end an authorization while a holder still references it.

**Remaining open questions (TD-3, TD-17):**

- Who may record a sharing authorization (recommended: Super Admin only).
- Whether the remaining authorized holders keep the sender ID when the original exclusive holder leaves. Recommended:
  yes, while their authorization is active, and no new unauthorized holder while any holder remains.
- What customers are told. Recommended: that the sender ID is "shared under an authorization", without naming the
  other organizations.

**Normalization (G8-78, TD-2).**

- **Original value.** It is kept unchanged in `sender_ids`, in the holder row and in messages, and is the value shown
  and sent.
- **Comparison key.** It comes from one isolated, versioned comparison function (`comparison_rule_version`).
  - The **proposed** rule (trim, then case-fold) is **conditional on partner requirements** and is marked
    `TODO(telco-confirm)`.
  - It may be used in development and tests. **Approving the rule is a production prerequisite.**
  - Changing it later recomputes the keys in a migration, and stops if two existing holders would collide. They are
    reported for review, never merged silently.
- **Look-alike characters.** The current validation allows any non-control character up to 32. Look-alike
  characters (for example Cyrillic letters that resemble Latin ones) are an impersonation risk that the carrier rules
  may settle by restricting the character set. Until then they stay **open**, and reviewers see the original value
  exactly.

**Conflict indicator.** It is shown to authorized reviewers through `sms_admin_review` (G8-59). It lists the other
holders and pending requests with the same comparison key, the organization names (G8-61) and any authorizations.

The table of options as reviewed, kept for the record:

| Option | Assessment |
| ------ | ---------- |
| **A. Allowed, with a mandatory conflict indicator (recommended default)** | The queue shows whether the same sender ID, compared case-insensitively, is approved, suspended or pending for another organization, and which one. The reviewer decides with that knowledge. It supports legitimate cases such as subsidiaries, and keeps the decision human |
| B. Unique platform-wide among approved and suspended sender IDs | Strong protection against impersonation: the first holder blocks all others. Blocks legitimate multi-account brands, and needs a cross-tenant uniqueness check (an index only the reviewer role can read, or a platform-owned registry of sender ID strings) |
| C. Allowed, with no indicator | **Rejected.** The impersonation risk is D-022's main concern |

- **Telco rules.** Whether carriers or regulators require uniqueness is unknown, and is **not assumed** (`AGENTS.md`
  §2 rule 4). It goes to the telco checklist.
- **Revisiting.** Option A can move to B later without losing data.

#### DG-10.8 Q8 — Administrator details visible to customers

**Recommended:** **none.**

- The organization's audit log and the portal show the actor as **"platform operator"**: actor type
  `platform_operator`, no ID.
- Customers see the time, the action and a **customer-facing reason**.
- The administrator's identity, their internal reason and the fresh-MFA flag stay in the platform audit.

**Reasons:**

- Staff privacy.
- Social-engineering resistance: customers cannot target a named reviewer.
- Consistency with the bootstrap and `system` attributions.

**Customer-facing reason:**

- Required for rejection, suspension and revocation; optional for approval and reinstatement.
- 10–500 characters, written by the administrator for the customer.
- Separate from the internal reason, which may be more candid.

**Alternative:** show a reviewer display name. More accountability to customers, but the disadvantages above.

#### DG-10.9 Q9 — Audit of every transition

**Recommended**, in one transaction per transition (DG-4.4):

| Transition | Lifecycle history (tenant-owned, append-only) | Organization audit log (customer-visible) | Platform audit (internal) |
| ---------- | --------------------------------------------- | ----------------------------------------- | ------------------------- |
| Request submitted or withdrawn (customer) | ✓ portal user, time | ✓ `sender_id.request` / `sender_id.request_withdraw`, portal user | — (not an administrator action) |
| Approve, reject, suspend, reinstate, revoke (administrator) | ✓ status before and after, time, customer reason | ✓ `sender_id.approve` / `reject` / `suspend` / `reinstate` / `revoke`, actor `platform_operator`, customer reason | ✓ administrator ID, role, session, fresh MFA, internal and customer reasons, before and after |
| Revocation finalizing queued messages (DG-10.3, DG-10.3a) | — | ✓ a summary event per finalization batch, with the number of messages affected | ✓ the same counts |
| `smsctl` fixture (development and test only) | ✓ source `fixture` | ✓ actor `system`, `via: smsctl` (G6-25) | — |

- **Lifecycle history.** Its own tenant-owned table (RLS forced, approved policy), insert-only for both `sms_app`
  and `sms_admin`, with the Group 6 change-rejecting trigger.
- **Timestamps.** Database-assigned throughout (G6-16), so each transition's time is authoritative (G8-25, item 6).

#### DG-10.10 Database and application implications

- **Migration (in the Group 8 implementation; not created now).**
  - A request table (tenant-owned, RLS forced): pending uniqueness index, purpose and reason columns.
  - `sender_ids` gains `status` (`approved` \| `suspended` \| `revoked`, CHECK), a status time and an optional
    request reference.
  - **Existing rows become `approved`**, with no request (`legacy`).
  - A lifecycle history table.
  - Tenant log CHECK constraints extended.
  - Grants:
    - `sms_app`: `SELECT` on all three, `INSERT` on requests and history;
    - `sms_admin`: `UPDATE (status, status_changed_at)` on `sender_ids` and decision columns on requests, in the
      tenant's context;
    - `sms_admin_review`: the column-limited `SELECT`s of DG-6.3.

  It uses `lock_timeout` (`AGENTS.md` §10.1) and has a rollback plan.
- **Acceptance check.** It becomes "exists and `status = 'approved'`". The refusal keeps the existing problem type,
  without revealing the state.
- **Dispatcher.** Holds messages for suspended sender IDs and finalizes them for revoked ones (DG-10.3).
- **Contracts, all additive:**
  - portal API: sender ID read and request endpoints, the `sender_ids:read` and `sender_ids:request` permissions,
    the new audit actions and the `platform_operator` actor;
  - admin API: queue, decision and lifecycle endpoints;
  - public API: unchanged, unless the `sender_id_revoked` reason is chosen (DG-10.3).
- **Client portal.** A sender ID page (list, status, request form, withdrawal) and the compose page offering only
  approved sender IDs.

#### DG-10 Acceptance tests

1. **State machine.** Every allowed transition works; every other transition is refused. `revoked` is terminal.
   Concurrent decisions on one request: exactly one succeeds.
2. **Requests.**
   - Owner only (a matrix test across the client roles).
   - A duplicate pending request gets `409`.
   - The pending limit is enforced.
   - The purpose length is checked.
   - No upload endpoint exists.
3. **Administrator actions.** Each needs `sender_ids:approve`, fresh MFA and a reason; the customer reason is required
   where DG-10.8 says so. Finance is refused.
4. **Audit.** Each transition writes exactly the records in DG-10.9, in one transaction. A forced failure of any of
   them rolls back the transition. The customer view never contains the administrator's identity or internal
   reason.
5. **Messaging.**
   - Acceptance refuses `pending`, `rejected`, `suspended` and `revoked` sender IDs identically.
   - Suspension holds queued messages, and reinstatement resumes them.
   - Holding past `MaxMessageAge` expires them.
   - Revocation finalizes queued messages as `rejected / policy_violation`, with history.
   - A message whose attempt was recorded before the revocation commits is not altered.
   - No message is lost or submitted twice (crash and restart test).
6. **Queue.** Read only through `sms_admin_review`. It shows only pending requests, and its view is audited. The
   conflict indicator appears for a sender ID held by another organization.
7. **Migration.** Existing approved sender IDs remain usable without interruption. Down and up round-trip in a
   non-production database.
8. **`smsctl` fixtures.** They write lifecycle records marked `fixture` and refuse to run outside `development` and
   `test`.

**Depends on:**

- Group 2 (sender IDs, acceptance check, dispatcher, `MaxMessageAge`, status model);
- Group 3 (portal, client roles);
- Group 6 (tenant log, G6-25);
- G8-12, G8-15, G8-19, G8-25 and G8-37;
- DG-4 and DG-6.

#### DG-10 Decisions needed

1. Queued messages on suspension and revocation (DG-10.3): hold, then reject with `policy_violation`, or a new
   reason code.
2. Requesting roles (DG-10.4): Owner only, or Owner and Sender.
3. `smsctl` (DG-10.6): keep as fixtures writing lifecycle records, or remove.
4. Re-requests (DG-10.6): allowed with no cool-down, or a cool-down.
5. **Several organizations per sender ID (DG-10.7):** A, B or another rule.
6. Customer-visible actor (DG-10.8): "platform operator" with no name, or a reviewer name.
7. The pending-request limit (10) and the purpose length (10–500 characters).

---

### 7.11 Batch 3 — summary of the decisions (approved 2026-11-29)

Every row was approved as recommended (G8-51 to G8-71), except DG-5.2, which the owner corrected afterwards (G8-76),
and DG-10.7, where the owner set the sharing rule G8-69
(one organization by default; sharing only with documented authorization and carrier or partner approval).

| Decision group | Decision needed | Recommended |
| -------------- | --------------- | ----------- |
| DG-4.2 | Column naming for the affected organization | `target_tenant_id` plus a catalog test |
| DG-4.3 | Database-enforced restriction of `sms_admin_bootstrap` to bootstrap rows | Enforce with a trigger check of `actor_type` for that role |
| DG-4.5 | S-8 production interlock now, continuous export check later; tenant audit export inside S-8 | Yes |
| DG-5.2 | Full addresses for Operations, or masked | ~~Full for both roles~~ **Amended by the owner (G8-76):** masked by default; full address only through a separate reveal permission, fresh MFA, a justification and an audit record |
| DG-6.3 | Reviewer role (A) or per-organization scan (B) | A |
| DG-6.3 | RLS catalog guard allowlist for the reviewer policies | Approve, with the exact policies listed |
| DG-6.4 | Organization names in the queue and conflict indicator | Yes |
| DG-10.3 | Queued messages when a sender ID is suspended or revoked | Hold; reject with `policy_violation` |
| DG-10.4 | Requesting roles | Owner only |
| DG-10.6 | `smsctl` approvals; reinstatement; re-requests | Fixtures only; yes; yes, without cool-down |
| DG-10.7 | One sender ID in several organizations | Allowed, with conflict indicator |
| DG-10.8 | Customer-visible administrator details | None ("platform operator") |
| DG-10.2 | Pending limit and purpose length | 10; 10–500 characters |

---

## 8. Batch 4 — frontend (approved)

**DG-9 — frontend architecture and dependencies.** Proposed in full on 2026-12-10 and **approved by the owner the same
day as written** (G8-84, [decision log §25.10](../engineering/decision-log.md#2510-batch-3-closure-batch-4-and-the-implementation-plan-2026-12-10)).

#### DG-9.1 Application

- A new application `frontend/apps/admin-portal` (`@sms/admin-portal`), on the client portal's stack: React,
  TypeScript (strict), Vite and Tailwind CSS v4, with the versions in the workspace catalog (G8-5, ADR-0013).
- It has its own Vite configuration, Content Security Policy (the client portal's, with `connect-src 'self'`) and
  build check (`scripts/verify-build.mjs`).
- In development its dev server runs on port 5174 and forwards `/admin/v1` to `cmd/admin` (G8-20). In production the
  reverse proxy serves it from the admin origin (G8-20, G8-21).

#### DG-9.2 Shared code

The client portal's generic code moves into `packages/ui` (`@sms/ui`), so both applications use one copy. It stays
**one shared package** (ADR-0013), with subpath exports for the parts that are not visual:

| Moves to | From `apps/client-portal/src` |
| -------- | ----------------------------- |
| `@sms/ui` (components) | `components/feedback` (Alert, EmptyState, Skeleton), `components/form/Field`, `components/data/DescriptionList`, `components/actions/CopyButton`, `components/layout` (PageHeader, SkipLink), `components/navigation/ButtonLink` |
| `@sms/ui/router` | `lib/router.tsx` (the History API router of G3-6) |
| `@sms/ui/http` | The application-independent part of `lib/api/client.ts`: `Transport`, `browserTransport`, `ApiError`, problem-details parsing, the CSRF header and `Retry-After` handling |

What stays in each application:

- its **generated types** and its **typed client** (`src/lib/api/`), because the contracts differ
  (`portal-api-v1.yaml`, `admin-api-v1.yaml`);
- its shell (`AppShell`, `BrandMark`), session handling and features.

The move is a refactor: the client portal looks and behaves the same, and its tests pass unchanged apart from import
paths.

#### DG-9.3 A visibly different shell

Administrators must never mistake the admin portal for the client portal.

- **Admin tokens.** `theme.css` gains admin semantic tokens (shell background, accent, focus ring). They apply under
  `data-app="admin"` on the root element. Components use the same semantic names, so nothing is duplicated.
- **Labels.** The header always shows "Platform administration" and the **environment** (development, staging or
  production), from a value the server returns with the session. It is never taken from the build.
- **Separate tab.** The page title starts with "Admin ·".

#### DG-9.4 Pages

The pages follow the approved scope and permission matrix (G8-11 to G8-17, G8-23, G8-25). A control is hidden when
the session lacks its permission. This is a convenience only; the server decides (`AGENTS.md` §12).

| Area | Pages | Decisions |
| ---- | ----- | --------- |
| Sign-in | Sign in, MFA code, first MFA enrolment (QR code and key), recovery codes shown once, setup link | G8-26 to G8-35, G8-41 |
| Account | Change password, regenerate recovery codes, sign out | G8-29, G8-39 |
| Organizations | List, create, details, activate, suspend, reactivate | G8-6 |
| Limits and quotas | Each organization's rate-limit policies and quotas | G8-8 |
| Sender IDs | Review queue, details and history; approve, reject, suspend, reinstate, revoke; sharing authorizations (Super Admin) | G8-25, G8-62 to G8-71, TD-3 |
| Administrators (Super Admin) | List, invite (setup link shown once), disable, re-enable, reset credentials | G8-13, G8-23, G8-41 |
| Platform audit | List and details, masked source addresses, reveal | G8-51 to G8-56, TD-14 |
| Security events | List and details, masked-prefix filters, reveal | G8-57, G8-76, TD-11 to TD-13 |

Two shared dialogs cover every sensitive action:

- the **reason** dialog (G8-15);
- the **fresh MFA** dialog (G8-34, G8-37), opened when the server answers that a fresh MFA code is needed.
  The action is then retried once.

#### DG-9.5 Data, forms and libraries

- **No new library** other than `uqr@0.1.3` (G8-50). There is no router, data-fetching, form or headless primitives
  library: D-140 stays deferred. Each feature uses hooks over the typed client, as in the client portal.
- **The QR code** is drawn as SVG React elements from `uqr`'s module matrix. It never uses `dangerouslySetInnerHTML`
  and needs no CSP change. `uqr` is installed only in the PR that adds enrolment, after the source review recorded
  there, pinned to `0.1.3` in the catalog.
- **Sessions.** Cookies and CSRF follow G8-35 and G8-36. Nothing is written to browser storage. A `401` returns to
  sign-in; a `403` shows the problem details.
- **Sensitive values.** Setup links, recovery codes and TOTP keys are shown once, with a copy button. They are never
  kept after the dialog closes.

#### DG-9.6 Client portal additions

- A **Sender IDs** page lists the organization's sender IDs with their status ("Shared (authorized)" for shared ones,
  TD-17), and lets the roles of G8-65 send a request (1 to 11 characters, closure R7).
- The compose and blast pages offer only approved sender IDs.

#### DG-9.7 Build, CI and tests

- **Scripts.** The workspace scripts run for both applications: `build`, `typecheck` and `test` recursively,
  `check:api` for both contracts, and `dev:admin` for the admin dev server.
- **CI.** The frontend workflow is unchanged apart from these scripts.
- **Tests.**
  - Vitest and Testing Library for every page: loading, empty, error and success states.
  - Hidden controls by permission.
  - The reason and fresh-MFA dialogs.
  - QR rendering without HTML injection.
  - That no sensitive value stays in the DOM after its dialog closes.
- **Browser tests.** No browser end-to-end tool is added; Playwright would be a new dependency.
- **Accessibility.** WCAG 2.2 AA, as for the client portal (`AGENTS.md` §8.9).

## 9. Conflicts and open questions

Each item is marked:

- **Resolved** — settled, with the decision cited;
- **In Batch 3** — the decision groups of §7 address it;
- **Open** — it still needs a decision or outside information.

### 9.1 Sender ID lifecycle (G8-25)

1. **Schema change.** **In Batch 3** (DG-10.10).
   - `sender_ids` holds only approved IDs, and `sms_app` has no `UPDATE` or `DELETE` on it.
   - The lifecycle needs status, requests and history.
   - Existing rows are migrated as `approved`.
2. **Messages already queued, and the acceptance check.** **In Batch 3** (DG-10.3).
   - The proposal changes Group 2 dispatcher behaviour.
   - When the decision is approved, the specialist document [messaging reliability](messaging-reliability.md) must be
     updated in the implementation PR (`AGENTS.md` §1.1 rule 5).
3. **Client RBAC extension.** **In Batch 3** (DG-10.4). This is the one client permission extension G8-25 allows.
4. **Cross-tenant queue.** **In Batch 3** (DG-6.3, DG-10.5).
5. **`smsctl` approvals.** **In Batch 3** (DG-10.6).
6. **Customer-visible actor.** **In Batch 3** (DG-10.8).
7. **Reinstatement, re-requests, several organizations.** **In Batch 3** (DG-10.6, DG-10.7). Fresh MFA for every
   transition is **Resolved** by G8-37.
8. **Vetting criteria and staffing** (D-022, S-7, D-078). **Open.** The tool records decisions and reasons only, and
   no documents are uploaded (G8-25).
9. **Carrier sender ID rules** (format, length, uniqueness). **Open.**
   - `TODO(telco-confirm)` questions are added to the [telco discovery checklist](../integrations/telco-discovery-checklist.md)
     in the implementation PR (`AGENTS.md` §2 rule 4).
   - The current validation, 1–32 characters, is kept until then.

### 9.2 Internal administrator management (G8-13, G8-23)

1. **Invitation delivery without email.** **Resolved**: out-of-band setup links (G8-41).
2. **Lost passwords.** **Resolved**: credential resets (G8-32, G8-41).
3. **Email reuse after an administrator is disabled.** **Open.** Recommended: no reuse. Administrators are never
   deleted, because audit records reference them.
4. **Same email as a client user.** **Resolved**: the populations are separate (G8-11).
5. **Fresh MFA beyond the minimum list.** **Resolved** by G8-37.

### 9.3 Authentication (Batch 2)

1. **Throttling values.** **Resolved** by G8-47. They are initial and unmeasured.
2. **Alert delivery.** **Open.** No alert delivery system exists. Group 8 emits metrics and documents alert
   conditions (security baseline §9.1); delivering alerts is S-13.
3. **Client and admin rules differ.** **Resolved.** The client lockout (G3-3) stays for client users; administrators
   are throttled (G8-38, G8-47). The security baseline states both.
4. **Bootstrap role provisioning.** **Resolved** by G8-48.
   - The implementation changes role provisioning (`internal/database/dbroles/provision.sql`), the role guard, `infra/`
     and CI. These are shared "hot" files (`AGENTS.md` §2 rule 16) and will be declared in the PR.
   - Credential issuance and removal per environment stays **Open** as a production prerequisite.
5. **Declared bootstrap operator details.** **Resolved** by G8-43. They are stored and shown as unverified.
6. **Two Super Admins and the last-Super-Admin rule.** **Resolved** by G8-49: disabling one of two is allowed, and
   production returns to the restricted mode.
7. **TOTP key rotation.** **Open.** The version is stored (G8-27). Supplying older keys and re-encrypting are needed
   before the first rotation.
8. **QR code.** **Resolved** by G8-50: `uqr@0.1.3`, inline SVG, no CSP relaxation, source review and exact pin in the
   implementation PR.

### 9.4 Batch 3 (DG-4, DG-5, DG-6, DG-10)

1. **RLS catalog guard and additional policies.** **Resolved** by G8-60 and G8-74: an exact allowlist for the reviewer
   policies. Any other additional policy still fails CI.
2. **G6-1 and `AGENTS.md` §1 wording.** **Resolved** by G8-57, which amends G6-1. Platform security events stay
   unreadable by the client API and portal, and become readable by Super Admin and Operations in the admin
   application. `AGENTS.md` §1 and the security baseline now say so.
3. **`target_tenant_id`.** **Resolved** by G8-52.
4. **S-8 interlock.** **Resolved** by G8-55 and G8-75. The interlock applies now; the continuous check comes with the
   exporter. Both are needed before production enablement.
5. **Tenant audit export across organizations.** **Open (production prerequisite).** It needs its own RLS-3 exporter
   role and allowlist entry, each with owner approval (G8-74, G8-75).
6. **Conflict view across organizations.** **Resolved** by G8-61 and G8-69. Only authorized reviewers see it, and every
   view is audited.
7. **Reason codes.** **Resolved** by G8-64 and G8-72: `rejected / policy_violation`, with one new internal transition
   and no contract change.
8. **Customer-provided purpose text.** **Open**: its retention class and period (S-4).
9. **Sharing enforcement.** **Open technical decision** (§10, TD-1). G8-69 and G8-79 set the rules; the mechanism is
   recommended in DG-10.7. The earlier wording ("a unique index on the normalized sender ID") could be read as
   blocking all sharing. It is **corrected**: uniqueness applies only to holders without an authorization.

### 9.5 Owner corrections (G8-76 to G8-79) and the code review of G8-72 and G8-73

1. **Source IP visibility.** **Resolved** by G8-76. G8-57's "full source IP for both roles" is superseded. The reveal
   permission is a new matrix entry (TD-11).
2. **Attestation.** **Resolved in principle** by G8-77. The format, key custody and release step are **Open**
   (TD-15, TD-16). No deployment pipeline exists yet (D-145), so the release-process check cannot be implemented in
   Group 8. The `cmd/admin` startup check can.
3. **Normalization.** **Open** by owner decision (G8-78, TD-2). This is a production prerequisite.
4. **Code review of G8-72 and G8-73.** Three refinements, no contradiction:
   - authorization is **per attempt**, so retries re-check;
   - finalization batches run **outside** the status-change transaction, to keep one lock order;
   - a missing sender ID row is treated as revoked.
5. **Existing contradiction, not caused by Group 8.**
   - The public API contract says "Suppression is checked again before hand-off, so an accepted message can still
     end as `rejected` with reason `recipient_opted_out`" (`contracts/openapi/public-api-v1.yaml`, the
     `UnprocessableMessage` response, `recipient-opted-out`).
   - No suppression exists yet (D-024, MVP-14 not implemented), and the implemented state machine has no
     `queued → rejected` transition today.
   - G8-72 adds that transition for `policy_violation` only. The contract's suppression statement stays unimplemented
     until suppression is built.
   - **Resolved by the owner on 2026-11-29 (G8-80, decision log §25.9):** the contract was reworded now, as a
     documentation-only change. It no longer says that suppression is checked before hand-off, states that
     suppression and opt-out enforcement are not implemented, and marks `recipient-opted-out` and
     `recipient_opted_out` as reserved and not currently returned. The enforcement point and resulting behaviour
     stay undecided until suppression is designed (G8-81). The state machine is unchanged.

## 10. Remaining technical decisions and implementation prerequisites

The **approved decisions** are G8-1 to G8-71, in decision log §25.1 and §25.3 to §25.6. The **engineering
specifications** are G8-72 to G8-75, in §25.7. This section lists what remains, **separately from them**.

### 10.1 Technical decisions still needed before or during implementation

> **Update 2026-12-09, approved 2026-12-10:** resolutions of these decisions (all except TD-2, TD-6, TD-9 and TD-10) are in the
> [Batch 3 closure specification](platform-administration-batch3-closure.md), accepted by the owner in architectural
> direction and **approved on 2026-12-10** (G8-82), with the amendments of its §10 (G8-83). M360 is now the upstream aggregator ([decision log §26](../engineering/decision-log.md#26-owner-decisions--m360-upstream-provider-sms-blasts-and-the-m360-compatible-simulator-2026-12-09)).

| # | Decision | Recommended | Blocks |
| - | -------- | ----------- | ------ |
| TD-1 | How G8-69 and G8-79 are enforced | The registry of DG-10.7: a per-sender-ID lock row; a partial unique index only over holders **without** an authorization; authorized holders bound by a composite FK to an authorization member naming that organization and sender ID; written in the approval transaction | Sender ID approval |
| TD-2 | Comparison rule for exclusivity and conflicts | **Unresolved until carrier rules are confirmed (G8-78).** Original value preserved. The proposed rule (trim, then case-fold) is conditional on partner requirements, isolated and versioned; usable in development and tests only until approved. Look-alike characters are open | TD-1 in production |
| TD-3 | Who records a sharing authorization, and which fields are required | Super Admin only, with fresh MFA and a reason; document reference and carrier or partner approval reference both required; no uploads | Sharing |
| TD-4 | Hold interval for messages of a suspended sender ID | Reschedule the job 60 s ahead, without counting an attempt | Dispatcher change |
| TD-5 | Revocation finalization batch size | 1,000 rows per batch, `FOR UPDATE SKIP LOCKED`, the Group 6 and 7 cleanup pattern | Revocation |
| TD-6 | `FOR SHARE` contention on a hot sender ID row at dispatch | Measure under the Group 7 load-test setup. If it is significant, consider alternatives that keep the boundary, such as checking once per batch inside the claim transaction | Before production (S-15 style) |
| TD-7 | Email reuse after an administrator is disabled | Not allowed | Admin management |
| TD-8 | TOTP key rotation (older keys, re-encryption) | Specify before the first rotation | Not Group 8 |
| TD-9 | Carrier sender ID format, case sensitivity, sharing and registration rules | `TODO(telco-confirm)`; questions added to the telco checklist §9 | Production |
| TD-10 | Batch 4 (DG-9): frontend structure, moving client portal code to `packages/ui`, admin shell | **Approved** (G8-84; §8) | Admin portal |
| TD-11 | Which roles hold `security_events:reveal_source_ip` (a G8-12 matrix change) | Super Admin and Operations | DG-5 |
| TD-12 | Exact-address search of security events | Only with the reveal permission, fresh MFA and a justification, audited like a reveal | DG-5 |
| TD-13 | Masking of user agents | Not masked; shown as plain text | DG-5 |
| TD-14 | Masking of administrators' source addresses in the platform audit | The same masking and reveal rule as for security events | DG-4 |
| TD-15 | Attestation format and signing (G8-77) | Ed25519-signed JSON, standard library only; verified by the release step and by `cmd/admin` at startup | Production enablement |
| TD-16 | Key custody, maximum attestation age, re-attestation frequency, where the release step runs | Custodian other than the deployer; values to be set with S-8 | Production enablement |
| TD-17 | When the original exclusive holder leaves a shared sender ID; what customers are told about sharing | Authorized holders keep it while their authorization is active; no new unauthorized holder while any holder remains; customers told "shared under an authorization", not who else holds it | Sharing |

### 10.2 Implementation prerequisites (before Group 8 code)

1. **Batch 4 (DG-9).** Approve the frontend architecture. **Approved** (G8-84; §8).
2. **TD-1, TD-3 to TD-5, TD-7 and TD-11 to TD-14, TD-17.** Decide them, at least TD-1 and TD-17 before the sender
   ID migration. TD-2 stays open: the comparison function is implemented isolated and versioned, with the proposed
   rule usable only outside production. **Approved** (G8-82, G8-83), except TD-2, TD-6 and TD-9, which stay open.
3. **The implementation plan and PR structure.** Agree them: one Draft PR or several, migration order, and the
   shared "hot" files it touches (`contracts/`, migrations, `infra/`, CI, `package.json`). **Approved** (G8-85; §11).
4. **`uqr@0.1.3`.** The source review is recorded in the PR that installs it (G8-50).
5. **Messaging reliability §4.1.** It is approved and must be implemented with the dispatcher change. Its tests
   (PS-8 to PS-11) are added.

### 10.3 Production prerequisites (not Group 8 implementation)

- **External immutable audit export** and everything G8-75 and G8-77 list:
  - storage, the exporter and the tenant-log exporter role;
  - integrity evidence and lag monitoring;
  - the continuous check;
  - a **signed verification attestation**, validated independently by the release process and checked by
    `cmd/admin` at startup, with key custody separate from deployment.
- **An approved sender ID comparison rule** (G8-78, TD-2), once carrier rules are confirmed.
- **Two active, MFA-enrolled Super Admins** (G8-49).
- **Trusted access layer** (G8-21).
- **Break-glass procedure** (G8-44).
- **Bootstrap credentials:** issuance and removal (G8-48).
- **TOTP key** in a secret manager (G8-27, S-6).
- **Production controls:** edge protection (S-12); monitoring and alert delivery (S-13); the penetration test
  (S-10).
- **Retention periods** (S-4), including audit records and purpose text.
- **Measurements:** the `FOR SHARE` contention measurement (TD-6).
- **Carrier rules** (TD-9).
- **Sender ID operations:** vetting criteria and staffing (D-022, S-7, D-078).
- **Launch approvals** (§17) and partner ratification of MVP-01 and MVP-04.

## 11. Implementation plan (approved)

**Approved by the owner on 2026-12-10** (G8-85, [decision log §25.10](../engineering/decision-log.md#2510-batch-3-closure-batch-4-and-the-implementation-plan-2026-12-10)). Group 8 is too large for one review, so it is
built as **five pull requests**. Each is reviewed and merged before the next one starts. All of them stay inside the
approved scope, and production admin functionality stays disabled throughout (G8-24).

| PR | Contents | Shared ("hot") files it changes |
| -- | -------- | ------------------------------- |
| 8.1 Identity and audit foundation | `cmd/admin` and `internal/admin`; the `sms_admin` and `sms_admin_bootstrap` roles (G8-19, G8-48); administrator accounts, passwords, TOTP MFA, recovery codes, setup links, bootstrap and invitations (DG-2, DG-8, TD-7, TD-8); sessions, fresh MFA, CSRF and throttling (DG-3); the admin RBAC matrix with the TD-3, TD-11 and TD-14 additions (DG-1); the platform audit with the S-8 interlock (DG-4, §7 of the closure specification); `contracts/openapi/admin-api-v1.yaml` | Migrations, `contracts/`, `internal/database/dbroles`, role guard, `infra/` (a `cmd/admin` service), CI (the new contract, the RLS guard allowlist when needed) |
| 8.2 Admin portal shell | The shared-code move of DG-9.2; `apps/admin-portal` with sign-in, MFA enrolment (`uqr@0.1.3` installed after its source review), account, administrators (DG-9) | `package.json`, lockfile, workspace catalog, frontend CI |
| 8.3 Organizations, limits and quotas | Tenant creation, activation, suspension and reactivation (G8-6); rate-limit and quota administration with the organization's audit (G8-8, G7-5); their admin pages | `contracts/` (admin API) |
| 8.4 Platform security events | Read access, masking, reveal and masked-prefix filters (DG-5, TD-11 to TD-13); their admin pages; the platform audit page and its reveal (TD-14; added by the owner on 2026-12-11, G8-86) | Migrations, `contracts/` (admin API) |
| 8.5 Sender ID lifecycle (split by the owner on 2026-12-11, G8-88: **8.5a** everything below except sharing authorizations and the G8-H1 gate run, which are **8.5b**) | The migrations of the closure specification §4 (expand, back-fill, validate; contract later); the registry and operations (§1, TD-1, TD-3, TD-17); the dispatcher boundary with the held marker (G8-72, G8-73, TD-4, TD-5, closure R1 to R6); `sms_admin_review` and the review queue (G8-59, G8-60, G8-74); the client portal Sender IDs page (DG-9.6) and the client permission of G8-65; messaging reliability §4.1 and its tests PS-8 to PS-11; the G8-H1 gate run against the simulator | Migrations, `contracts/` (admin and portal APIs), RLS guard allowlist, the dispatcher |

**Why this order.** Every later PR needs administrators, sessions, RBAC and the platform audit (8.1). The admin
portal shell (8.2) comes next, so that each later PR adds its own pages together with its endpoints. The sender ID
lifecycle (8.5) is last: it changes the dispatcher and the message tables, so it lands on top of a working admin
application.

**Each PR:**

- passes the full Go suite with `-race` and integration tests, both lint runs, the frontend checks, the secret scan
  and the local stack check;
- declares its schema, contract and dependency changes;
- updates `AGENTS.md`, the backend README and this document where they become inaccurate.
