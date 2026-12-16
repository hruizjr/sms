# contracts/

**Shared interface contracts** — the agreements between parts of the system that are owned and
versioned independently of any one implementation.

| Planned sub-folder | Contents | Consumers |
| ------------------ | -------- | --------- |
| `openapi/` | OpenAPI 3.x specifications for the portal API and the public developer API | Go server (types and routes generated into `backend/internal/publicapi`, `backend/internal/portalapi` and `backend/internal/adminapi`), generated TypeScript types for the client portal, public API documentation, contract tests |
| `events/`  | Schemas for internal asynchronous events (e.g. *message accepted*, *delivery receipt received*) | Producers and consumers in the data plane |
| `webhooks/`| Schemas of the payloads we send to customer webhooks | Public documentation, contract tests |

Current contents (Phase 3 Group 3; portal API added in Phase 4 Group 3 and extended in Groups 4 and 6; admin API added in Phase 4 Group 8):

| Path | Contents |
| ---- | -------- |
| `openapi/public-api-v1.yaml` | **Draft** public developer API v1: message submission and status (implemented in Phase 4 Group 2, simulator provider only) |
| `openapi/portal-api-v1.yaml` | **Draft** client portal API v1 (`/portal/v1`): session sign-in and sign-out, the organization's messages, single-SMS submission, segment estimate, and (Phase 4 Group 4) owner-only API key management: list, create (with the owner's current password; full key returned once), revoke; (Phase 4 Group 6) the owner-only security audit log (`GET /portal/v1/audit-events`), each key's `last_used_at`, `429` on sign-in for the layered per-source limits, `503 service-busy` on sign-in and key creation, the audit outcome `enforced` for account locks (decision log §23.1), and the audit action `sender_id.approve` with `details.sender_id` (§23.2, additive); (Phase 4 Group 8, pull request 8.3) the audit actions `tenant.create`, `tenant.activate`, `tenant.suspend` and `tenant.reactivate` and the actor `platform_operator`, never identified (additive). (Pull request 8.5a) sender IDs: `GET /portal/v1/sender-id-statuses`, `GET`/`POST /portal/v1/sender-id-requests` and `POST /portal/v1/sender-id-requests/{request_id}/withdrawals`, the permissions `sender_ids:read` and `sender_ids:request`, the audit actions `sender_id.request`, `request_withdraw`, `reject`, `suspend`, `reinstate`, `revoke` and `finalize` with `details.customer_reason` and `details.finalized_messages`, and the target type `sender_id_request` (additive); `GET /portal/v1/sender-ids` lists only sender IDs usable now (a narrowing of what it returns, not of its shape). (Pull request 8.5b) a sender ID's `shared` (required in responses) and `authorized_until`, and the audit actions `sender_id.share` and `sender_id.unshare` (additive). Cookie session plus CSRF token; used only by the platform's own client portal (decision log §20, §21, §23) |
| `openapi/admin-api-v1.yaml` | **Draft** platform administration API v1 (`/admin/v1`; Phase 4 Group 8, pull requests 8.1 to 8.5b; 8.2 added the session's `environment`, additive; 8.3 added organizations, rate limits and quotas, additive; 8.4 added the security events, the source-address reveals and the audit record's `user_agent_truncated`, additive; 8.5a added the sender ID review queue, an organization's sender IDs and the approve, reject, suspend, reinstate and revoke decisions, additive; 8.5b added sender ID sharing authorizations (`/admin/v1/sender-id-sharing-authorizations`: list, record, renew, end, abandon; changes need `sender_ids:authorize_sharing`), the problem type `sharing-conflict`, the platform audit actions `sender_id_sharing.*`, the history events `shared` and `unshared`, and an organization sender ID's `shared` and `authorized_until`, additive): administrator sign-in with a second factor, MFA enrolment, step-up, setup links, one's own sessions, password and recovery codes, administrator management (Super Admin only), the platform administration audit, and the organization registry with its lifecycle, rate-limit policies and quotas. Each operation declares `x-required-permission`, `x-session-stage` and `x-step-up-required`, which the server's access table must match (tested). Cookie session (`__Host-sms_admin_session`) plus CSRF token, on the admin application's own origin; served only by `cmd/admin` (decision log §25) |
| `openapi/README.md` | Semantics of the public API, status reference, problem types, and open owner decisions |
| `tests/` | Contract tests (Node.js built-in test runner, no extra dependencies) |
| `redocly.yaml` | OpenAPI lint rules (`@redocly/cli`, approved in decision log §7.2) |
| `package.json`, `pnpm-lock.yaml`, `.npmrc` | Pinned tooling: Node.js 26.13.1, pnpm 10.34.9, `@redocly/cli` 2.77.0 |

`events/` and `webhooks/` do not exist yet.

Validate locally from this directory (the same commands run in CI, job **OpenAPI contract check**):

```bash
pnpm install --frozen-lockfile
pnpm run check
```

## Rules

- **Contract changes are never silent.** Any change to a file in `contracts/` must be called out in the
  pull request description under "Contract changes", with compatibility impact.
- The **public API is versioned** (e.g. `/v1`). Breaking changes to a released version are prohibited;
  introduce a new version instead.
- Specifications are the source of truth: code is generated from or validated against them, never
  the other way round (ADR-0015, accepted).
- Contracts must not contain telco-specific details invented by an agent. Telco protocol details
  belong in provider adapters and must be backed by official telco documentation.
