# Development Roadmap

| Status | Owner | Last updated |
| ------ | ----- | ------------ |
| Draft — pending owner review | Project owner | 2026-12-09 |

This roadmap sequences the work and defines **acceptance criteria** for each milestone. It deliberately
contains **no dates**: timing depends on telco, regulatory, and business inputs that are not yet known.
Each phase starts only with the owner's explicit approval.

## Overview

```
Phase 1  Engineering foundation ...................... COMPLETE
   │
Phase 2  Discovery closure & solution architecture ◀── telco, regulatory, traffic, business inputs
         (2A preparation package merged; external discovery and 2B ONGOING)
   │
Phase 3  Walking skeleton (tooling, CI, local stack)   COMPLETE (2026-11-26)
   │
Phase 4  Control-plane core: tenants, identity, RBAC, audit
   │
Phase 5  Billing ledger core
   │
Phase 6  Messaging core with simulator provider
   │
Phase 7  Client & admin portal features (MVP)
   │
Phase 8  First real telco integration (telco test environment)  ◀── signed agreement + specs required
   │
Phase 9  Production readiness: security, load, operations
   │
Phase 10 Controlled pilot (limited customers, production)
   │
Phase 11 Scale-out and expansion (more telcos, analytics, broker, features)
```

## Phases

### Phase 1 — Engineering foundation *(complete)*
**Goal:** repository structure, agent instructions, standards, discovery and risk documents.
**Status:** Complete — reviewed and merged by the owner (PR #1).
**Acceptance criteria:**
- [x] Monorepo folders with READMEs exist; no application code.
- [x] `AGENTS.md` and all Phase 1 documents created.
- [x] Owner has reviewed documents and the decisions requiring approval.

### Phase 2 — Discovery closure and solution architecture
**Goal:** replace unknowns with facts and agree the architecture for the MVP.
**Status:** Ongoing. Phase 2A (discovery preparation package) is merged (PR #2). The actual external
discovery (telcos, counsel, customers) and Phase 2B (SRS, domain model, system architecture, threat model) are
**not yet done**. Two acceptance criteria below are met (provisional traffic targets and the simulator-only
decision, 2026-11-26). The MVP scope is owner-approved, **pending partner ratification** (governance rule G1,
[decision log §17](../engineering/decision-log.md#17-owner-decisions--business-decisions-review-phase-2-ex-9-2026-11-26)). **Phase 2 is not complete**.
**Depends on:** owner and external parties (telcos, counsel, prospective customers).
**Work:**
- Collect traffic data (traffic capacity discovery); telco technical answers (checklist); regulatory
  guidance; business decisions (billing basis, credit model, MVP scope, launch customers).
- Write: MVP Software Requirements Specification, domain model, system architecture, threat model,
  RBAC design, data classification and retention schedule (draft).
- Decide ADRs 0001–0021 (accept/reject/amend) — see the review summary in the decision log.
- Decide monetary representation and rounding (ADR-0019, D-092, D-093), the idempotency details (D-094),
  and the uncertain-outcome and receipt policies (D-095–D-099).
**Discovery package:** [Phase 2 discovery guide](../discovery/phase2-discovery-guide.md); progress against the
criteria below is tracked in the [Phase 2 exit checklist](../discovery/phase2-exit-checklist.md).
**Acceptance criteria:**
- [ ] MVP scope approved in writing by the owner. **Owner-approved 2026-11-26, pending partner ratification**
      (product scope needs business-partner approval under governance rule G1; previously ticked as met): all 34 capabilities decided (21 MVP,
      8 Post-MVP, 5 Deferred) with production gates PG-1 to PG-8 ([MVP scope worksheet](../discovery/mvp-scope-worksheet.md#owner-approval-of-the-mvp-scope-2026-11-26);
      [decision log §14](../engineering/decision-log.md#14-owner-decisions--mvp-scope-phase-2-ex-1-2026-11-26)). Launch customers TBD until pilot discovery (EX-1 amended;
      D-061).
- [x] Traffic figures for launch customers recorded with sources, or an explicit decision to proceed with
      provisional targets. **Met 2026-11-26 by owner decision:** provisional platform design targets (TR-1 to
      TR-9, gate PG-10; [traffic evidence worksheet §7](../discovery/traffic-evidence-worksheet.md#7-provisional-design-targets-owner-decision-2026-11-26-ex-2)).
      No traffic evidence has been collected (EX-6 deferred).
- [x] At least one telco's technical specification received, or an explicit decision to proceed
      simulator-only. **Met 2026-11-26 by owner decision:** simulator-only development and testing (S1–S8),
      gate PG-9, telco discovery deferred (EX-7) ([decision log §15](../engineering/decision-log.md#15-owner-decisions--simulator-only-development-phase-2-ex-3-2026-11-26)). No telco
      specification has been received.
- [ ] Regulatory path documented by counsel (even if approvals are pending).
- [ ] Architecture document and threat model approved.

### Phase 3 — Walking skeleton
**Goal:** a minimal end-to-end technical skeleton with no business features.
**Status:** **Complete (2026-11-26).** Authorized by the owner on 2026-11-25; every exit criterion below is met, and
the closure is recorded in [decision log §13](../engineering/decision-log.md#13-phase-3-closure-2026-11-26). It was delivered in eight groups, 0–7 (six
until the owner's renumbering of 2026-11-25, [decision log §9](../engineering/decision-log.md#9-owner-decisions--go-contract-integration-phase-3-group-4-2026-11-25)), each
reviewed and merged before the next starts
([decision log §7](../engineering/decision-log.md#7-owner-decisions--phase-3-walking-skeleton-2026-11-25)). The RLS evaluation, planned as a
separate spike before Phase 4, was approved by the owner as Group 7 on 2026-11-26
([decision log §12](../engineering/decision-log.md#12-owner-decisions--rls-evaluation-spike-phase-3-group-7-2026-11-26)).
**Implementation status:** all eight groups (0–7) are merged. Group 7 (RLS evaluation spike) was the last, in PR #11.

| Group | Scope | State |
| ----- | ----- | ----- |
| 0 | Record owner decisions (documentation only) | Merged (PR #3) |
| 1 | Go API skeleton, with basic CI | Merged (PR #4) |
| 2 | PostgreSQL, migrations, local database | Merged (PR #5) |
| 3 | API contract (OpenAPI) | Merged (PR #7) |
| 4 | Go API contract integration: Go types and Chi routes generated from the contract (oapi-codegen), reproducible generation and CI checks; no endpoint mounted | Merged (PR #8) |
| 5 | Frontend foundation (Group 4 before the renumbering): pnpm workspace, client portal shell (one page), shared UI package with tokens, Button and Card, lint, type check, tests, build, Linux and Windows CI ([decision log §10](../engineering/decision-log.md#10-owner-decisions--frontend-foundation-phase-3-group-5-2026-11-25); the Windows frontend CI job was removed on 2026-11-27, owner decision, and frontend CI now runs on Linux only) | Merged (PR #9) |
| 6 | Local development stack and expanded CI (Group 5 before the renumbering): Docker Compose with PostgreSQL, a one-off migration service and the API; client portal development proxy; Local stack check, secret scan and dependency review in CI ([decision log §11](../engineering/decision-log.md#11-owner-decisions--local-development-stack-and-expanded-ci-phase-3-group-6-2026-11-26)) | Merged (PR #10) |
| 7 | PostgreSQL Row-Level Security evaluation spike (ADR-0010, D-141): integration-tagged tests on synthetic, test-only tables against a disposable PostgreSQL 18.7; written [evaluation](../architecture/rls-evaluation.md) with threat model, cross-tenant models, pitfalls and indicative performance; no product code. After review, the owner **accepted ADR-0010** (option B for tenant-owned control-plane tables; data-plane tables deferred) on 2026-11-26 ([decision log §12](../engineering/decision-log.md#12-owner-decisions--rls-evaluation-spike-phase-3-group-7-2026-11-26)) | Merged (PR #11) |

**Depends on:** ADR-0002/0003/0004/0005/0013/0014/0015/0016/0017 — accepted 2026-11-25; owner repository
actions — done (git-workflow §0).
**Work:** `go.mod`, `cmd/api` with health/readiness endpoints, config loading, logging, metrics endpoint;
frontend app(s) with design tokens and app shell; local Docker Compose with PostgreSQL; migration tooling;
CI (format, lint, test, type check, vulnerability and secret scan); OpenAPI skeleton with type generation.
**Acceptance criteria:**
- [x] A new developer/agent can start the local stack with one documented command. After a one-time copy of
      `infra/local/.env.example` to `infra/local/.env`, `docker compose -f infra/local/compose.yaml up -d --build --wait`
      ([`infra/local/README.md`](../../infra/local/README.md) §2). It is verified on Linux by the "Local stack check" CI job,
      and on Windows by the owner's Docker Desktop validation on 2026-11-26.
- [x] CI runs on every PR and blocks merging on failure. All five workflows run on every pull request to `main`, with
      no path filters. Ruleset R1 requires nine status checks; the owner updated it on 2026-11-26
      ([git workflow §0](../engineering/git-workflow.md#0-repository-state)).
- [x] Branch protection configured on `main` (owner-confirmed 2026-11-25). The required CI checks were added on
      2026-11-26 (see the previous item).
- [x] Health endpoint served; frontend shell renders; tokens applied; all tests pass.
      - **Health:** `/healthz` and `/readyz` are checked by the API smoke test in "Go test and build" and by "Local stack
        check".
      - **Shell and tokens:** the render, error-boundary and token-contrast tests and the build check run in "Frontend
        check".
      - **Tests:** all five workflows passed on `main` at the Group 7 merge (`63ab5de`).
- [x] RLS evaluation completed and documented (ADR-0010, D-141), before Phase 4. Done in Group 7
      ([RLS evaluation](../architecture/rls-evaluation.md)); owner decision 2026-11-26: RLS adopted for tenant-owned
      control-plane tables, data-plane tables deferred (RLS-5).

### Phase 4 — Control-plane core
**Goal:** tenants, users, authentication (with admin MFA), RBAC, audit log.
**Depends on:** database role separation (owner decision RLS-4, 2026-11-26), delivered in its own approved group
before or alongside the first tenant-owned table; the API must not use the bootstrap PostgreSQL superuser. Tenant
tables follow the adopted RLS conditions (ADR-0010).
**Group 1 (authorized 2026-11-26, [decision log §18](../engineering/decision-log.md#18-owner-decisions--database-role-separation-and-tenant-registry-phase-4-group-1-2026-11-26)):**
database role separation, the tenant-context helper, the platform-owned tenant registry (repository only, no
endpoints) and the RLS catalog guard. Each later group was approved separately:
- **Groups 2–7 (merged):** messaging backend and simulator (§19), first client portal (§20), portal redesign and API key
  management (§21), portal UI (§22), security audit log and sign-in limits (§23), public API limits, quotas and usage
  metering (§24). Some of their work is also listed under Phases 6 and 9 (simulator, idempotent submission, rate
  limiting, audit log); those checkboxes are not updated here.
- **Group 8 (authorized 2026-11-29, [decision log §25](../engineering/decision-log.md#25-phase-4-group-8--platform-administration-foundation-2026-11-29); design fully approved 2026-12-10; not implemented):**
  platform administration foundation: internal administrators with mandatory MFA, the Super Admin, Operations and Finance
  roles, admin sessions, `admin-portal`, tenant lifecycle, platform administration audit, sender ID and limit/quota
  administration, restricted platform security-event access; added on 2026-11-29: internal administrator management by
  Super Admins (G8-23) and the sender ID request and review lifecycle (G8-25). Design batches 1 (RBAC, deployment; G8-11 to G8-22) and 2
  (MFA, sessions, throttling, bootstrap and invitations; G8-26 to G8-49) approved, and the QR-code library `uqr@0.1.3`
  approved subject to source review (G8-50); batch 3 (platform audit, security events, cross-tenant boundaries, sender
  ID lifecycle and sharing rule; G8-51 to G8-75, corrected by G8-76 to G8-79) approved; on 2026-12-10 the owner approved the Batch 3
  closure ([closure specification](../architecture/platform-administration-batch3-closure.md)) with its review against Groups 9 to 14,
  batch 4 (frontend, DG-9) and the implementation plan (G8-82 to G8-85,
  [decision log §25.10](../engineering/decision-log.md#2510-batch-3-closure-batch-4-and-the-implementation-plan-2026-12-10)): five pull requests,
  8.1 identity and audit, 8.2 admin portal shell, 8.3 organizations, limits and quotas, 8.4 security events, 8.5 sender
  ID lifecycle, each merged before the next ([platform administration design](../architecture/platform-administration-design.md) §11). Production admin functionality
  stays disabled until the external immutable audit export is verified (G8-24). It addresses the admin parts of the
  criteria below (administrators and organizations); client user management by organization Owners is excluded (G8-10),
  so the client-user part of the first criterion stays open after Group 8.

**Proposed groups after the 2026-12-09 owner decisions ([decision log §26](../engineering/decision-log.md#26-owner-decisions--m360-upstream-provider-sms-blasts-and-the-m360-compatible-simulator-2026-12-09); not authorized; the owner orders
them relative to Group 8):**

1. **M360 adapter and M360-compatible simulator — authorized 2026-12-09 as Group 9**
   ([decision log §27](../engineering/decision-log.md#27-phase-4-group-9--m360-adapter-and-m360-compatible-simulator-2026-12-09)):
   the adapter behind the provider interface, the simulator mimicking M360's documented SMS API, the token-protected
   delivery-report endpoint, DLR 8 shown as `delivered`, the 10-segment limit. Sender ID limits (11 characters,
   M360 provisioning) belong to the sender ID lifecycle (Group 8).
2. **SMS blasts — authorized 2026-12-09 as Group 10**
   ([decision log §28](../engineering/decision-log.md#28-phase-4-group-10--sms-blasts-2026-12-09)): blast records,
   recipient-file upload and paste in the portal and `POST /v1/blasts` in the public API (at most 100,000 entries),
   validation and duplicate removal, server-side review and confirmation, the whole-blast quota rule, asynchronous
   creation of one ordinary message per recipient, progress, per-recipient statuses and the CSV report. Opt-out lists
   are a separate group, required before production use of blasts (G10-5).
   **Opt-out lists — authorized 2026-12-10 as Group 11**
   ([decision log §29](../engineering/decision-log.md#29-phase-4-group-11--opt-out-lists-2026-12-10)): organization and
   platform lists (MVP-14), checked at acceptance and before each hand-off, skipped in blasts, changes audited.
3. **Status callbacks (webhooks)** to API clients: signed, retried, deduplicated (`AGENTS.md` §12).
4. **Prepaid credits — authorized 2026-12-10 as Group 13**
   ([decision log §31](../engineering/decision-log.md#31-phase-4-group-13--prepaid-credits-2026-12-10); OP): one versioned
   rate per organization per segment, a PHP balance and append-only ledger in units of ₱0.0001 (owner's ADR-0019
   option B), reservation at acceptance, charge at provider acceptance, release if not sent, whole refusal with `402`,
   `smsctl billing` administration, the owners' Billing page and cost estimates (MVP-20 to MVP-22). Refunds, invoices,
   postpaid accounts and the admin Finance pages are later work.
5. **Fair sending and capacity — authorized 2026-12-10 as Group 14**
   ([decision log §32](../engineering/decision-log.md#32-phase-4-group-14--fair-sending-and-capacity-2026-12-10)): one
   throughput limit in hand-offs per second shared by every dispatcher (`DISPATCH_MAX_RATE`, required with M360 and
   taken from the M360 agreement), max-min fair sharing between organizations with single messages before blast
   messages (G14-3, PR), several dispatchers, the load tool `cmd/smsload` and load tests at 1.5 million SMS per day
   (375 messages/s design peak, 750 messages/s stress; D-165, PG-10 still applies). **Partitioning and retention of
   the message tables** are a later group, once retention periods are decided.

Later groups need separate approval.
**Acceptance criteria:**
- [ ] Admin can create tenants and users; users can log in; MFA enforced for admins.
- [ ] Permission checks on every endpoint; authorization matrix tests pass.
- [ ] Cross-tenant access tests pass.
- [ ] Security-relevant actions appear in the audit log.

### Phase 5 — Billing ledger core
**Depends on:** business decisions D-080 to D-084, D-092, D-093; ADR-0011 and ADR-0019 accepted.
**Acceptance criteria:**
- [ ] Top-up, reservation, settlement, release, refund, and adjustment entries implemented and audited.
- [ ] Concurrency tests prove no overspending; balance equals ledger sum.
- [ ] Idempotent ledger operations proven by tests.
- [ ] No floating-point types in any monetary path; rounding follows the accepted rules (FI scenarios pass).

### Phase 6 — Messaging core with simulator
**Goal:** accept → reserve → persist → queue → dispatch → simulated DLR → status → settle.
**Acceptance criteria:**
- [ ] Public API submission with idempotency keys per the accepted ADR-0018; segmentation and cost estimate.
- [ ] Outbox scenarios (OB-1 to OB-9), submission scenarios (PS-1 to PS-7), and receipt scenarios
      (DR-1 to DR-10) pass, including duplicate publication and duplicate consumption.
- [ ] Provider interface and simulator adapter; provider contract suite passing.
- [ ] Rate limiting, retry classification, ambiguous-outcome handling, DLR correlation, expiry.
- [ ] Opt-out/suppression enforced before dispatch.
- [ ] Baseline load test results documented (not production targets).
- [ ] No message lost or double-charged across crash/restart tests.

### Phase 7 — Portal features (MVP)
**Acceptance criteria:**
- [ ] MVP client portal features (per approved SRS): single-recipient sending (one manually entered mobile number per
      send operation; no pasted lists, recipient files, or group sends), reports, API keys, balance. Bulk sending and
      campaign sending are deferred to a later release (owner decisions 2026-11-25, MVP-08, MVP-09); saved contacts,
      contact groups, and campaign scheduling are deferred as well (owner decisions 2026-11-26, MVP-11, MVP-12).
- [ ] MVP admin features: tenant management and activation, sender ID approval, credit allocation, pricing, abuse
      controls (velocity limits, alerts, kill switch), audit log, monitoring views. Campaign approval is deferred beyond
      the MVP (owner decision 2026-11-25, MVP-13).
- [ ] E2E tests for critical journeys pass; accessibility checks pass.

### Phase 8 — First real telco integration (test environment)
**Depends on:** signed agreement (or written test access), official technical specification, test
credentials, network connectivity (VPN/IP allowlisting).
**Acceptance criteria:**
- [ ] Adapter passes the provider contract suite against the simulator configured to the telco's documented behaviour.
- [ ] Documented test cases pass in the **telco's test environment**, with evidence recorded.
- [ ] Telco acceptance/certification (if required) completed.

### Phase 9 — Production readiness
**Acceptance criteria:**
- [ ] Load tests meet **verified** targets with margin.
- [ ] Independent penetration test completed; high/critical findings fixed.
- [ ] Backups and restore tested; RPO/RTO met.
- [ ] Monitoring, alerting, runbooks, on-call/operations model in place.
- [ ] Regulatory and privacy prerequisites confirmed by counsel.
- [x] Durable, append-only security audit log for portal authentication and API key lifecycle (owner decision G4-8;
  Phase 4 Group 6, decision log §23).
- [ ] External immutable audit export or externally anchored integrity evidence (S-8, G6-19), and retention periods
  with automated expiry (S-4, PG-4) decided and implemented. Production admin functionality is not enabled before the
  export is operational and verified (G8-24), with the activation conditions of G8-75, validated by the release process
  through a signed, independently verifiable attestation (G8-77).
- [ ] Production administrator access behind a trusted access layer (VPN or identity-aware proxy; G8-21), a
  separately approved break-glass procedure for Super Admin access (G8-44), at least two active Super Admins before
  normal production administration (G8-45, enforced by a restricted mode, G8-49), the bootstrap credentials issued and
  removed per environment (G8-42, G8-48), and the TOTP
  encryption key in a secret manager with a rotation procedure (G8-27, S-6).
- [ ] `TRUSTED_PROXIES` set to the production load balancer's or reverse proxy's actual addresses (the API refuses to
  start in production without it, G6-15), edge rate limiting or a WAF in front of the API, the password-hashing
  limits measured on the production hardware, database-pool contention tested during sign-in floods, the sign-in
  limit defaults reviewed against observed traffic, and per-`/48` request limits and fair hashing admission evaluated
  (S-12, G6-24).
- [ ] Monitoring and alerting of the security controls configured from the metrics and alert conditions of security
  baseline §9.1, and the monitoring not yet implemented there added (S-13, G6-23).
- [ ] Platform administration audit (tenant creation, activation, suspension, reactivation; operator attribution)
  designed and implemented (S-14, G6-25).
- [x] Rate limits of the public API per organization and API key, organization usage quotas and durable usage
  metering (Phase 4 Group 7, decision log §24; development defaults).
- [ ] The public API limit defaults reviewed against measured traffic and telco throughput, per-organization row
  contention measured on the production database, usage-record retention decided, and accepted usage reconciled
  with telco records before production traffic (S-15, PG-3).

### Phase 10 — Controlled pilot
**Acceptance criteria:**
- [ ] Limited set of approved customers live with production traffic caps.
- [ ] Reconciliation with telco records performed and discrepancies explained.
- [ ] Incident and abuse handling exercised.

### Phase 11 — Scale-out and expansion
Additional telcos, broker adoption (ADR-0006), analytics store (ADR-0008), webhooks, two-way messaging,
self-service onboarding, payments — each justified by verified need.

## Critical external dependencies

| Dependency | Blocks |
| ---------- | ------ |
| Telco technical specifications | Phase 8 (and final provider interface) |
| Telco agreements and connectivity | Phase 8–10 |
| Regulatory authorizations | Phase 10 (production) |
| Verified traffic data | Phase 9 targets, infrastructure sizing |
| Business decisions on billing | Phase 5 |
| MVP scope | Phase 4–7 detail |
