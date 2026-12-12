# Decision Log (Architecture Decision Records)

| Status | Owner | Last updated |
| ------ | ----- | ------------ |
| Living document — thirteen ADRs accepted (2026-11-25; ADR-0010 and ADR-0012 (limited scope) on 2026-11-26; ADR-0012 scope extended 2026-12-09); others Proposed | Project owner | 2026-12-11 |

## 1. What an ADR is and why we use them

An **Architecture Decision Record (ADR)** is a short record of one significant decision: what problem we
faced, the options, what we chose, and the consequences. ADRs let future AI agents and humans understand
*why* the system is the way it is, and stop them from re-arguing or silently reversing decisions.

**Authority** ([`AGENTS.md` §1.1](../../AGENTS.md#11-document-authority-and-conflicts)): **Accepted** ADRs
are authoritative for approved architectural decisions. **Proposed** ADRs are the current direction but are
not binding. No ADR grants permissions or widens task scope beyond `AGENTS.md`. If an ADR genuinely
conflicts with another document, stop the affected work, report the conflict, and request owner
resolution.

## 2. Process

1. **Propose:** anyone (agent or owner) adds an ADR using the template below with status `Proposed`.
2. **Review:** the project owner reviews. Questions are added to the ADR's "Missing information".
3. **Decide:** **only the project owner** changes the status to `Accepted` or `Rejected`, recording the
   date. A decision affecting **pricing, product scope or launch** also requires **business-partner approval**,
   recorded with its date before the decision is labelled approved (governance rule G1, [§17.1](#17-owner-decisions--business-decisions-review-phase-2-ex-9-2026-11-26)).
4. **Change:** an accepted ADR is never rewritten. To change it, write a new ADR that *supersedes* it and
   set the old one to `Superseded by ADR-XXXX`.

**Statuses:** `Proposed` · `Accepted` · `Rejected` · `Superseded by ADR-XXXX` · `Deprecated`

**When an ADR is required:** new infrastructure components, new frameworks/major dependencies, changes to
architectural constraints, tenant/billing/ledger model changes, public API conventions, security model
changes, and anything expensive to reverse.

Short ADRs live in this file. If an ADR grows beyond ~1 page, move it to `docs/engineering/adr/NNNN-title.md`
and keep a one-line entry in the index.

## 3. Template

```markdown
### ADR-NNNN: <Decision title>

- **Status:** Proposed
- **Date proposed:** YYYY-MM-DD
- **Date decided:** —
- **Decided by:** —

**Context** — What problem or need prompted this decision? What constraints apply?

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. ... | ... | ... |
| B. ... | ... | ... |

**Recommendation / Decision** — What is recommended (or, once accepted, decided) and why.

**Consequences** — What becomes easier, what becomes harder, follow-up work.

**Operational cost / complexity** — What it costs to run and maintain.

**Missing information** — What we still need to know; what could change this decision.
```

## 4. Index

**On 2026-11-25 the owner accepted ADR-0002, 0003, 0004, 0005, 0013, 0014, 0015, 0016, and 0017.** All other
ADRs remain `Proposed`; the owner's approval is limited to those decisions and the Phase 3 walking skeleton.
**Later on 2026-11-25 (PR #7 review) the owner also accepted ADR-0018, and ADR-0021 with a limited scope**
(see [§8](#8-owner-decisions--public-api-contract-2026-11-25)).
**In Phase 3 Group 4 (2026-11-25) the owner approved Go code generation from the OpenAPI contract under
ADR-0015** (see [§9](#9-owner-decisions--go-contract-integration-phase-3-group-4-2026-11-25)); no ADR status
changed.
**In Phase 3 Group 5 (2026-11-25) the owner approved the frontend foundation under ADR-0013** (see
[§10](#10-owner-decisions--frontend-foundation-phase-3-group-5-2026-11-25)); no ADR status changed.
**In Phase 3 Group 6 (2026-11-26) the owner approved the local development stack and expanded CI** (see
[§11](#11-owner-decisions--local-development-stack-and-expanded-ci-phase-3-group-6-2026-11-26)); no ADR
status changed.
**In Phase 3 Group 7 (2026-11-26) the owner approved the PostgreSQL Row-Level Security evaluation spike**
(see [§12](#12-owner-decisions--rls-evaluation-spike-phase-3-group-7-2026-11-26)). **After reviewing the
evaluation, the owner accepted ADR-0010 on 2026-11-26** (decisions RLS-1 to RLS-5,
[§12.1](#121-owner-decisions-on-rls-adoption-2026-11-26)): option B for tenant-owned **control-plane** tables. The
RLS strategy for high-volume **data-plane** tables remains deferred.
**Phase 3 was closed on 2026-11-26** (see [§13](#13-phase-3-closure-2026-11-26)). No ADR status changed with
the closure.
**On 2026-11-26 the owner approved the MVP scope** (Phase 2 exit criterion EX-1, see
[§14](#14-owner-decisions--mvp-scope-phase-2-ex-1-2026-11-26)). No ADR status changed.
**On 2026-11-26 the owner decided to proceed simulator-only** (Phase 2 exit criterion EX-3, see
[§15](#15-owner-decisions--simulator-only-development-phase-2-ex-3-2026-11-26)) and **accepted ADR-0012 with a
limited scope**: the provisional provider interface, capability declarations, adapter abstraction and simulator.
**On 2026-11-26 the owner approved provisional traffic targets** (Phase 2 exit criterion EX-2, see
[§16](#16-owner-decisions--provisional-traffic-targets-phase-2-ex-2-2026-11-26)). No ADR status changed.
**On 2026-11-26 the owner completed the EX-9 business-decisions review** (see
[§17](#17-owner-decisions--business-decisions-review-phase-2-ex-9-2026-11-26)): governance rules G1–G4, owner proposals pending partner approval, and earlier
product-scope and pricing decisions relabelled as pending partner ratification. No ADR status changed.
**On 2026-11-29 the owner authorized Phase 4 Group 8, the platform administration foundation** (see
[§25](#25-phase-4-group-8--platform-administration-foundation-2026-11-29)); its design decisions are pending owner
approval and no ADR status changed.
**On 2026-12-09 the owner decided to use M360 as the upstream aggregator** and to mimic M360's documented SMS API in
the simulator until M360 approves the service application (see
[§26](#26-owner-decisions--m360-upstream-provider-sms-blasts-and-the-m360-compatible-simulator-2026-12-09)). The
operating-model and product-scope parts are pending business-partner ratification; no ADR status changed.
**On 2026-12-09 the owner authorized Phase 4 Group 9, the M360 adapter and M360-compatible simulator** (see
[§27](#27-phase-4-group-9--m360-adapter-and-m360-compatible-simulator-2026-12-09)), extending ADR-0012's limited scope to that one adapter.
**On 2026-12-09 the owner authorized Phase 4 Group 10, SMS blasts** (see
[§28](#28-phase-4-group-10--sms-blasts-2026-12-09)): portal and API, at most 100,000 entries, whole-blast quota rule,
opt-out lists in a separate group required before production; scope pending partner ratification; no ADR status changed.
**On 2026-12-10 the owner authorized Phase 4 Group 11, opt-out lists** (see
[§29](#29-phase-4-group-11--opt-out-lists-2026-12-10)): the organization's list and the platform-wide list, checked at
acceptance and again before each hand-off to the provider, skipped in blasts; scope pending partner ratification; no ADR
status changed.
**On 2026-12-10 the owner authorized Phase 4 Group 12, status callbacks (webhooks)** (see
[§30](#30-phase-4-group-12--status-callbacks-webhooks-2026-12-10)): callback endpoints per organization managed by owners
in the portal, one signed callback for every change of a message's customer-visible status, retried for 24 hours, with a
delivery log; this settles the webhook part of D-099; scope pending partner ratification; no ADR status changed.

| ADR | Title | Status |
| --- | ----- | ------ |
| 0001 | Record architecture decisions as ADRs | Proposed |
| 0002 | Monorepo layout | **Accepted** (owner, 2026-11-25) |
| 0003 | Modular monolith with multiple executables | **Accepted** (owner, 2026-11-25) |
| 0004 | HTTP router: Chi vs. standard library | **Accepted** (owner, 2026-11-25) |
| 0005 | PostgreSQL as system of record | **Accepted** (owner, 2026-11-25) |
| 0006 | Message broker (Kafka/Redpanda) — defer, with reconsideration criteria | Proposed (revised 2026-11-24) |
| 0007 | Redis — defer, with reconsideration criteria | Proposed (revised 2026-11-24) |
| 0008 | ClickHouse — defer, with reconsideration criteria | Proposed (revised 2026-11-24) |
| 0009 | Logical control/data plane separation | Proposed |
| 0010 | Multi-tenancy: shared schema with `tenant_id`; RLS as evaluated defense-in-depth | **Accepted** (owner, 2026-11-26): option B for tenant-owned control-plane tables; high-volume data-plane tables **deferred** (RLS-5) |
| 0011 | Credit ledger model | Proposed (revised 2026-11-24); option B implemented provisionally by Phase 4 Group 13 ([§31](#31-phase-4-group-13--prepaid-credits-2026-12-10)) |
| 0012 | Provider abstraction, capabilities, and simulator adapter | **Accepted — limited scope** (owner, 2026-11-26): option B limited to the provisional interface, capability declarations, adapter abstraction and simulator; no SMPP library or real adapter; **extended 2026-12-09** to one HTTP adapter for M360, built and tested against the M360-compatible simulator only ([§27](#27-phase-4-group-9--m360-adapter-and-m360-compatible-simulator-2026-12-09)) |
| 0013 | Frontend application structure and component strategy | **Accepted** (owner, 2026-11-25) |
| 0014 | Database access and migration tooling | **Accepted** (owner, 2026-11-25) |
| 0015 | API contracts: OpenAPI-first | **Accepted** (owner, 2026-11-25) |
| 0016 | Structured logging with `log/slog` | **Accepted** (owner, 2026-11-25) |
| 0017 | Git workflow for one owner + multiple AI agents | **Accepted** (owner, 2026-11-25) |
| 0018 | API idempotency contract | **Accepted** (owner, 2026-11-25) |
| 0019 | Monetary representation, scale, and rounding | Proposed; **option B at a scale of ₱0.0001 selected by the owner on 2026-12-10** for Phase 4 Group 13 ([§31](#31-phase-4-group-13--prepaid-credits-2026-12-10), G13-1); final acceptance after the precision is checked against actual rates (F4) |
| 0020 | Internal event delivery: transactional outbox, at-least-once | Proposed (new 2026-11-24) |
| 0021 | Message status model and uncertain outcomes | **Accepted — limited scope** (owner, 2026-11-25): eight customer-visible statuses and initial reason codes only |

## 5. Review summary (2026-11-24)

This table is a **reviewer recommendation to help the owner decide**, as written on 2026-11-24. It does not
change any status; the index above shows current statuses.

| ADR | Sufficiently defined? | Depends on external (telco / regulatory / commercial) info? | Recommendation | Outstanding conditions |
| --- | --------------------- | ----------------------------------------------------------- | -------------- | ---------------------- |
| 0001 | Yes | No | Can be accepted now | — |
| 0002 | Yes | No | Can be accepted now | Go module path confirmed at scaffolding |
| 0003 | Yes | No | Can be accepted now | Final executable list in architecture phase |
| 0004 | Yes | No | Can be accepted now | Verify Chi maintenance status at scaffolding |
| 0005 | Yes | No (hosting affects operations, not the choice) | Can be accepted now | Version and HA/DR targets later |
| 0006 | Yes (as a deferral) | Traffic data for the eventual broker choice | Accept the **deferral and criteria** now; broker choice stays open | Measurements per criteria |
| 0007 | Yes (as a deferral) | No | Accept the deferral now | — |
| 0008 | Yes (as a deferral) | Reporting requirements | Accept the deferral now | — |
| 0009 | Yes | No | Can be accepted now | Availability targets refine physical separation |
| 0010 | Partly — RLS needs evaluation | No | Keep Proposed; decide after the RLS evaluation in Phase 3 | RLS evaluation (pooling, transaction-scoped context, roles, performance) |
| 0011 | Structure yes; flows depend on business rules | **Commercial** (billing basis, credit unit, refunds) | Keep Proposed until D-080–D-084 decided | Phase 2 business decisions; ADR-0019 |
| 0012 | Principle yes; interface shape no | **Telco** specifications | Accept the **principle** (abstraction + simulator + capabilities) now; interface shape after a telco spec | Telco technical documentation |
| 0013 | Options defined; choices open | No | Keep Proposed until owner decides D-091 and D-140 | Owner decisions before Phase 3 |
| 0014 | Direction yes; tool choice open | No | Keep Proposed; accept at Phase 3 start after verifying tool maintenance | Dependency approval |
| 0015 | Yes | No | Can be accepted now | Generator tools at scaffolding |
| 0016 | Yes | No | Can be accepted now | — |
| 0017 | Yes | No | Can be accepted now | Owner actions in git-workflow §0 |
| 0018 | Decision-ready; options listed | Client retry behaviour; volume | Keep Proposed; decide D-094 in Phase 2 | D-094a–e |
| 0019 | Options defined; **no selection** | **Commercial** (actual rates, pricing model) | Keep Proposed (open) | D-081, D-092, D-093 |
| 0020 | Yes | No | Can be accepted now | Dedupe retention set when broker/queue chosen |
| 0021 | States defined; policies open | **Commercial and telco** | Keep Proposed until D-095–D-099 decided | Business decisions; telco receipt behaviour |

---

## 6. Records

### ADR-0001: Record architecture decisions as ADRs

- **Status:** Proposed · **Date proposed:** 2026-11-24

**Context** — Most code will be written by AI agents that have no memory between tasks. Decisions must be
written down to be followed consistently.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. ADRs in the repository | Versioned with code; agents read them | Requires discipline |
| B. Decisions in chat/meetings only | No overhead | Lost; agents cannot see them |
| C. External wiki | Rich editing | Drifts from code; agents may lack access |

**Recommendation** — A.

**Consequences** — Every significant change references an ADR. Slight documentation overhead.

**Operational cost** — Negligible. **Missing information** — None.

---

### ADR-0002: Monorepo layout

- **Status:** **Accepted** (by owner, 2026-11-25) · **Date proposed:** 2026-11-24 (owner has already stated a monorepo preference;
  this ADR records the specific *layout*)

**Owner decision (2026-11-25):** accepted. Layout as in option A. Go module path: `github.com/hruizjr/sms/backend`.

**Context** — Owner requires one repository for frontend, backend, infrastructure, contracts, and docs.

**Options considered (layout)**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Top-level `backend/`, `frontend/`, `contracts/`, `infra/`, `scripts/`, `tests/`, `docs/` | Self-explanatory to non-specialists; clear ownership | Go module lives in a subfolder (minor tooling consideration) |
| B. Go module at repository root with `cmd/`, `internal/`, plus `web/` | Idiomatic for Go-only repos | Mixes Go and non-Go concerns at root; less clear |
| C. Polyglot build system (Bazel, Nx) | Powerful caching, cross-language builds | Significant learning and maintenance cost; unjustified now |

**Recommendation** — A (implemented in Phase 1 as folders and READMEs only).

**Consequences** — Simple, discoverable structure. CI runs Go and frontend pipelines based on changed paths.

**Operational cost** — Low. **Missing information** — None. The Go module path
`github.com/hruizjr/sms/backend` is accepted (owner decision above).

---

### ADR-0003: Modular monolith with multiple executables

- **Status:** **Accepted** (by owner, 2026-11-25) · **Date proposed:** 2026-11-24

**Owner decision (2026-11-25):** accepted. Phase 3 creates only the `cmd/api` and `cmd/migrate` executables; further executables need an approved task.

**Context** — The platform has distinct capabilities (identity, billing, messaging, providers ...) and
eventually high-volume processing. Team: one owner and AI agents. Traffic: unverified.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Single process monolith | Simplest | Control and data plane share fate; hard to scale parts independently |
| B. Modular monolith, one Go module, several executables | Clear boundaries; independent deployment of API vs. dispatcher; simple builds; easy refactoring | Requires discipline to keep module boundaries |
| C. Microservices from the start | Independent scaling and deployment per service | High operational cost; distributed transactions; slower development; premature without traffic data |

**Recommendation** — B. Modules communicate through Go interfaces; each owns its tables. Extract a module
into a service only with evidence (new ADR).

**Consequences** — Fast development, fewer moving parts. Boundaries must be enforced in review (and
possibly by an import-lint rule later).

**Operational cost** — Low to moderate (a few deployables). **Missing information** — None for Phase 3: the
initial executables `cmd/api` and `cmd/migrate` are accepted. Any further executable (e.g. dispatcher,
telco connectors, scheduler) requires separate owner authorization.

---

### ADR-0004: HTTP router — Chi vs. standard library

- **Status:** **Accepted** (by owner, 2026-11-25) · **Date proposed:** 2026-11-24

**Owner decision (2026-11-25):** accepted. Router: Chi (`github.com/go-chi/chi/v5`), with handlers kept as standard `net/http` handlers.

**Context** — Owner prefers Chi, subject to evaluation. Since Go 1.22 the standard library `net/http`
`ServeMux` supports HTTP-method matching and path wildcards, which narrows the gap.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Chi | Route groups and sub-routers; per-group middleware composition; uses standard `http.Handler`, so handlers stay portable; mature and small | One external dependency |
| B. Standard library `ServeMux` only | Zero dependencies | Middleware grouping must be hand-built; more boilerplate for large route trees |
| C. Gin / Echo / Fiber | Batteries included | Non-standard handler signatures (lock-in); Fiber is not `net/http`-based |

**Recommendation** — A (Chi). It fits the owner's preference, keeps handlers as plain `net/http`, and its
middleware grouping is useful for tenant/auth/permission layers. Switching cost back to the standard
library remains low because handlers are standard.

**Consequences** — One small dependency. Handlers MUST use standard `http.Handler`/`http.HandlerFunc`
signatures (no Chi-specific context access outside routing glue).

**Operational cost** — Negligible. **Missing information** — Confirm Chi's current release and maintenance
status at scaffolding time.

---

### ADR-0005: PostgreSQL as system of record

- **Status:** **Accepted** (by owner, 2026-11-25) · **Date proposed:** 2026-11-24

**Owner decision (2026-11-25):** accepted. PostgreSQL **18**, using the latest available 18.x patch release at the time of pinning. PostgreSQL 19 compatibility must be reviewed again before production deployment.

**Context** — Need ACID transactions for money and message state, strong constraints, mature tooling.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. PostgreSQL | ACID; constraints; row-level security; partitioning; excellent Go support; widely known | Very high write volumes need careful design (partitioning, batching), possibly later sharding |
| B. MySQL/MariaDB | Mature, widely hosted | Weaker in some features used here (e.g. RLS) |
| C. NoSQL (e.g. Cassandra/DynamoDB) | Horizontal write scaling | Weak transactions — unsuitable for the ledger; high complexity |

**Recommendation** — A, for all transactional data. Revisit data-plane storage only if verified volume
exceeds what a well-tuned PostgreSQL deployment handles.

**Consequences** — Ledger and tenant isolation can rely on database guarantees.

**Operational cost** — Moderate: backups, replication, upgrades, monitoring (managed service reduces
this). **Missing information** — Hosting decision; HA/DR targets. (Version decided: PostgreSQL 18, exact
latest 18.x patch pinned at implementation; PostgreSQL 19 reviewed before production.)

---

### ADR-0006: Message broker — defer Kafka/Redpanda, with reconsideration criteria

- **Status:** Proposed · **Date proposed:** 2026-11-24 · **Revised:** 2026-11-24 (outbox semantics moved
  to ADR-0020; reconsideration criteria added)

**Context** — The data plane needs durable buffering between acceptance and dispatch, and between receipt
ingestion and processing. Kafka and Redpanda are candidates. Traffic volume is unverified.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Kafka | Industry standard; very high throughput; durable replicated log; large ecosystem | Operationally demanding (clusters, partitions, upgrades, monitoring); significant for a small team |
| B. Redpanda | Kafka-API compatible; single binary; simpler operations | Smaller community; licensing terms must be reviewed; vendor dependence |
| C. PostgreSQL-backed queue (outbox table + workers claiming rows with `FOR UPDATE SKIP LOCKED`) | No new infrastructure; transactional with business data | Lower throughput ceiling than a log broker; table bloat and vacuum must be managed |
| D. Managed cloud queue/stream | No cluster operations | Cloud lock-in; depends on hosting decision |
| E. NATS JetStream / RabbitMQ | Simpler than Kafka for queues | Not in owner's preferences; different semantics |

**Recommendation** — Start with **C** for early messaging milestones, behind an internal publisher/consumer
interface, using the transactional outbox (ADR-0020, needed regardless of broker). Because A and B both
speak the Kafka protocol, client code would work with either if a broker is later adopted.

**Reconsideration criteria (evidence, not arbitrary thresholds).** Reopen this decision when any of the
following is **measured** against **verified** requirements and service-level objectives (SLOs) — the
numeric targets come from the traffic discovery and SLOs once they are set, not from this ADR:
1. Load tests show the PostgreSQL-backed queue cannot sustain the verified peak rate with agreed headroom
   while keeping database utilization within agreed limits.
2. Queue lag (age of the oldest unprocessed item) exceeds the latency objective (e.g. for OTPs) under
   verified load, and tuning (batching, indexing, partitioning, more workers) has been tried.
3. Queue-table churn (bloat, vacuum, lock contention) measurably degrades the transactional workload.
4. Approved requirements need capabilities a log broker provides natively: multiple independent consumer
   groups, long event retention, or replay of history (e.g. for an analytics pipeline).
5. Operational capacity exists to run a broker (staffing, monitoring) or a managed Kafka-compatible service
   is available in the chosen hosting.

**Consequences** — Fewer moving parts early; a migration step later if a broker is adopted (mitigated by the
interface). Load tests must establish the PostgreSQL queue's measured ceiling.

**Operational cost** — C: low. A: high. B: moderate. **Missing information** — Peak rate, retention needs,
number of consumers, hosting model, ops staffing, SLOs.

---

### ADR-0007: Redis — defer, with reconsideration criteria

- **Status:** Proposed · **Date proposed:** 2026-11-24 · **Revised:** 2026-11-24 (criteria added)

**Context** — Redis is proposed for caching and short-lived coordination (e.g. distributed rate limiting).

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Introduce Redis now | Ready when needed | Another system to secure, monitor, and operate; temptation to store authoritative data in it |
| B. Introduce when a concrete, measured need arises | No premature complexity | Must be added later |

**Recommendation** — B.

**Reconsideration criteria** — Reopen when one of these is measured or required:
1. Rate limits must be shared across several dispatcher or API instances (e.g. one telco throughput limit
   shared by multiple processes), and a database-based or single-owner approach has been shown inadequate
   (accuracy, latency, or load).
2. Profiling shows hot, repeated reads causing measurable database load or latency after query and index
   optimization, and an in-process cache is insufficient (e.g. because of multiple instances needing
   consistent invalidation).
3. A specific approved feature needs short-lived shared state with expiry that PostgreSQL serves poorly.

**Constraints if introduced** — Redis MUST NOT be the source of truth for credits, balances, ledger
entries, idempotency records required for correctness (ADR-0018), or message state. Losing Redis data must
never cause financial or message-state errors.

**Operational cost** — Moderate when introduced. **Missing information** — Number of instances; rate-limit
coordination design (architecture question AQ-9).

---

### ADR-0008: ClickHouse — defer, with reconsideration criteria

- **Status:** Proposed · **Date proposed:** 2026-11-24 · **Revised:** 2026-11-24 (criteria added)

**Context** — ClickHouse is strong for large-scale analytical queries. Reporting requirements and volumes
are unknown.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. ClickHouse from the start | Fast analytics at scale | Data pipeline, second store, consistency questions, operational cost |
| B. PostgreSQL with pre-aggregated reporting tables first; a read replica for reporting as an intermediate step | Simple; consistent | May not scale to very large history or ad hoc analysis |

**Recommendation** — B initially.

**Reconsideration criteria** — Reopen when one of these is measured or required:
1. Reporting queries miss their approved latency objectives after aggregation tables, partitioning, and
   indexing have been applied.
2. Reporting load measurably degrades the transactional workload even with a read replica.
3. Approved analytics requirements need ad hoc queries over long histories at a volume PostgreSQL cannot
   serve within objectives (requires D-072 and D-073 answers).

ClickHouse, if adopted, holds **derived** data only; PostgreSQL remains authoritative.

**Operational cost** — A: moderate to high. **Missing information** — Reporting requirements (D-072),
retention (D-073), volumes (D-060).

---

### ADR-0009: Logical control/data plane separation

- **Status:** Proposed · **Date proposed:** 2026-11-24

**Context** — See architecture principle P2.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. No separation | Simple | Shared fate between admin and messaging |
| B. Logical separation (modules) + separate processes from the same codebase | Isolation of load and failure; one codebase | Requires defined interfaces for configuration the data plane needs |
| C. Separate codebases/services and databases | Maximum isolation | High complexity; premature |

**Recommendation** — B. Data plane processes may share the PostgreSQL cluster initially; separating
databases is a later, evidence-based decision.

**Operational cost** — Low to moderate. **Missing information** — Availability targets (D-067).

---

### ADR-0010: Multi-tenancy — shared schema with `tenant_id`; RLS as evaluated defense-in-depth

- **Status:** **Accepted** (by owner, 2026-11-26) — **option B for tenant-owned control-plane tables**; high-volume
  data-plane tables excluded and deferred · **Date proposed:** 2026-11-24 · **Revised:** 2026-11-24 (RLS role and
  evaluation requirements clarified)

**Owner decision (2026-11-26, after the Phase 3 Group 7 evaluation; decisions RLS-1 to RLS-5 in
[§12.1](#121-owner-decisions-on-rls-adoption-2026-11-26)):**

1. **Adopted (RLS-1):** option B, PostgreSQL Row-Level Security as defense-in-depth on **tenant-owned
   control-plane tables**, on top of mandatory application-level tenant filtering. Adoption is conditional on
   all requirements in [evaluation §10](../architecture/rls-evaluation.md#10-conditions-of-adoption-adopted-by-the-owner-rls-1).
2. **Policy (RLS-2):** `tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid`, with equivalent
   `USING` and `WITH CHECK` expressions. The tenant context is set **transaction-locally through one application
   helper**, which rejects missing or invalid tenant IDs before any tenant query runs. Session-level tenant
   settings are never used.
3. **Cross-tenant access (RLS-3):** a dedicated reporting role with its own credentials and connection pool,
   explicit read-only policies, and the minimum necessary table and column privileges. Cross-tenant writes need
   separate approval and narrowly scoped policies. `BYPASSRLS` is reserved for the migration role and a
   separately controlled break-glass role, never for application, reporting or worker connections.
   Cross-tenant administrative operations are audited in the application.
   *Amended 2026-11-26 (owner decision G1-9, [§18](#18-owner-decisions--database-role-separation-and-tenant-registry-phase-4-group-1-2026-11-26)):
   the migration role has `NOBYPASSRLS`; no blanket bypass is granted; cross-tenant data migrations need a
   separately designed, controlled procedure. The rest of this item is unchanged.*
4. **Prerequisite (RLS-4):** database role separation is implemented in a separate, explicitly approved
   development group, before or alongside the first tenant-owned business table. The API must not use the
   bootstrap PostgreSQL superuser.
5. **Deferred (RLS-5):** this decision does **not** extend to high-volume data-plane (message) tables. Their RLS
   strategy is evaluated separately once their design and workload are known (write throughput, partitioning,
   query patterns, representative volume).

The original analysis below is kept as written.

**Context** — Many tenants, strict isolation, potentially large data volume.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Shared tables with `tenant_id`, enforced in application | Simple; scales to many tenants; easy cross-tenant admin reporting | One missed filter leaks data |
| B. A + PostgreSQL Row-Level Security (RLS) as defense-in-depth | Database-level backstop against missed tenant filters | Tenant context must be set safely per transaction; admin and background access must be designed; performance must be measured |
| C. Schema per tenant | Stronger separation | Migrations multiplied by tenants; operational burden grows |
| D. Database per tenant | Strongest isolation | Expensive and complex; only for special contractual cases |

**Recommendation** — A as the baseline for all tenant data, with B **adopted only after evaluation** (Phase 3
spike). D remains an option only if a customer contract requires dedicated infrastructure.

**What RLS is and is not**
- RLS restricts **which rows** a database session can see or change. It is **not a substitute for
  application authorization**: it does not know user roles or permissions, which actions are allowed, or
  business rules. Application-level tenant scoping and permission checks remain mandatory with or without RLS.
- RLS protects only if the database role used by the application is actually subject to it. PostgreSQL
  documentation states that **superusers and roles with `BYPASSRLS` always bypass** row security, and that
  **table owners normally bypass it** unless the table uses `ALTER TABLE ... FORCE ROW LEVEL SECURITY`.
  The application must therefore connect as a non-owner, non-superuser role without `BYPASSRLS`
  (or tables must force RLS).
- With RLS enabled and no applicable policy, PostgreSQL applies **default deny** (no rows visible).

**Evaluation required before adoption**
1. **Transaction-scoped tenant context.** The tenant identifier must be set per transaction (e.g.
   `set_config('app.tenant_id', $1, true)`, where `true` limits it to the current transaction), never as
   a session-level setting that could survive on a pooled connection and leak into another tenant's request.
2. **Connection pooling.** Confirm behaviour with the application pool (pgx) and any external pooler
   (e.g. transaction-mode pooling, where session state is unreliable). Every tenant-scoped query must run
   inside a transaction that sets the context.
3. **Fail closed.** Policies must return no rows when the context is missing (e.g. reading the setting with
   `current_setting('app.tenant_id', true)`, which returns NULL when unset, so comparisons match nothing).
4. **Cross-tenant access.** Admin reporting, reconciliation, and background jobs that legitimately span
   tenants use a separate, minimal, audited path (dedicated role or explicit policies) — never by
   disabling RLS ad hoc.
5. **Performance.** Measure policy overhead on hot queries and high-volume data-plane tables; indexes must
   lead with `tenant_id`.
6. **Tests.** Missing context returns no rows; a pooled connection reused by another tenant cannot see the
   previous tenant's data; the application role cannot bypass RLS.

**Operational cost** — Low to moderate. **Missing information** — RLS evaluation results; dedicated
infrastructure requirements; sub-account/reseller hierarchy (D-064).

**Evaluation (2026-11-26, Phase 3 Group 7):** results and the recommendation are in
[RLS evaluation](../architecture/rls-evaluation.md). The owner accepted this ADR on the same day, with the scope
and conditions above.

---

### ADR-0011: Credit ledger model

- **Status:** Proposed · **Date proposed:** 2026-11-24 · **Revised:** 2026-11-24 (monetary representation
  moved to ADR-0019; rules reference [financial integrity](../architecture/financial-integrity.md)) ·
  **2026-12-10:** option B is implemented provisionally by Phase 4 Group 13
  ([§31](#31-phase-4-group-13--prepaid-credits-2026-12-10)), with the entry types `top_up`, `adjustment`,
  `reservation`, `charge` and `release` only (G13-2); the status is unchanged.

**Context** — Credits must never be double-spent, lost, or silently changed, even with many concurrent
sends, duplicate events, or duplicate receipts.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Single mutable `balance` column | Simple | No history; errors invisible; hard to audit |
| B. Append-only ledger entries + balance row maintained in the same transaction and verifiable against the ledger + reservations | Full audit trail; reconcilable; concurrency-safe with row locks/conditional updates | More design work |
| C. External billing system | Offloads work | Integration complexity; latency in the send path |

**Recommendation** — B, following the rules F1–F8 and the entry types in
[financial integrity](../architecture/financial-integrity.md):
- entry types `top_up`, `reservation`, `reservation_release`, `charge`, `refund`, `reversal`, `adjustment`;
- each entry carries a unique idempotency key so duplicates are impossible;
- corrections are compensating entries, never edits or deletes;
- balance invariants enforced by the database in the same transaction;
- amount representation and scale per **ADR-0019 (open)** — this ADR does not choose one.

**Consequences** — Strong correctness guarantees. The per-account balance row is a contention point for very
high-volume tenants (mitigations such as batched reservations to be evaluated with load tests).

**Operational cost** — Low. **Missing information** — D-080 to D-084 (settlement point, credit unit,
payment model, refunds, pricing structure); ADR-0019.

---

### ADR-0012: Provider abstraction, capabilities, and simulator adapter

- **Status:** **Accepted — limited scope** (by owner, 2026-11-26) — **option B, limited to the provisional

**Extension (owner, 2026-12-09, [§27](#27-phase-4-group-9--m360-adapter-and-m360-compatible-simulator-2026-12-09)):** the accepted scope also covers **one HTTP adapter for M360**, built
from M360's official documentation and tested only against the M360-compatible simulator. It never connects to M360
until the owner separately approves production use (PG-1, PG-9). No SMPP library and no other real adapter.
  provider interface, capability declarations, adapter abstraction and simulator** · **Date proposed:** 2026-11-24
  · **Revised:** 2026-11-24 (provider capabilities and receipt normalization added)

**Owner decision (2026-11-26, Phase 2 EX-3 simulator-only decision; see
[§15](#15-owner-decisions--simulator-only-development-phase-2-ex-3-2026-11-26)):** option B is accepted, **limited
to**:
- a **provisional** provider interface, built against the simulator and expected to change when the first
  official telco specification is received;
- **capability declarations**: core logic consults declared capabilities, never a provider's identity; every
  capability of a real provider cites its official documentation, and unknown capabilities are declared unknown
  and treated conservatively;
- the **adapter abstraction**: one adapter per provider, with normalization and outcome classification inside
  the adapter;
- the **simulator** adapter, with generic synthetic settings only (S2).

This acceptance does **not** cover, and these remain **separate decisions**: the **SMPP client library**
selection (a separate ADR, made with telco specifications in hand); **any real telco adapter**, its
configuration or credentials (gates PG-1, PG-2 and PG-9); the final provider interface; and the
ambiguous-submission policy (D-095). Accepting the ADR authorizes no implementation: simulator and adapter code
need an approved Phase 4 group.

The original analysis below is kept as written.

**Context** — Owner requires Smart and Globe as independent adapters behind a common interface. Providers
will differ in protocol, receipt behaviour, encodings, limits, and extra features.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Telco logic in the dispatcher with branches per telco | Quick start | Tight coupling; every new telco touches core code |
| B. `Provider` interface; one adapter package per telco; simulator adapter; capability description; shared contract test suite | Isolation; testability; new telcos added without core changes | Interface must fit real telco behaviour |
| C. Third-party SMS gateway software in front of telcos | Less protocol code | Another system to operate; fit and licensing unknown |

**Recommendation** — B, with these elements:
- **Capabilities, not telco names.** Each adapter declares its capabilities (for example: receipts
  supported, per-segment or per-message receipts, inbound messages, supported encodings, maximum segments,
  status-query support, provider-side duplicate detection, throughput limits from configuration). Core logic
  consults capabilities and never branches on a provider's identity. Every declared capability must cite
  telco documentation; unknown capabilities are declared as unknown and treated conservatively.
- **Normalization inside adapters.** Adapters map provider responses and receipts to normalized results
  and statuses ([messaging reliability §5.1](../architecture/messaging-reliability.md#51-adapter-boundary));
  raw codes are kept as opaque data for audit and reconciliation.
- **Outcome classification inside adapters.** Each adapter classifies responses as success, retryable,
  permanent, or ambiguous, from documented error codes.
- **Simulator** configurable to emulate capability profiles and failure modes.
- The concrete interface is drafted **after** at least one telco specification is received; the simulator is
  built against a provisional interface first. The SMPP client library is a separate ADR made with specs in hand.

**Operational cost** — Low. **Missing information** — Telco protocols and behaviours (telco checklist).

---

### ADR-0013: Frontend application structure and component strategy

- **Status:** **Accepted** (by owner, 2026-11-25) · **Date proposed:** 2026-11-24 · **Revised:** 2026-11-24 (component strategy
  direction proposed by the owner recorded)

**Owner decision (2026-11-25):** accepted with these choices:
- React, TypeScript (strict), Vite, Tailwind CSS **v4**; pnpm **10** with an exact version pinned.
- One application initially, `client-portal`, plus a shared UI package, `packages/ui`. An `admin-portal`
  application is added later, when admin functionality begins (D-091).
- Router, data-fetching, and form libraries are **deferred to Phase 4** and need separate approval.
- The headless UI library decision (D-140) is **deferred**.

**Context** — The selected stack is React, TypeScript, Vite, and Tailwind CSS. Two audiences (clients, our
admins). The owner wants no unnecessary UI or styling libraries.

**Component strategy (accepted direction; library choice deferred)**
- **Tailwind CSS remains the only styling system.**
- Carefully selected, maintained, accessible **headless** (unstyled) UI primitives **may** be used for
  complex interactive behaviours: dialogs, menus, dropdowns, popovers, comboboxes, and similar. These
  provide keyboard interaction and focus management, which are difficult to build correctly from scratch.
- Simple components (buttons, inputs, cards, badges, tables) are built in-house with Tailwind.
- All components must be keyboard accessible with appropriate focus management (WCAG 2.2 AA target).
- A large, opinionated UI framework (pre-styled component suites) is **not** introduced for convenience.
- **Selection criteria** before choosing any library: maintenance activity and release history;
  documented accessibility behaviour (keyboard, focus, screen readers); licence; compatibility with the
  pinned React version and Tailwind; dependency footprint and bundle size; security history; ability to
  adopt per-component.
- **The library choice (D-140) is deferred by the owner.** No package is added until separately approved.

**Decisions (accepted 2026-11-25)**
| Topic | Decision | Alternatives considered, not selected |
| ----- | -------- | ------------------------------------- |
| Application structure (D-091) | pnpm workspace with **one application initially, `client-portal`**, and a shared **`packages/ui`**; `admin-portal` is added when admin functionality begins | One application serving both clients and admins with role-based routes (admin code would ship to customer browsers); starting with two applications immediately |
| Package manager | **pnpm 10**, exact version pinned | npm |
| Routing | **Deferred to Phase 4**; requires separate owner approval | — (candidates such as React Router or TanStack Router are evaluated then) |
| Server data fetching | **Deferred to Phase 4**; requires separate owner approval; until then the typed API client is used directly | — (candidates such as TanStack Query are evaluated then) |
| Form validation | **Deferred to Phase 4**; requires separate owner approval | — (candidates such as a schema library plus a form library are evaluated then) |
| Headless UI primitives (D-140) | **Deferred** | — (selection criteria above apply when proposed) |

Any deferred library is a dependency requiring owner approval under `AGENTS.md` §2 rule 5 when it is proposed.

**Operational cost** — Low. **Missing information** — None for the Phase 3 scaffold. Later decisions: routing,
data fetching, and forms (Phase 4); D-140 when complex widgets are needed. Implementation-time checks: exact
versions and Node.js 26 LTS compatibility (Group 4).

---

### ADR-0014: Database access and migration tooling

- **Status:** **Accepted** (by owner, 2026-11-25) · **Date proposed:** 2026-11-24 · **Revised:** 2026-11-24 (selection criteria added)

**Owner decision (2026-11-25):** accepted. Data access: `pgx/v5` with `sqlc`. Migration tool: **goose**. During the Phase 3 walking skeleton, migrations contain no business-specific tables.

**Options considered (data access)**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. `pgx` + hand-written SQL | Full control, performance | Boilerplate; manual scanning errors |
| B. `pgx` + `sqlc` (type-safe Go generated from SQL) | Plain SQL reviewed as SQL; compile-time type safety; no ORM magic | Code generation step |
| C. ORM (GORM, ent) | Less SQL | Hidden queries; harder tuning; harder to reason about transactions and locking |

**Migration tool** — **goose** (selected by the owner, 2026-11-25). Alternatives considered, not selected:
`golang-migrate`, `atlas`.

**Selection criteria (used to choose goose; confirmed against the pinned version at implementation)**
- Plain SQL migration files reviewed like code; timestamp-based versions (parallel agents).
- Each migration in a transaction by default, with an explicit opt-out for statements that cannot run in
  a transaction (e.g. `CREATE INDEX CONCURRENTLY`).
- Locking so two deployments cannot run migrations concurrently.
- Programmatic execution from the `migrate` executable; clear status reporting.
- Forward-only production use (down migrations optional, not relied upon).
- Active maintenance and compatible licence.

**Decision** — B for data access (`pgx/v5` + `sqlc`) and goose for migrations. The data access layer must
support transaction-scoped tenant context if RLS is adopted (ADR-0010), and exact monetary types per ADR-0019.

**Operational cost** — Low. **Missing information** — None for the tool choice. Implementation-time checks:
exact versions and current maintenance status of `pgx/v5`, `sqlc`, and goose, and confirmation that the pinned
goose version meets the selection criteria (recorded in the Group 2 PR). ADR-0010 and ADR-0019 remain Proposed.

---

### ADR-0015: API contracts — OpenAPI-first

- **Status:** **Accepted** (by owner, 2026-11-25) · **Date proposed:** 2026-11-24 · **Revised:** 2026-11-24 (idempotency and money
  details delegated to ADR-0018 and ADR-0019)

**Owner decision (2026-11-25):** accepted. OpenAPI specification in `contracts/openapi/` as the source of truth, with TypeScript types generated from it. This does **not** accept ADR-0018 (idempotency) or ADR-0019 (monetary representation), which remain Proposed.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Spec-first: OpenAPI files in `contracts/`, TypeScript types generated, Go validated/generated against spec | Single source of truth; public docs come free; contract tests | Spec authoring discipline |
| B. Code-first: generate spec from Go annotations | Less duplication for backend developers | Spec quality depends on annotations; frontend waits on backend |
| C. gRPC/GraphQL | Strong typing / flexible queries | Not REST; public SMS API consumers expect REST |

**Recommendation** — A. Conventions: `/v1` versioning, `snake_case` JSON, RFC 9457 errors, cursor pagination.
Idempotency keys follow ADR-0018; monetary amounts are transmitted as strings with documented scale per
ADR-0019 (proposed).

**Operational cost** — Low. **Missing information** — TypeScript type generation (`openapi-typescript`) and
specification linting (`@redocly/cli`) are approved (decision log §7). Any Go-side code generation or
request-validation tooling is not chosen and would need owner approval.

---

### ADR-0016: Structured logging with `log/slog`

- **Status:** **Accepted** (by owner, 2026-11-25) · **Date proposed:** 2026-11-24

**Owner decision (2026-11-25):** accepted. Structured logging with the standard library `log/slog`.

**Options** — A. Standard library `log/slog` · B. zap / zerolog.
**Recommendation** — A: structured, part of the standard library (no dependency), adequate performance for
our needs; revisit only if profiling shows logging as a bottleneck.

**Operational cost** — None. **Missing information** — Log aggregation platform (hosting decision).

---

### ADR-0017: Git workflow for one owner + multiple AI agents

- **Status:** **Accepted** (by owner, 2026-11-25) · **Date proposed:** 2026-11-24 · **Revised:** 2026-11-24 (current repository state noted)

**Owner decision (2026-11-25):** accepted. `main` is the default branch and is protected (owner-confirmed): pull requests required, zero required approvals, conversation resolution required, force pushes and deletion blocked. Required CI status checks are added once workflows exist. Phase 3 is delivered as one Draft PR per implementation group, each reviewed and merged by the owner before the next starts.

**Context** — One human reviewer; several agents possibly working in parallel. At the time of proposal
(2026-11-24) the repository had no `main` branch and no branch protection; those owner actions were completed
before acceptance — see [git-workflow.md §0](git-workflow.md#0-repository-state).

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Trunk-based: protected `main`, short-lived task branches, PRs, squash merge | Simple; clean history; owner controls every merge | Owner review is the bottleneck |
| B. GitFlow (develop/release/hotfix branches) | Formal release management | Overhead without benefit at this stage |

**Recommendation** — A, detailed in [git-workflow.md](git-workflow.md).

**Operational cost** — Low. **Missing information** — None.

---

### ADR-0018: API idempotency contract

- **Status:** **Accepted** (by owner, 2026-11-25) · **Date proposed:** 2026-11-24

**Owner decision (2026-11-25, PR #7 review):** accepted, with decisions D-094a–e and these clarifications:
- The key is **required** on message submission; scope is **tenant (account) + operation**; business
  rejections such as insufficient credit are **not recorded**; retention is **seven days**; bulk sending
  is deferred to a later release (D-094e).
- For the same tenant, operation, and key: a **different normalized request body** returns
  `422 idempotency-key-reused`, **whether the original request is still processing or has completed**; an
  **identical body** returns `409 idempotency-request-in-progress` while the original is still processing,
  and a replay of the original `202` response and body with `Idempotent-Replayed: true` once it has completed.
- `X-Request-ID` and other tracing or transport headers are **not** part of the comparison; the comparison
  is based on the normalized request body.
- The replay header name (`Idempotent-Replayed`) remains provisional.

**Context** — Clients retry requests after timeouts. Without idempotency, a retry can create a second
message, a second charge, and a second SMS to a real person.

**Options considered** — key scope per tenant + operation, per API credential + operation, or per tenant
across operations; required vs. optional keys; which outcomes are recorded; retention periods. Full option
tables with advantages and disadvantages are in [API idempotency](../architecture/api-idempotency.md).

**Recommendation** — The contract in [API idempotency](../architecture/api-idempotency.md): `Idempotency-Key`
header (aligned with the IETF Internet-Draft, which is not yet a standard); scope tenant + operation;
request fingerprint; replay of the original response for the same request; `422` for a reused key with a
different request; `409` while the original is in progress; concurrency resolved by a database unique
constraint in the acceptance transaction.

**Consequences** — Prevents duplicate operations **inside our platform**. It does **not** prevent duplicate
submissions to a telco; that is governed by ADR-0021 and
[messaging reliability §4](../architecture/messaging-reliability.md#4-provider-submission-and-ambiguous-outcomes).

**Operational cost** — Low (one table, one constraint, retention cleanup). **Missing information** — Owner
decisions D-094a–e (required vs. optional, scope, recorded outcomes, retention, bulk semantics).

---

### ADR-0019: Monetary representation, scale, and rounding

- **Status:** Proposed · **Date proposed:** 2026-11-24 · **2026-12-10:** the owner selected **option B** (a whole
  number of ₱0.0001, `bigint`) for the provisional implementation of Phase 4 Group 13
  ([§31](#31-phase-4-group-13--prepaid-credits-2026-12-10), G13-1). The status stays Proposed until the precision is
  checked against actual M360 or telco rates and the partner-approved pricing (F4).

**Context** — Ledger amounts and rates must be exact. The customer credit unit, currency, the precision of
actual telco and retail rates, and rounding rules are not yet known. Centavos may not be sufficient for
wholesale rates.

**Options considered** — (A) integer centavos; (B) integer in a finer fixed sub-unit; (C) exact decimal
(`numeric` + a Go decimal type); (D) hybrid: decimal rates, scaled-integer ledger amounts. Trade-offs are
in [financial integrity §3](../architecture/financial-integrity.md#3-representation-options-decision-deferred-to-adr-0019).

**Fixed regardless of option** — no IEEE floating point anywhere in monetary paths; documented currency
and scale per field; one shared rounding function; amounts transmitted in APIs as strings (proposed);
frontend never performs monetary arithmetic.

**Decision** — Deferred until actual telco rates and the commercial pricing model are available (Phase 2).

**Operational cost** — Depends on option. **Missing information** — D-081, D-092, D-093, D-127; telco
checklist §15.

---

### ADR-0020: Internal event delivery — transactional outbox, at-least-once

- **Status:** Proposed · **Date proposed:** 2026-11-24 (split out of ADR-0006 so it can be decided
  independently of broker choice)

**Context** — State changes must reliably produce events (e.g. "message accepted" → dispatch), without
publishing events for rolled-back changes and without losing events for committed ones.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Publish directly to the queue inside request handling (dual write) | Simple | A crash between the database commit and the publish loses the event, or an event is published for a rolled-back change |
| B. Transactional outbox + publisher, at-least-once, idempotent consumers | Atomic with the business change; no loss of committed events; broker-agnostic | Duplicates are possible and every consumer must handle them; publication delay |
| C. Change data capture from the database log | No outbox writes in application code | Additional infrastructure and operational complexity |

**Recommendation** — B, with the guarantees, non-guarantees, publisher and consumer requirements, and
ordering rules in [messaging reliability §2](../architecture/messaging-reliability.md#2-internal-events-and-the-transactional-outbox).
The outbox does **not** provide exactly-once publication.

**Operational cost** — Low. **Missing information** — Dedupe record retention depends on the queue/broker
redelivery window (ADR-0006).

---

### ADR-0021: Message status model and uncertain outcomes

- **Status:** **Accepted — limited scope** (by owner, 2026-11-25) · **Date proposed:** 2026-11-24

**Owner decision (2026-11-25, PR #7 review):** accepted, **limited to** the approved customer-visible status
model: the eight statuses `accepted`, `provider_accepted`, `submission_uncertain`, `delivered`,
`undelivered`, `unknown`, `rejected`, `failed`, and the initial reason-code vocabulary (ten codes,
extensible), as defined in the [public API contract](../../contracts/openapi/README.md#3-status-reference-customer-visible-statuses).
This acceptance does **not** settle, and these remain **separate open decisions**:
- the **billing treatment of `unknown`** and other uncertain messages, and the effect of late receipts after
  a release or refund (D-096);
- **webhook behaviour** (D-099, webhook part);
- the ambiguous-submission policy (D-095), segment roll-up (D-097), and conflicting final receipts (D-098).

**Context** — API acceptance, queueing, provider submission, provider acknowledgment, final receipts, and
customer-visible status are different milestones. Timeouts and missing receipts do not prove
non-delivery.

**Options considered**
| Option | Advantages | Disadvantages |
| ------ | ---------- | ------------- |
| A. Simple sent/failed/delivered model; timeouts and missing receipts treated as failures | Simple for customers | Misreports delivered messages as failed; wrong refunds; invites duplicate resends |
| B. Explicit milestones with uncertain states (`SUBMIT_UNCERTAIN`, `UNKNOWN`), precedence rules, and auditable history | Accurate; reconcilable; late receipts handled | More states to explain to customers |

**Recommendation** — B, as described in [messaging reliability §3–§5](../architecture/messaging-reliability.md#3-message-lifecycle-milestones).
The customer-visible status set is a mapping decided separately (D-099).

**Operational cost** — Low. **Missing information** — D-095 to D-099; telco receipt behaviour (D-104,
D-114–D-116).

---

## 7. Owner decisions — Phase 3 walking skeleton (2026-11-25)

The owner approved the Phase 3 recommendations with the adjustments below. **The approval is limited to these
decisions and the Phase 3 walking skeleton scope.** All other ADRs and later-phase functionality remain
subject to separate owner approval.

### 7.1 Toolchain

| Item | Decision | Note |
| ---- | -------- | ---- |
| Go | **1.27.4** | Pinned exactly; same version locally and in CI. Availability verified before pinning in Group 1; if unavailable, report to the owner — no substitution. |
| Node.js | **26 LTS** | Adopted after verifying compatibility of the approved frontend dependencies. Exact version pinned; same locally and in CI. |
| pnpm | **10**, exact version pinned | Same locally and in CI. |
| PostgreSQL | **18**, latest available 18.x patch | Review PostgreSQL 19 compatibility before production deployment (ADR-0005). |

### 7.2 Dependencies approved for Phase 3

Each dependency is still justified in the pull request that introduces it (`AGENTS.md` §2 rule 5: purpose,
licence, maintenance status, security record), with exact versions pinned at that time.

| Area | Approved |
| ---- | -------- |
| Go libraries | `github.com/go-chi/chi/v5`, `github.com/jackc/pgx/v5`, `github.com/pressly/goose/v3`, `github.com/prometheus/client_golang`. Configuration uses the standard library only. |
| Go tools | `sqlc`, `golangci-lint`, `govulncheck` |
| Frontend | `react`, `react-dom`, `vite`, `@vitejs/plugin-react`, `typescript`, `tailwindcss` with `@tailwindcss/vite` (v4), `vitest`, `@testing-library/react`, `@testing-library/jest-dom`, `jsdom`, `eslint`, `typescript-eslint`, `eslint-plugin-react-hooks`, `prettier`, `openapi-typescript` |
| API contract | `@redocly/cli` (OpenAPI linting and validation). Go code generation from the contract (added 2026-11-25, Group 4): `oapi-codegen` v2.8.2 (tool) and `github.com/oapi-codegen/runtime` v1.9.0 (library), see §9 |
| CI | Official `actions/*`, `golangci-lint-action`, `gitleaks-action`, GitHub dependency review — all **pinned to immutable commit SHAs** |

### 7.3 Engineering conditions

1. Basic automated CI is set up starting in **Group 1**; coverage is expanded in **Group 6** (numbered
   Group 5 before the renumbering in §9).
2. The Prometheus metrics endpoint is **not publicly exposed**.
3. GitHub Actions are pinned to immutable commit SHAs.
4. Database migrations contain **no business-specific tables** during the walking skeleton.
5. No Kafka, Redis, ClickHouse, SMPP, or actual SMS sending.
6. No customer authentication, billing, tenant management, or other business functionality.

### 7.4 Implementation workflow

Six groups, one Draft PR each; the owner reviews and merges each group before the next begins:
Group 0 (record decisions), 1 (Go API skeleton with basic CI), 2 (database), 3 (API contract), 4 (frontend),
5 (local stack, expanded CI, developer documentation). The PostgreSQL Row-Level Security evaluation
(ADR-0010, still Proposed) is a separate spike after the skeleton and before Phase 4.

**Renumbered by the owner on 2026-11-25 (§9, decision D1): seven groups.** Group 4 is now **Go API contract
integration and generated types**; the frontend becomes **Group 5**, and the local stack, expanded CI and
developer documentation become **Group 6**. Earlier records that say "Group 4 (frontend)" or "Group 5"
(for example ADR-0013's implementation-time checks) refer to those groups under their old numbers; they are
kept unchanged as written.

---

## 8. Owner decisions — public API contract (2026-11-25)

Recorded from the owner's review of PR #7 (Phase 3 Group 3, OpenAPI contract). **The approval is limited to
these decisions**; no other ADR status changed.

| Item | Decision |
| ---- | -------- |
| ADR-0018 (API idempotency) | **Accepted**, with D-094a–e and the outcome clarifications recorded in ADR-0018 above |
| ADR-0021 (status model) | **Accepted — limited** to the eight customer-visible statuses and the initial reason-code vocabulary; D-096 billing of uncertain messages and D-099 webhook behaviour remain open |
| Bulk sending (D-094e; MVP-08, MVP-09) | Bulk sending through the public API and through the client portal (uploaded recipient file) is **deferred to a later release**; the MVP supports single-message sending through the portal and the public API |
| Portal recipient scope (MVP-09) | One portal send operation accepts **exactly one recipient**: no pasted recipient lists, recipient-file uploads, contact-group sends, or multi-recipient selection. Separate single-recipient sends remain subject to rate limits and abuse controls |
| Campaign approval (MVP-13; D-025, D-087) | MVP-13 changed from Essential to **Deferrable**: dedicated campaign-level approval workflows are deferred beyond the MVP (no bulk sending or campaign-sending workflow in the MVP). Essential abuse controls stay in the MVP: admin-controlled tenant onboarding and activation, sender ID approval before use, tenant/API-key velocity limits, abuse alerts and an operational kill switch, and audit logging of administrative and security actions. The approval policy is **not** decided: thresholds, first-campaign policies, and turnaround remain open |
| Public API contract details | D-143 (Bearer API key; `messages:send`, `messages:read`), D-144 (1,600-character maximum; segment count deferred to product/provider policy), D-145 (domain stays a placeholder), D-146 (`402` for insufficient credit), D-147 (explicit `sender_id`), recorded in the [discovery register](../requirements/discovery-register.md) |

**Further MVP scope decisions (owner, 2026-11-26, PR #7 review).** No ADR status changed.

| Item | Decision |
| ---- | -------- |
| Contact book and groups (MVP-11) | **Deferrable**: saved contact management and contact groups are deferred from the MVP. The MVP portal takes a manually entered mobile number for each single-recipient message; customers may submit several separate messages; there is no contact-group sending. Saved contacts may be introduced independently in a later release |
| Campaign scheduling (MVP-12) | **Deferrable**: campaign scheduling is deferred alongside campaign approval (MVP-13) and bulk sending (MVP-08, MVP-09). This does not permanently rule out a separate scheduled-single-message feature in a future release |

---

## 9. Owner decisions — Go contract integration (Phase 3 Group 4, 2026-11-25)

Recorded from the owner's approval of the Group 4 proposal (decisions D1–D7). They implement
**ADR-0015 (API contracts — OpenAPI-first)** on the Go side. ADR-0015's text, rationale and status
(**Accepted**) are unchanged. Its note that "any Go-side code generation or request-validation tooling is not
chosen and would need owner approval" is answered for **code generation** by D2–D3 below. **Request
validation stays unchosen** (D6). No other ADR changed.

| # | Topic | Decision |
| - | ----- | -------- |
| D1 | Group numbering | Phase 3 has **seven** groups: Group 4 is Go API contract integration and generated types; the frontend becomes Group 5; local stack, expanded CI and developer documentation become Group 6 (§7.4) |
| D2 | Go code generator | **`oapi-codegen` v2** (`github.com/oapi-codegen/oapi-codegen/v2`), pinned at **v2.8.2**, as a development tool. Generated code uses **`github.com/oapi-codegen/runtime` v1.9.0** at run time. Alternative considered, not selected: `ogen` (its own router instead of Chi, `go-faster/jx` and OpenTelemetry at run time, less documented OpenAPI 3.1 support) |
| D3 | Generated output | Models, Chi server routes with parameter binding, and the strict (typed request/response) server interface, in the package `backend/internal/publicapi`, generated from the unmodified `contracts/openapi/public-api-v1.yaml` |
| D4 | Production routes | `/v1/*` is **not mounted** in the production router during Group 4; existing production responses are unchanged. The generated routes are mounted only in tests until the first endpoint is implemented |
| D5 | Pinning the generator | A **separate tools module**, `backend/tools/go.mod` (Go `tool` directive, checksums in `tools/go.sum`), so the generator's dependencies stay out of the API module and its binaries |
| D6 | Request validation and authentication | **Deferred** to the first endpoint implementation. Generated parameter binding is not full OpenAPI request validation |
| D7 | OpenAPI 3.1 fallback | Verify generation against the real specification first, and stop and report if it falls short |

**Version policy.** Releases younger than seven days were not used, consistent with the npm
`minimum-release-age` in `contracts/.npmrc`. oapi-codegen v2.9.0 (2026-11-21) and runtime v1.9.1
(2026-11-20) were therefore not selected. Runtime v1.9.0 was preferred over v1.8.0 because v1.8.0 also pulls
the Gin, Echo and Iris web frameworks into the module graph.

**Dependencies added** (licences checked in the downloaded sources, 2026-11-25):

| Module | Version | Licence | Where | Why |
| ------ | ------- | ------- | ----- | --- |
| `github.com/oapi-codegen/oapi-codegen/v2` | v2.8.2 | Apache-2.0 | `backend/tools` only (never linked into a binary) | Generator (D2) |
| `github.com/oapi-codegen/runtime` | v1.9.0 | Apache-2.0 | `backend/go.mod` (direct) | Parameter binding and JSON body decoding used by the generated code |
| `github.com/apapsch/go-jsonmerge/v2` | v2.0.0 | MIT | `backend/go.mod` (indirect, via runtime) | — |
| `github.com/google/uuid` | v1.6.0 | BSD-3-Clause | `backend/go.mod` (indirect, via runtime) | — |
| `github.com/getkin/kin-openapi` | **v0.149.0** (security override; owner decision, PR #8 review) | MIT | `backend/tools` only | oapi-codegen v2.8.2 requires v0.142.0, which is affected by GO-2026-6789 (fixed in v0.145.0) and GO-2026-6795 (fixed in v0.148.0); govulncheck reports both as reachable in the generator. Versions before v0.149.0 are also affected by GO-2026-6800 and GO-2026-6785 (both fixed in v0.149.0). All four are crashes or panics on crafted input. v0.149.0 (released 2026-08-28) is the first release fixing all four. The generated output is byte-identical with v0.142.0, v0.148.0 and v0.149.0. This raises a transitive dependency of the approved tool. It does not change the tool, the output, or anything linked into the API |

The tools module's other transitive dependencies (YAML and JSON-path parsers, `golang.org/x/{mod,sync,text,tools}`)
are MIT, Apache-2.0 or BSD-3-Clause licensed, and locked by checksum in `backend/tools/go.sum`.

**Engineering conditions.**

1. Generated code (`backend/internal/publicapi/*.gen.go`) is **never edited by hand**. Every change comes
   from the specification or the generator configuration, through `go generate ./internal/publicapi/...`
   run from `backend/`.
2. CI regenerates the code on Linux and on Windows. It fails when the committed code is stale or
   hand-edited, when generation creates uncommitted files, or when two runs differ.
3. `govulncheck` scans both Go modules: the API module and the tools module.
4. Generated **parameter binding** (type parsing of path, query and header values, a required
   `Idempotency-Key`, JSON decoding) is not **request validation** (patterns, lengths, ranges, enums,
   required body fields, `additionalProperties: false`, null handling, `Content-Type`) and not
   **authentication or authorization**. Both are required before any `/v1` endpoint serves traffic (D6).

---

## 10. Owner decisions — frontend foundation (Phase 3 Group 5, 2026-11-25)

Recorded from the owner's approval of the Group 5 proposal (decisions F1–F8 and additional requirements).
**The approval is limited to these decisions.** No ADR status changed. ADR-0013's text is unchanged, and
these choices implement it. ADR-0013's "implementation-time checks (Group 4)" refer to this group under its
old number (§7.4).

| ID | Topic | Decision |
| -- | ----- | -------- |
| F1 | TypeScript | **6.0.3**. 7.0.2 is not supported by `typescript-eslint` 8.x (peer range below 6.1.0) |
| F2 | Packages beyond §7.2 | Approved: `@types/react`, `@types/react-dom`, `@testing-library/dom`, `@eslint/js`, `prettier-plugin-tailwindcss`. `@types/node` only if demonstrably necessary: **not added**, because type checking works without it (the build check script is plain JavaScript) |
| F3 | OpenAPI frontend types | **Deferred.** No `openapi-typescript`, no `lib/api/`, no generation scripts, no generated public API types. The public `/v1` API uses API keys, which must never be used in a browser; the portal needs a separately approved, session-authenticated portal API contract |
| F4 | Routing | **No router** in Group 5. One view at `/` (ADR-0013) |
| F5 | Workspace | A separate pnpm workspace in `frontend/` with its own lockfile, independent of `contracts/`; Node.js 26.13.1 and pnpm 10.34.9 (§7.1) |
| F6 | CI | `.github/workflows/frontend-ci.yml` with jobs **"Frontend check"** (Linux; intended to become a required status check after integration) and **"Frontend check (Windows)"**. `pnpm audit` fails on **moderate or higher** |
| F7 | Visual placeholder | Neutral placeholder theme, "Client Portal" label, system fonts, light theme only; branding and dark mode are later decisions |
| F8 | Component location | Shared design tokens and primitives in `frontend/packages/ui`; app-specific components in the application |

> **Status update (2026-11-27, owner decision):** the **"Frontend check (Windows)"** job of F6 is removed from
> `.github/workflows/frontend-ci.yml`. The Linux job **"Frontend check"** keeps every check (generated API types,
> formatting, lint, type check, tests, build and build verification, security audit). Windows compatibility of the
> frontend is validated by the owner's local Windows testing. The Windows job was optional, never a required status
> check (§13). Windows support of the application and the Windows jobs of Backend CI and Local Stack CI are unchanged.

**Additional owner requirements.**

1. **Package age policy.** `frontend/pnpm-workspace.yaml` sets `minimumReleaseAge: 10080`, plus
   `minimumReleaseAgeStrict: true` and `minimumReleaseAgeIgnoreMissingTime: false`. Missing publication times
   fail instead of bypassing the policy. `frontend/.npmrc` sets `engine-strict` and `save-exact`.
2. **Navigation.** One page: header, skip link and main content. No empty navigation menu or menu button;
   navigation is added when more real pages exist.
3. **Frontend security.** No API calls, authentication, login placeholders, credentials, local or session
   storage, or other browser persistence. Accidental browser network calls are prevented until a separately
   approved, session-authenticated portal API contract exists.
4. **Design and accessibility.**
   - Semantic colour tokens only; Tailwind's default palette disabled.
   - WCAG AA contrast tested: 4.5:1 for text, 3:1 for focus indicators and other non-text elements.
   - Visible keyboard focus, keyboard-operable controls, accessible labels, correct landmarks.
   - The error boundary tested with a rendering failure, and its scope documented without claiming it
     catches asynchronous or event-handler errors.
   - Responsive layout checked at 360, 768 and 1280 px.
5. **Scope.** No admin portal, routing, data-fetching, form or headless UI libraries, Playwright or E2E
   infrastructure, backend changes, API clients, SMS sending or MVP functionality.

**How the requirements are met** (details in [`frontend/README.md`](../../frontend/README.md)):

- **Package age.** Verified for pnpm 10.34.9 with a local test registry and against the npm registry:
  - when versions are resolved, versions younger than 7 days are refused, for direct and transitive packages
    alike (`ERR_PNPM_NO_MATURE_MATCHING_VERSION`), with no fallback;
  - metadata without publication times fails (`ERR_PNPM_MISSING_TIME`);
  - `minimumReleaseAge` alone produces this behaviour. `minimumReleaseAgeStrict` and
    `minimumReleaseAgeIgnoreMissingTime` are pnpm 11 settings that pnpm 10.34.9 does not read. They are kept,
    as the owner requested, to keep the policy explicit for a future upgrade.

  **Limitation:** installing from an existing lockfile does not re-check the versions already recorded
  there. Every one of the 275 package versions in the committed lockfile was checked against the registry
  and found to be at least 7 days old. A from-scratch resolution with an empty store reproduced the lockfile
  byte for byte.
- **Network calls**, prevented in three layers:
  - ESLint rejects the browser network and storage APIs;
  - every test runs with those APIs replaced by functions that throw;
  - the production `index.html` carries a Content Security Policy with `connect-src 'none'`, checked after
    every build. A browser check of the built page confirmed that `fetch` and `XMLHttpRequest` are refused
    and that `sendBeacon` requests are blocked.

**Toolchain compatibility (ADR-0013 and §7.1 implementation-time check).** Every approved frontend package
supports Node.js 26 according to its declared `engines` range. With Node.js 26.13.1 and pnpm 10.34.9,
installation, lint, type check, tests and the production build passed on Linux, and on Windows in CI.

**Dependencies** (exact versions, all published at least 7 days before installation; licences read from the
installed packages, 2026-11-25):

| Package | Version | Licence | Used for | Approval |
| ------- | ------- | ------- | -------- | -------- |
| `react`, `react-dom` | 19.3.1 | MIT | UI runtime (the only packages in the production bundle, with React's `scheduler`) | §7.2 |
| `vite` | 8.3.8 | MIT | Development server and build | §7.2 |
| `@vitejs/plugin-react` | 6.3.0 | MIT | React support in Vite | §7.2 |
| `tailwindcss`, `@tailwindcss/vite` | 4.3.5 | MIT | Styling | §7.2 |
| `typescript` | 6.0.3 | Apache-2.0 | Type checking | §7.2; version F1 |
| `vitest` | 5.1.1 | MIT | Test runner | §7.2 |
| `jsdom` | 31.0.1 | MIT | Browser environment for tests | §7.2 |
| `@testing-library/react` | 16.3.3 | MIT | Component tests | §7.2 |
| `@testing-library/jest-dom` | 7.0.1 | MIT | DOM assertions (8.0.0 was younger than 7 days) | §7.2 |
| `eslint` | 10.15.0 | MIT | Lint | §7.2 |
| `typescript-eslint` | 8.73.0 | MIT | TypeScript lint rules (8.74.0 was younger than 7 days) | §7.2 |
| `eslint-plugin-react-hooks` | 7.1.1 | MIT | React hooks lint rules | §7.2 |
| `prettier` | 3.10.1 | MIT | Formatting | §7.2 |
| `@types/react`, `@types/react-dom` | 19.3.0 | MIT | React type definitions (React 19 ships none) | F2 |
| `@testing-library/dom` | 10.4.2 | MIT | Required peer of `@testing-library/react` | F2 |
| `@eslint/js` | 10.0.1 | MIT | ESLint's core recommended rules | F2 |
| `prettier-plugin-tailwindcss` | 0.8.1 | MIT | Tailwind class sorting | F2 |

**Transitive packages.** The lockfile has 275 package versions, including platform-specific binaries; 233
are installed on Linux.

| Licence | Packages |
| ------- | -------- |
| MIT | 185 |
| Apache-2.0 | 19 |
| ISC | 11 |
| BSD-2-Clause | 8 |
| BlueOak-1.0.0 (permissive) | 4: `minimatch`, `lru-cache`, `graceful-fs`, `@isaacs/nonrecursive-glob-match` |
| BSD-3-Clause | 3 |
| MPL-2.0 | 2: `lightningcss` and its binary, Tailwind's CSS processor at build time |
| CC-BY-4.0 | 1: `caniuse-lite`, browser-support data used at build time |

Only React's packages are shipped to browsers.

`pnpm audit`: no known vulnerabilities (2026-11-25).

---

## 11. Owner decisions — local development stack and expanded CI (Phase 3 Group 6, 2026-11-26)

Recorded from the owner's approval of the Group 6 proposal (decisions L1–L9 and additional requirements).
**The approval is limited to these decisions.** No ADR status changed. No new Go or npm dependency was
added, and the OpenAPI contract is unchanged.

| ID | Topic | Decision |
| -- | ----- | -------- |
| L1 | What runs in Compose | PostgreSQL, a one-off migration service and the Go API run in Docker Compose (`infra/local/compose.yaml`). The client portal runs natively |
| L2 | Image pinning | Every image is pinned by tag **and** SHA-256 digest, including PostgreSQL. The PostgreSQL image stays identical between backend CI and local Compose. The Go builder and distroless runtime use their multi-platform (index) digests |
| L3 | API container health check | A standard-library Go program, `backend/cmd/healthcheck`, shipped in the image |
| L4 | Frontend container | None |
| L5 | Frontend-to-backend connectivity | The Vite development server proxies `/healthz` and `/readyz` only. No frontend API calls |
| L6 | Migrations | Automatic: the one-off `migrate` service runs `migrate up` on every Compose start. The API depends on it with `condition: service_completed_successfully` |
| L7 | Security CI | gitleaks full-history secret scanning ("Secret scan"). Dependency review ("Dependency review") blocks moderate and higher vulnerabilities; licences are reported only |
| L8 | Windows | The stack is tested by Linux CI, plus a manual Docker Desktop checklist (`infra/local/README.md`). GitHub's Windows runners cannot run Linux containers |
| L9 | Required status checks | Inspect the real GitHub configuration before documenting it. The target list is in `docs/engineering/git-workflow.md` §0, with "Frontend check (Windows)" optional initially |

**Images** (digests recorded 2026-11-26; versions as approved in §7.1):

| Use | Image | Index digest |
| --- | ----- | ------------ |
| PostgreSQL (Compose and backend CI) | `postgres:18.7-trixie` | `sha256:c699303802144847d238196173655dbbecf7a96aeca1565f2b02eb671a1f0b6b` |
| Go builder (`infra/docker/backend.Dockerfile`) | `golang:1.27.4-trixie` | `sha256:430985542100b871e108ccc00e8dcc5eef08ca14ee5825e98ebf563d8ffec4ee` |
| Runtime (`infra/docker/backend.Dockerfile`) | `gcr.io/distroless/static-debian13:nonroot` | `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5` |

The "Local stack check" CI job fails if a pulled image is not pinned by digest, if a Dockerfile base
image is not pinned by tag and digest, or if the PostgreSQL image differs between Compose and backend CI.

**CI tools added**, all pinned. None is a new application dependency.

| Tool | Version | Licence | How it is pinned | Note |
| ---- | ------- | ------- | ---------------- | ---- |
| gitleaks | v8.30.1 (2026-02-21) | MIT | `go install github.com/zricethezav/gitleaks/v8@v8.30.1`; the Go checksum database verifies the source | §7.2 approved `gitleaks-action`. The scanner is run from its Go module instead, with the same Go toolchain as the backend, because the action downloads a release binary at run time. This is the same tool |
| `actions/dependency-review-action` | v5.0.1 (2026-11-17) | MIT | Commit SHA `bbc44d14a204704ccc493733616cd1e93a0321ec` | §7.2 approved GitHub dependency review. It fails on moderate or higher severity in all scopes (runtime, development, unknown); licence check on, with no allow or deny list, so licences are reported only |

**Secret scan of the existing history** (2026-11-26, before introducing the check):
- **Scope:** gitleaks v8.30.1, default rules, over the full history of `main` (15 commits scanned; gitleaks skips merge commits), and over the working branch.
- **Result:** one rule match on `main`, `generic-api-key`, in
  `backend/internal/httpserver/publicapi_test.go` line 218 (commit `b208db1`, PR #8). The same line also
  appears in the branch's original Group 4 commit `89b4d03`.
- **Reviewed as not a secret.** It is the `Idempotency-Key` header value in a unit test: a random UUID that
  an API client chooses as a request identifier. It is not a credential and grants no access.
- **Handling:** both exact fingerprints are listed, with this reason, in `.gitleaksignore`. Nothing else
  is allowlisted and no rule is disabled. After the exceptions, both histories scan clean.
- **Not in Git:** a git-ignored local `infra/local/.env` also matched in a working-tree scan. It is never
  committed or scanned in CI.

**Docker Compose minimum version: v2.7.0.**
- **Why:** this is the first release in which `up --wait` waits for a one-off service that another
  service depends on with `service_completed_successfully` to *complete*, instead of expecting it to be
  running.
- **How it was established:** from the Compose source history. Commit `fd8538f7` (2022-06-18), "Use
  appropriate dependency condition for one-shot containers when running `compose up --wait`", added
  `getDependencyCondition` to `pkg/compose/start.go`. It is present at tag v2.7.0 and absent at v2.6.1.
- **What was run:** older Compose releases were not executed. The stack was run with Compose v5.7.1
  (Docker Engine 29.9.3) locally and with the Compose version on GitHub's `ubuntu-24.04` runner.

**Verification of the migration lifecycle and container settings** (`scripts/local-stack-check.sh`, also run
in CI; Compose v5.7.1, 2026-11-26), all passed:
- **Fresh start on a new volume:** PostgreSQL healthy, then `migrate` exits 0 having applied the baseline,
  then the API becomes healthy. `/healthz` and `/readyz` return 200.
- **Repeated start:** `migrate` reports "no pending migrations"; the version is unchanged.
- **New migration:** a temporary migration added to `backend/migrations` was applied on the next
  `up --build --wait`, and the API stayed healthy. This was tested locally only and not committed; CI
  covers it through the failed-migration test.
- **Failed migration:** a deliberately invalid migration made `migrate` exit 1 and `up --wait` fail. The
  `api` container was created but never started, and the port did not answer. The migration was rolled
  back: version unchanged, no partial table. After it was removed, the stack started normally.
- **Persistence:** data survived `stop`/`start` and `down`/`up`. The API stopped gracefully (exit 0,
  "database pool closed").
- **Volume reset:** `down -v` removed the volume. The next start created a fresh database with only the
  baseline applied.
- **`migrate down` in a container** is refused, because `DB_HOST` is not a loopback IP.
- **API and migrate containers:** user 65532, read-only root filesystem, all capabilities dropped,
  `no-new-privileges`. The API process runs as uid 65532.
- **PostgreSQL with `no-new-privileges`:** it initialised a fresh volume, restarted and served normally,
  so the option is kept (owner requirement 7).
- **Published ports:** only 5432 and 8080, both on `127.0.0.1`. The API's metrics port is not reachable
  from the host.
- **`DB_PASSWORD`:** Compose refuses to run without it; there is no default.

**Development proxy:** through `pnpm dev`, `/readyz` and `/healthz` return the API's answers, and
`/v1/messages` is served by Vite, not proxied. The frontend CSP and lint rules are unchanged.

**Sandbox note.** The agent's environment intercepts HTTPS with its own certificate authority. Local image
builds therefore used an uncommitted Compose override that adds that certificate to the *build* stage
only. CI builds the committed Dockerfile unchanged.

---

## 12. Owner decisions — RLS evaluation spike (Phase 3 Group 7, 2026-11-26)

Recorded from the owner's approval of the Group 7 proposal, which covered the evaluation only. After
reviewing the evaluation, the owner took the adoption decisions in §12.1: **ADR-0010 is Accepted** for
tenant-owned control-plane tables, and **D-141 is resolved**. No dependency was added; no migration, business table, runtime role,
configuration, API, contract or frontend change was made.

**Approved scope:** a PostgreSQL 18.7 RLS evaluation as a Phase 3 group, with committed, reproducible
integration-tagged tests on synthetic, test-only tables. It covers:

- transaction-scoped tenant context and pgxpool connection reuse;
- fail-closed behaviour and RLS bypass conditions;
- cross-tenant access models and the documented RLS pitfalls;
- pgx statement-cache behaviour relevant to future sqlc queries, without adding sqlc product queries.

It also includes a manual, indicative performance evaluation that is never a CI gate. PgBouncer and other external poolers are documented as not tested. The outdated Group 6 status references are corrected.

**Additional requirements and how they were met:**

| ID | Requirement | Implementation |
| -- | ----------- | -------------- |
| A | Test isolation: roles are server-wide, so local runs use a separate disposable instance, never the Compose stack's persistent volume; roles are NOLOGIN, uniquely named, cleaned up and verified absent; existing roles and persistent objects are never modified | The tests need the build tags `integration,rlseval` and `RLS_EVAL_DISPOSABLE_SERVER=1`, and refuse a server whose maintenance database has been migrated. `scripts/rls-evaluation.sh` starts a throwaway, tmpfs-backed container; CI uses its ephemeral service. Roles are `rlseval_<run>_<fixture>_<purpose>`, NOLOGIN, dropped in cleanup; `TestMain`, the script and CI fail if any remain ([evaluation §2](../architecture/rls-evaluation.md#2-method-and-test-isolation)) |
| B | Threat model: the tenant GUC is controlled by trusted application code; a compromised credential or arbitrary SQL can set another tenant | [Evaluation §3](../architecture/rls-evaluation.md#3-threat-model-owner-requirement-b), with a test demonstrating it |
| C | Compare explicit cross-tenant policies with a dedicated BYPASSRLS role; recommend least privilege; document auditing; implement neither in product code | [Evaluation §6](../architecture/rls-evaluation.md#6-cross-tenant-access-owner-requirement-c) |
| D | Performance manual and indicative; no CI threshold | `BenchmarkRLSOverhead`, run only with `-bench` through the script ([evaluation §12](../architecture/rls-evaluation.md#12-performance-owner-requirement-d-indicative-only)) |

**Restrictions honoured:**

- no business tables or production migrations;
- no runtime role or configuration changes;
- no tenant, identity, authentication, RBAC, billing or messaging code;
- no API or frontend changes;
- no new infrastructure;
- no product-code `WithTenant` helper (a test-only sketch exists);
- the testing standards were not updated as though RLS were adopted while the decision was pending. After the adoption decision (§12.1) the owner asked for the adopted requirements to be recorded there, and they now are.

**CI change:** the "Go test and build" job runs the evaluation tests against its own PostgreSQL service
and checks that no test role remains. `go vet` and golangci-lint also cover the `rlseval` build tag. The
required-check names are unchanged.

**Evaluation results (summary; details in the [evaluation](../architecture/rls-evaluation.md)):**

- **Context and pooling:** transaction-scoped context with pgxpool is safe. Session-level context leaks between requests and must never be used.
- **Fail closed:** the `NULLIF` policy form fails closed consistently.
- **Who bypasses RLS:** superusers, owners of unforced tables and BYPASSRLS roles bypass it. The application role cannot.
- **The current setup gets no protection.** The API currently connects as the bootstrap superuser, so RLS would give no protection until roles are separated.
- **Pitfalls found:** unique constraints, foreign keys, views, `SECURITY DEFINER` functions and `TRUNCATE` need the mitigations listed in the evaluation.
- **Caching:** the statement and plan caches follow the context in all pgx execution modes.
- **Performance:** no measurable policy overhead in an indicative 1-million-row test; one extra statement per transaction to set the context.

### 12.1 Owner decisions on RLS adoption (2026-11-26)

Taken by the owner after reviewing the [evaluation](../architecture/rls-evaluation.md). They are recorded in
ADR-0010 above, and they resolve D-141.

| ID | Decision | Status |
| -- | -------- | ------ |
| RLS-1 | **Adopt ADR-0010 option B**: RLS as defense-in-depth for **tenant-owned control-plane tables**, on top of mandatory application-level tenant filtering. Conditional on all requirements in [evaluation §10](../architecture/rls-evaluation.md#10-conditions-of-adoption-adopted-by-the-owner-rls-1). High-volume data-plane tables are explicitly excluded | **Accepted** |
| RLS-2 | **Policy expression:** `tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid`, with equivalent `USING` and `WITH CHECK` policies. The tenant context is set transaction-locally through one application helper, which rejects missing or invalid tenant IDs before executing tenant queries. Session-level tenant settings are never used | **Accepted** |
| RLS-3 | **Explicit cross-tenant policies:** a dedicated reporting role with its own credentials and connection pool, explicit read-only policies, and the minimum necessary table and column privileges. Cross-tenant writes need separate approval and narrowly scoped policies. `BYPASSRLS` only for the migration role and a separately controlled break-glass role, never for application, reporting or worker connections. Cross-tenant administrative operations are audited in the application. *Migration-role part superseded by G1-9 (§18, 2026-11-26): `NOBYPASSRLS`* | **Accepted** |
| RLS-4 | **Role separation is a prerequisite.** Implemented in a separate, explicitly approved development group, before or alongside the first tenant-owned business table. The API must not use the bootstrap PostgreSQL superuser. Not implemented in Group 7 | **Accepted**, implementation pending a future approved group |
| RLS-5 | **High-volume data-plane tables deferred.** The control-plane decision is not extended to them automatically. They are evaluated separately when their design and workload are known: write throughput, partitioning, query patterns, representative volume | **Deferred** |

**Consequences recorded in the same pull request:**

- the [testing standards](../standards/testing-standards.md#32-integration-tests) now require the RLS tests for every tenant-owned control-plane table, and the catalog CI guard;
- `AGENTS.md` §10.7 and the [security baseline](../security/security-baseline.md#4-tenant-isolation) §4 summarise the adopted rules;
- the roadmap marks the Phase 3 RLS evaluation item complete.

**Nothing was implemented:** there are no business tables, migrations, runtime roles, product-code tenant helper or CI guard yet. The guard and the RLS tests apply from the first tenant-owned table, which needs the role-separation group (RLS-4) first or alongside it.

---

## 13. Phase 3 closure (2026-11-26)

The Phase 3 walking skeleton is complete. All eight groups (0–7) are merged, and every exit criterion in the
[roadmap](../roadmap/development-roadmap.md#phase-3--walking-skeleton) is met. Requested by the owner after a
read-only audit of `main` at `63ab5de`.

**This closure is documentation only.** No ADR status changed, and no code, configuration, CI workflow,
contract or migration was modified. Phase 4 is **not** authorized by it.

| Exit criterion | Evidence |
| -------------- | -------- |
| A new developer/agent can start the local stack with one documented command | `infra/local/README.md` §2: `docker compose -f infra/local/compose.yaml up -d --build --wait`, after a one-time copy of `.env.example`. Verified on Linux by "Local stack check" on every pull request. Verified on Windows by the owner's Docker Desktop validation on 2026-11-26 (below) |
| CI runs on every PR and blocks merging on failure | All five workflows (Backend, Contracts, Frontend, Local Stack, Security CI) run on `pull_request` and `push` to `main`, with no path filters. Ruleset R1 requires nine checks (below) |
| Branch protection configured on `main` | Ruleset R1 ([git workflow §0](git-workflow.md#0-repository-state)) |
| Health endpoint served; frontend shell renders; tokens applied; all tests pass | `/healthz` and `/readyz`: API smoke test in "Go test and build", and "Local stack check". Shell and tokens: "Frontend check" (render, error-boundary and WCAG contrast tests; build check). All five workflows passed on `main` at `63ab5de` |
| RLS evaluation completed and documented before Phase 4 | [RLS evaluation](../architecture/rls-evaluation.md); ADR-0010 Accepted; §12.1; PR #11 |

**Required status checks** (ruleset R1, updated by the owner on 2026-11-26, owner decision L9):

- **Required (nine):**
  - `Go test and build`
  - `Go lint`
  - `Go vulnerability check`
  - `Go generate check (Windows)`
  - `OpenAPI contract check`
  - `Frontend check`
  - `Local stack check`
  - `Secret scan`
  - `Dependency review`
- **Optional:** `Frontend check (Windows)` and `Local stack config (Windows)`.

The ruleset is a repository setting, which agents do not change. The owner made the change. The agent session
cannot read rulesets, so the change is recorded on the owner's report; the closure pull request records what it
observed of the checks gating it.

**Windows Docker Desktop validation** (owner decision L8): completed by the owner on 2026-11-26, with no failures
reported, using Docker Desktop 4.100.1, Docker Engine 29.9.3 and Docker Compose 5.7.1. Recorded in
`infra/local/README.md`.

**Carried forward, not Phase 3 exit criteria:**

- **Database role separation (RLS-4):** a separate, approved group, before or alongside the first tenant-owned
  table.
- **Data-plane RLS (RLS-5):** a separate evaluation when the message tables are designed.
- **Phase 2 exit criteria:** still open ([Phase 2 exit checklist](../discovery/phase2-exit-checklist.md)).
- **Native Windows PowerShell steps** in `backend/README.md`: not separately validated.
- **Phase 4:** needs explicit owner authorization (`AGENTS.md`, "Authorized scope").

---

## 14. Owner decisions — MVP scope (Phase 2, EX-1, 2026-11-26)

On 2026-11-26 the owner reviewed the 25 capabilities still undecided in the
[MVP scope worksheet](../discovery/mvp-scope-worksheet.md) in five batches and approved all 34 MVP capability
decisions, the related discovery-register recordings, an amendment to Phase 2 exit criterion EX-1 and the
production gates. The worksheet's
[Owner approval of the MVP scope](../discovery/mvp-scope-worksheet.md#owner-approval-of-the-mvp-scope-2026-11-26)
section is the authoritative record of the scope; this section summarizes it. **No ADR status changed.** This
is a scope decision only: it does not authorize implementation or Phase 4, and it does not close Phase 2.

> **Status update (2026-11-26, EX-9 review, [§17](#17-owner-decisions--business-decisions-review-phase-2-ex-9-2026-11-26)):** the scope and pricing decisions in
> this section are **owner-approved, pending partner ratification (PR)** under governance rule G1. The production
> gates are owner engineering decisions (G4). Where this section says "one versioned per-segment rate per client",
> read "one versioned rate per client **per billable unit**"; the billable unit (segment count) is an owner
> proposal pending partner approval (§17.4).

| Topic | Decision |
| ----- | -------- |
| Scope | **21 MVP** (MVP-01, 03, 04, 05, 06, 07, 09, 10, 14, 16, 20, 21, 22, 25, 27, 28, 29, 30, 32, 33, 34), **8 Post-MVP** (MVP-02, 11, 12, 15, 17, 18, 19, 23), **5 Deferred** (MVP-08, 13, 24, 26, 31). MVP-13 counts as Deferred |
| Client roles (MVP-03) | Owner (manages users and API keys), Sender (sending functions), Viewer (read-only); no separate Billing role in the MVP |
| Internal roles (MVP-04) | Super Admin, Operations, Finance; least privilege; **MFA mandatory for all human internal admin accounts** (D-021, widened) |
| Public API (MVP-06, MVP-07) | Core API keys with the `messages:send` and `messages:read` scopes; single-message submission with a mandatory idempotency key; the same key with a different payload is rejected; no promise of exactly-once provider delivery |
| Money (MVP-10, 20, 21, 22) | Prepaid only with an immutable credit ledger and manual Finance top-ups; one versioned per-segment rate per client; one authoritative segment calculation for preview and billing; financial history for client Owners and authorized Finance staff. **The billing rules stay open** (D-080, D-081, D-083, D-092, D-093, D-096; ADR-0011, ADR-0019) and block implementation |
| Providers (MVP-25, 26, 27, 33) | Simulator first; Operations-controlled routing; no real telco adapter without separate approval; no automatic failover; internal usage summary, with actual telco reconciliation before production billed traffic |
| Data (MVP-16, 34) | Append-only status history, masked numbers, no message content by default; retention classes from the first table, automated expiry before production with legally approved periods |
| EX-1 amendment | Launch customers may remain **TBD until pilot discovery**; at least one validated pilot customer before production onboarding or traffic. D-061 stays open with this trigger |
| Production gates | **PG-1** no real telco adapter without approval and official documentation · **PG-2** production provider integration gated by the regulatory decisions · **PG-3** actual telco reconciliation before production billed traffic · **PG-4** automated retention expiry before production · **PG-5** no sending with a missing or unapproved rate · **PG-6** the simulator never serves production customer traffic or generates customer-billable usage · **PG-7** production-critical alert coverage and D-066 ownership resolved before production (no automatic 24/7 staffing requirement) · **PG-8** at least one validated pilot customer |
| Discovery register | Approved: D-020, D-021 (widened), D-024, D-026, D-029. Partly decided: D-064, D-065, D-073, D-078, D-082, D-084. D-089 decided for scope. Notes: D-061, D-063, D-066, D-088, D-091, D-099 |

**Still open** (not decided here): the billing rules above; D-095 and D-097; webhook semantics (D-099); legal
questions (D-122, D-124, D-130, D-088, D-113; EX-4); launch-customer identity (D-061); D-066 and D-078 staffing.
Phase 2 remains open: EX-1 and EX-13 are satisfied
([Phase 2 exit checklist](../discovery/phase2-exit-checklist.md)).

---

## 15. Owner decisions — simulator-only development (Phase 2, EX-3, 2026-11-26)

On 2026-11-26 the owner decided to proceed with **simulator-only development and testing without a telco
specification**, satisfying Phase 2 exit criterion EX-3 by recorded owner decision with the risks acknowledged.
No telco information has been received: every question in the
[telco discovery checklist](../integrations/telco-discovery-checklist.md) stays **unanswered**. This decision
authorizes **no implementation** (no simulator code, real adapter, migration or product feature), does not close
Phase 2, and does not authorize Phase 4.

### 15.1 Decisions S1–S8

| # | Decision |
| - | -------- |
| S1 | **Simulator-only.** Development and testing use the simulator as the only provider until at least one official telco specification is received and a real adapter is separately approved. |
| S2 | **Synthetic settings only.** Simulator settings have generic names (for example `synthetic-default`); none is named after, or claims to emulate, Smart, Globe, PLDT Enterprise or DITO. Every capability is labelled *synthetic* or *unknown*. Settings for a named provider require that provider's official documentation ([testing standards §3.3](../standards/testing-standards.md#33-contract-tests)). |
| S3 | **Nine failure scenarios.** The simulator covers acceptance, rejection, timeout (ambiguous outcome), delayed receipts, duplicate receipts, out-of-order receipts, **missing receipts**, **throttling**, and **session loss and reconnect**. |
| S4 | **Conservative capability defaults.** No provider-side duplicate detection, no status-query capability, no guaranteed receipts and no guarantee that a receipt follows the acknowledgment. Ambiguous outcomes are never automatically resubmitted (interim rule below). |
| S5 | **Provisional provider interface.** Built under ADR-0012 option B (accepted with a limited scope, below), labelled provisional, and expected to change when the first telco specification arrives. The SMPP client library remains a separate ADR made with specifications in hand. |
| S6 | **No route to real networks.** The simulator runs locally or in-process, makes no outbound network connection, uses only synthetic numbers, holds no real telco credentials, and cannot be configured as a production provider (gate PG-6). |
| S7 | **Honest reporting.** Results are described as "verified against the simulator". Nothing claims telco compatibility, throughput, delivery rates or receipt timing; demos are labelled simulated. |
| S8 | **Telco discovery continues** outside simulator-only development (checklist questions, PLDT Enterprise and Smart (D-112), direct or intermediary connectivity (D-118), whether to approach DITO). The answers are production prerequisites under PG-1 and PG-9. **Update 2026-11-26 (EX-9, §17.3):** D-118 resolved as direct aggregation only and DITO included in the coverage objective (Smart, Globe, DITO), both pending partner ratification (PR); PLDT Enterprise is a possible commercial counterpart, not a separate network. |

### 15.2 Related owner decisions

| Topic | Decision |
| ----- | -------- |
| **PG-9** (new production gate) | Every real adapter must pass the provider contract suite using the provider's **official specifications**, plus validation in the provider's **test environment** where one is available. If no test environment is available, the gap is documented and an alternative validation is explicitly approved by the owner. Recorded with PG-1 to PG-8 in the [MVP scope worksheet](../discovery/mvp-scope-worksheet.md#production-gates). |
| **EX-7** (amended) | Telco technical discovery is **formally deferred** during simulator-only development. Unanswered questions remain **production prerequisites**; they are not marked as collected. |
| **ADR-0012** | **Accepted — limited scope:** option B, limited to the provisional provider interface, capability declarations, adapter abstraction and simulator. No SMPP library selection and no real adapter implementation. |
| **D-095** | **Remains open.** **Interim rule:** uncertain submissions remain uncertain and are **never automatically resubmitted or failed**. |

### 15.3 Accepted risks and limitations

The owner accepted these risks of building before any telco specification exists:

- **Rework (R-36):** protocol, receipt format, message ID behaviour (D-114), error codes and retry rules (D-106),
  and encoding and segment counting (D-105, D-117) may differ from the provisional interface and tests.
- **Commercial uncertainty (R-02, R-08):** billing basis, rates, deposits and throughput terms are unknown.
- **Segment counting:** the platform's own calculation may differ from a telco's (D-117) until confirmed
  (`TODO(telco-confirm)`).
- **Unresolved uncertain outcomes:** without provider capabilities (D-115), uncertain messages can only be held
  (D-095, D-096 open).
- **Hosting and connectivity:** VPN, static IP and allowlisting requirements are unknown (checklist §5, §6).
- **No capacity evidence:** load results against the simulator measure only the platform; no capacity target is
  derived from them (AGENTS.md §11.4).

Limitations while simulator-only: no real SMS and no real telco connection in any environment; no telco-specific
code, configuration, credentials, hostnames, ports, system IDs, encoding values or error mappings; no SMPP
library; routing (MVP-25) points only at simulated providers and the usage summary (MVP-27) shows simulated usage
only; network detection for ported numbers (D-070) and off-net routing (D-107) stay unknown.

**Still open:** D-095 (final policy), D-096, D-097, D-098; all telco-dependent items (D-100 to D-119); EX-4
(counsel); Phase 4 authorization and database role separation (RLS-4). Phase 2 remains open: EX-1, EX-3 and
EX-13 are satisfied and EX-7 is deferred ([Phase 2 exit checklist](../discovery/phase2-exit-checklist.md)).

---

## 16. Owner decisions — provisional traffic targets (Phase 2, EX-2, 2026-11-26)

On 2026-11-26 the owner decided to proceed with **provisional platform design targets**, satisfying Phase 2 exit
criterion EX-2 by recorded owner decision. The targets, test workloads and distributions are recorded in full in
the [traffic evidence worksheet §7](../discovery/traffic-evidence-worksheet.md#7-provisional-design-targets-owner-decision-2026-11-26-ex-2),
which is the authoritative record; this section summarizes the decisions. **No ADR status changed.** The decision
authorizes **no implementation**, does not close Phase 2 and does not authorize Phase 4.

They are **platform capacity targets**, not evidence, not a demand forecast and not telco throughput. **No traffic
evidence has been collected.** D-004 and D-060 remain **open and unused**: the targets are not derived from,
compared with or checked against the unverified monthly figure.

| # | Decision |
| - | -------- |
| TR-1 | **Tenants:** pilot 1–3; initial (first 6 months of production) up to 10; growth (12 months) up to 50. One tenant may generate up to 50 % of traffic |
| TR-2 | **Messages per day:** 10,000 / 100,000 / 1,000,000 (about 300,000 / 3,000,000 / 30,000,000 per 30-day month) |
| TR-3 | **Design peak submission rate**, sustained 15 minutes: 10 / 50 / 250 messages/s, which is **8× / 4× / 2×** headroom over the calculated rate (busiest hour 15 % of the day, bursts 3× the busiest-hour average). **Stress test:** 500 messages/s for 15 minutes |
| TR-4 | **Segments:** 1.3 per message on average, 10 % UCS-2, peak segment rate 1.5 × the submission rate; counted by the platform's own calculation (D-117 open) |
| TR-5 | **Distributions** (synthetic or provisional, never telco facts or demand forecasts): use case OTP 60 % / alerts 35 % / other 5 %; channel API 90 % / portal 10 %; 80 % of traffic 07:00–22:00 Asia/Manila; destination network split synthetic across two simulated providers; Philippines only; zero inbound messages |
| TR-6 | **Scenarios and test workloads:** pilot, initial, growth and stress, with **message submissions, segments and receipt events defined and reported as separate workloads** (receipt events a synthetic upper bound of one per segment plus 10 % duplicates); revision triggers recorded in the worksheet §7.6 |
| TR-7 | **Permitted uses:** test design, queue and partitioning evaluation (ADR-0006, ADR-0008), configured limits, placeholder alert thresholds, development and test environment sizing. **Not** telco negotiations, customer commitments, financial models or production infrastructure sizing |
| TR-8 | **EX-2 satisfied** by the recorded provisional targets. D-062, D-074 and D-075 carry provisional answers, not confirmed ones; D-004 and D-060 remain open and unused |
| TR-9 | **EX-6 deferred.** Traffic evidence collection continues during pilot discovery; the worksheet's evidence sections stay empty and nothing is marked collected |
| PG-10 | **Gate:** before general production rollout, the targets are re-baselined against validated pilot-customer volume information (PG-8) and contracted telco limits (PG-1). Production infrastructure sizing requires this re-baseline |

**Platform capacity versus telco throughput:** the targets are what the platform must accept, persist, queue,
dispatch to the simulator and process. Telco throughput comes only from signed agreements and official
documentation (D-101) and is unknown. In production, dispatch runs at the lower of the two, with excess queued
under back-pressure.

**Still open:** D-004, D-060, D-061, D-062, D-074, D-075 (for evidence), D-101, D-117; an OTP latency objective;
storage sizing (D-073, D-124). Phase 2 remains open: EX-1, EX-2, EX-3 and EX-13 are satisfied and EX-6 and EX-7
are deferred ([Phase 2 exit checklist](../discovery/phase2-exit-checklist.md)).

---

## 17. Owner decisions — business decisions review (Phase 2, EX-9, 2026-11-26)

On 2026-11-26 the owner completed the review of the Phase 2 business decisions (EX-9: D-080 to D-084 and D-160
to D-163) in three batches, and recorded a governance rule for decisions reserved to the business partners. This
section is the authoritative record of that review. **No ADR status changed.** **Partner approval has been
established only where this section says PD.** Nothing here is approved merely because the owner reviewed it,
because time has passed, or because the partners have not objected. The review authorizes no implementation and
does not close Phase 2. **EX-9 status: owner review complete, partner approval pending.**

**Labels used in this section and in the records that cite it:**

| Label | Meaning |
| ----- | ------- |
| **OD** | Owner decision on a day-to-day project matter (the owner has authority) |
| **PD** | Partner-approved decision, confirmed in writing by the owner |
| **OP** | Owner proposal, **pending partner approval** |
| **PR** | Owner-approved, **pending partner ratification** (recorded earlier as an owner decision) |
| **F** | Fact provided by the owner |
| **P** | Provisional planning estimate |
| **D** | Deferred, with a revisit trigger |

### 17.1 Governance (G1–G4)

| # | Decision | Label |
| - | -------- | ----- |
| G1 | "The project owner has decision authority over day-to-day project matters. Decisions affecting pricing, product scope, or launch require business-partner approval in addition to the project owner's approval. Both approvals, including their dates, must be recorded before a decision is labelled approved. Supporting approval records are kept outside Git." | OD |
| G2 | **Evidence of partner approval:** the owner records written confirmation that the relevant business partners approved the decision, with the approval date, its scope and, where applicable, a non-sensitive reference to the meeting record or written confirmation. Minutes, messages and other private documents stay outside Git. **Silence or lack of objection is not approval.** No quorum or voting mechanism is defined here: approval follows the partners' agreed governance arrangement. | OD |
| G3 | Product-scope and pricing decisions recorded earlier as owner decisions are relabelled **PR** (list in §17.2). Development may proceed against the provisional scope; partner ratification is required for final approval of those decisions and before production launch. | OD |
| G4 | **Production gates and launch.** The technical definitions and acceptance criteria of production gates PG-1 to PG-10 are **engineering decisions under the owner's authority (OD)**. The **decision to authorize production launch** requires partner approval in addition to satisfaction of the gates. The partners' launch right does **not** require separate partner approval of each ordinary technical readiness criterion or implementation choice. | OD |

### 17.2 Classification of earlier records

| Record | Label |
| ------ | ----- |
| EX-1: all 34 MVP capability decisions ([MVP scope worksheet](../discovery/mvp-scope-worksheet.md)), including the decisions of 2026-11-25 (MVP-01, 05, 08, 09, 13, 29, 30) and 2026-11-26 (MVP-11, 12) | **PR** |
| Pricing records: MVP-20 (prepaid), MVP-21 (client rate), the D-082 and D-084 partial decisions | **PR** |
| D-021, D-024, D-026 and D-029 approvals, as product-scope decisions | **PR** |
| D-160 (operating model) and its dependants: D-118 resolution, intermediary questionnaire status; the DITO coverage change | **PR** |
| Production gates PG-1 to PG-10, including the validated-pilot gate (PG-8): definitions and acceptance criteria | **OD** (G4) |
| EX-2 traffic and test-planning decisions TR-1 to TR-9 | **OD** |
| EX-3 development approach S1 to S8 | **OD** |
| ADR-0010, ADR-0012 (limited scope) and the RLS decisions RLS-1 to RLS-5 | **OD** |

### 17.3 Operating model and business facts

| Item | Decision or fact | Label |
| ---- | ---------------- | ----- |
| **D-160** | **Direct SMS aggregation only**, through the business's own commercial agreements and direct technical integrations with telcos. **No third-party SMS aggregator or intermediary may route messages**, for the first live connection or any fallback route. **No reseller or white-label operating model.** | **PR** |
| D-160 | **Coverage objective:** direct integration with the Philippine mobile network operators **Smart, Globe and DITO**. PLDT Enterprise is **not a separate mobile network operator**; it may be a commercial or enterprise contracting counterpart (its relationship to Smart is D-112). The objective is **not a promise of any network at launch**; each integration is subject to that operator's technical, commercial and regulatory requirements. Including DITO is a product-scope change. | **PR** |
| D-118 | Resolved as **direct aggregation only** (depends on D-160) | **PR** |
| D-161 | One registered legal entity is intended (confirms D-047) | F |
| D-161 | The business partners hold formal approval rights over **pricing, product scope and launch** | F |
| D-161 | Legal-entity identifiers stay out of Git; the appropriate legal structure is subject to counsel's advice (EX-4) | OD; D (counsel) |
| D-162 | **Clients are charged per message** (general direction) | **PD** |
| D-162 | No additional fee is decided; setup, sender ID, platform or other fees are not assumed | F |
| D-162 | Numeric gross-margin target deferred until actual telco rate cards are available (D-108) | D |
| D-162 | The technical model distinguishes a submitted message from its segments and keeps segment-level usage records | OD |
| D-163 | No binding launch-date, pricing, volume, exclusivity or service-level commitment to customers, investors or telcos has been reported | F |
| D-163 | About **5,000,000 messages per day**: an owner-provided, **unverified planning estimate**, not verified demand, a commitment or an initial-launch requirement; recorded separately from D-004 and D-060, which remain open and unused | P |
| D-163 | Traffic targets TR-1 to TR-6 unchanged. The initial production build is designed and load-tested for the existing **1,000,000 messages/day growth capacity** (250 messages/s design peak, 500 messages/s stress). Scaling toward the estimate follows actual usage and performance evidence and the PG-10 re-baseline | OD |

### 17.4 Charging, refunds, balance and pricing (all pending partner approval)

| Item | Proposal | Label |
| ---- | -------- | ----- |
| **D-080** | The charge is **settled on provider acceptance** (`provider_accepted`). A platform-side rejection before provider acceptance never produces a settled charge. Recognizing a charge does not depend on final delivery receipts. The charge event is separate from the billable unit. Provisional: revisit when the telco billing basis is known (D-108) | **OP** |
| **D-083** 1 | Rejected or failed before provider acceptance: release the reservation; no charge | **OP** |
| D-083 2 | Provider-accepted, then `undelivered`: no automatic refund while the telco still charges us. Where the telco does not charge us or credits us for the message, the benefit is passed to the client as a balance credit; **the client credit is not assumed to equal the telco's wholesale credit** — its amount follows the partner-approved pricing and refund policy and the partial-delivery rules (D-097). Exceptional manual Finance adjustments with a reason and audit record. Revisit under D-108 | **OP** |
| D-083 3 | `submission_uncertain`: the reservation stays held; never automatically settled, released, failed or resubmitted; final treatment under D-096 (EX-14) | **OP** |
| D-083 4 | Provider-accepted with no final receipt (`unknown`): refund treatment under D-096 (EX-14) | D |
| D-083 5 | Confirmed platform-caused duplicate: manual Finance credit through an auditable compensating ledger entry with a reason; the client does not bear the cost | **OP** |
| D-083 6 | Duplicate or late receipts never cause a duplicate charge or refund (existing rule) | Existing rule |
| D-083 7 | Cash refund of unused prepaid balance: **undecided**, outside D-083; neither allowed nor prohibited; needs a separate partner decision | Open |
| **D-162 / B3-1** | **Billable unit:** one submitted message, with **billable quantity equal to its SMS segment count** (one segment = 1; three segments = 3). The client sees and manages one message; the pre-send estimate shows the segment count and the estimated charge. Provisional: revisit when telco rate cards and billing rules are known (D-108, D-117) | **OP** |
| **D-081** | The client's prepaid service balance is denominated in **Philippine pesos (PHP)**, not SMS credits. Precision, rounding and storage representation are not settled (EX-12). The balance is **not** described as cash-withdrawable, transferable or a general-purpose e-wallet; those matters are undecided | **OP** |
| **D-082** | Prepaid only for the MVP; postpaid is Post-MVP and not in the initial implementation; revisit when a credible enterprise or government customer requirement creates a business case for monthly invoicing; postpaid would need an approved credit-risk policy, tax-compliant invoicing and partner approval | **OP** (the existing prepaid-only record is **PR**) |
| **D-084** 1 | One versioned rate per client **per billable unit**; no customer pricing dimensions by destination network, encoding, message type or volume tier (deferred until telco rate cards and operating costs justify them). The platform may record actual telco costs internally by network, route, encoding and segment for cost attribution and margin analysis (OD) | **OP** |
| D-084 2 | Rates are versioned and effective-dated and apply to new messages only; each accepted message keeps a reference or snapshot of the rate version assigned at acceptance, so a later change never alters the price of an accepted or queued message. Any client-notice period is a contractual matter for the partners | **OP** |
| D-084 3 | Client-rate approval, staged: until a partner-approved pricing policy exists, each client rate needs owner and partner approval; afterwards Finance may set rates within the policy's boundaries, and rates outside it need owner and partner approval. **Entering a rate in the platform is not approving it.** Evidence follows G1 and G2. "Approved rate" in gate PG-5 means approved under this rule | **OP** |
| D-084 4 | Standard list rate versus negotiated rates: deferred until the partners approve the initial go-to-market pricing approach; no public list price or negotiated-only policy is assumed; does not block the pricing data model | D |

### 17.5 Dependencies and status

- **Partner approval** of every OP item and ratification of every PR item, evidenced under G2.
- **Separate partner decisions:** cash refunds of balance; client-notice period for rate changes; list versus
  negotiated rates; additional fees; balance transferability or withdrawal.
- **EX-4** (counsel): legal structure and regulatory path. **EX-12** (ADR-0019, D-092, D-093): currency handling,
  precision, rounding and storage. **EX-11** (ADR-0011, ledger). **EX-14** (D-095 final policy, D-096, D-097,
  D-098, D-099). **D-108 and D-117** (telco billing basis, rate cards, segment counting) as revisit triggers.
- **Phase 2 status:** EX-1 is **owner-approved, pending partner ratification**; EX-9 is **owner review complete,
  partner approval pending**; EX-2, EX-3 and EX-13 are satisfied; EX-6 and EX-7 are deferred. Phase 2 is not
  complete. Non-production engineering work may proceed against the provisional scope once the owner authorizes
  it; partner approval is not a blanket prohibition on such work.

---

## 18. Owner decisions — database role separation and tenant registry (Phase 4 Group 1, 2026-11-26)

On 2026-11-26 the owner approved **Phase 4 Group 1** in full, as one implementation group and one Draft pull
request. It is the first Phase 4 group: it establishes the database foundation for the customer and messaging
groups that follow. **No ADR status changed.** No later Phase 4 group is authorized; the next one starts only
after this one is reviewed and merged.

**Approved scope:**

| Part | Scope | Implementation |
| ---- | ----- | -------------- |
| A | Database role separation (owner decision RLS-4) | Roles `sms_migrator` and `sms_app`, defined by one idempotent script, [`dbroles/provision.sql`](../../backend/internal/database/dbroles/provision.sql), used by the local stack, CI and the test helpers. The API refuses an unsafe role on every new connection (`database.RequireApplicationRole`); `migrate` refuses a privileged role (`database.CheckMigrationRole`) |
| B | Transaction-local tenant-context helper (RLS-2) | `database.DB.InTenantTx`: validates a non-nil RFC 9562 tenant UUID before any SQL, then `set_config('app.tenant_id', …, true)` as the first statement; never a session-level setting |
| C | Platform-owned tenant registry | Migration `20261126175603_create_tenants.sql`, sqlc queries (`backend/queries/tenancy.sql`; sqlc v1.31.1 locked in `backend/tools`), and the `internal/tenancy` repository: create, get, list, activate, suspend, reactivate. No HTTP endpoints |
| D | Row-Level Security catalog guard in CI (RLS-1; testing standards §6) | `internal/database/rlsguard`: run against a freshly migrated database; detects missing RLS, missing `FORCE`, missing policies and policies that do not cover all commands with the tenant setting; a negative test with deliberately unprotected tables. **No exceptions** |

**Decisions:**

| # | Decision |
| - | -------- |
| G1-1 | **Primary keys: UUIDv7**, generated by PostgreSQL 18's built-in `uuidv7()` as the column default. No UUID-generation dependency. *Scope clarified by the owner on 2026-11-26:* UUIDv7 is the default for newly introduced generated entity primary keys; natural and composite primary keys remain valid where appropriate; other exceptions need a concrete technical justification |
| G1-2 | **`tenants` retention class: *account*.** The retention period remains **undefined**, subject to legal review; none is invented |
| G1-3 | **`created_by` / `updated_by` deferred** until identity and authenticated actors exist |
| G1-4 | **`tenants` is platform-owned and global:** no `tenant_id` column, no RLS policy. Display names are **not** required to be unique |
| G1-5 | **`sms_migrator`:** owns application tables and runs migrations; not a superuser; no `BYPASSRLS`; cannot create roles; only the database and schema privileges needed to migrate (`CONNECT`; `USAGE`, `CREATE` on `public`) |
| G1-6 | **`sms_app`:** not a superuser; no `BYPASSRLS`; owns no tables or schemas; cannot create objects; no `TRUNCATE`; only the table privileges the API needs; inherits nothing from the migration role. The API refuses to start with an unsafe role or a table owner |
| G1-7 | **Existing local volumes are never deleted automatically.** Fresh volumes are provisioned by the official image initialisation (`/docker-entrypoint-initdb.d`); existing volumes by a documented, idempotent upgrade command ([`infra/local/README.md` §9](../../infra/local/README.md#9-database-roles-and-upgrading-an-existing-database-volume)). A volume reset is offered only as an explicit, user-typed alternative with its data-loss warning |
| G1-9 | **Confirmed by the owner on 2026-11-26, superseding the RLS evaluation's recommendation** (RLS-3's migration-role clause, evaluation §6 and §10): `sms_migrator` has **`NOBYPASSRLS`**. Both `sms_migrator` and `sms_app` are non-superuser and have no `BYPASSRLS`. `sms_migrator` may own application tables and run migrations, but forced RLS policies still apply to its ordinary data queries. Future cross-tenant data migrations must use a **separately designed, controlled procedure**; **no blanket RLS bypass** is granted. History and reasons: [RLS evaluation §11.1](../architecture/rls-evaluation.md#111-superseded-bypassrls-for-the-migration-role-2026-11-26) |
| G1-8 | **Out of scope:** user identity, authentication, sessions, MFA, RBAC; customer or administrator HTTP endpoints; audit logging needing authenticated actors; message submission or delivery; billing, monetary types, balances, pricing, ledger; telco adapters, routing, simulator; production deployment, provisioning or real credentials |

**Engineering details recorded with this group** (within the approved scope; listed so they can be reviewed):

- **Column privileges on `tenants`:** `sms_app` may `SELECT`, `INSERT (display_name)` and `UPDATE (status,
  updated_at)` only, so the database itself prevents the API from choosing a tenant's ID, initial status or
  timestamps. No `DELETE`.
- **Status transitions:** `pending → active` (activate), `active → suspended` (suspend), `suspended → active`
  (reactivate), as one conditional `UPDATE`, so concurrent transitions cannot both succeed.
- **Display name:** trimmed, 1–200 characters, no control characters, enforced in Go and by a `CHECK`
  constraint. The 200-character bound is an engineering limit, not a business rule.
- **Provisioning hardening:** `PUBLIC` loses `CONNECT` and `TEMPORARY` on the application database and `USAGE`
  on `public`; functions created later by `sms_migrator` are not executable by `PUBLIC` by default. The script
  refuses (changing nothing) if a role has memberships, owns the database or a schema, or if `public` contains
  objects owned by another role. It transfers only goose's version table on old volumes.
- **sqlc pin:** sqlc v1.31.1 in `backend/tools/go.mod` (builds without cgo, so the generation command also runs
  on Windows). As with kin-openapi (decision log §9), four of its indirect dependencies are raised to their
  first fixed releases so that `govulncheck` and the "Dependency review" job report nothing:
  `golang.org/x/net` v0.62.0, `google.golang.org/grpc` v1.83.2, `github.com/google/cel-go` v0.30.0 and
  `golang.org/x/text` v0.43.0 (advisories listed in `backend/tools/go.mod`). The oapi-codegen output is
  byte-identical. Nothing in `backend/tools` is linked into the API or migrate binaries.
- **CI:** role provisioning (run twice), sqlc regeneration and determinism check (Linux and Windows), the RLS
  catalog guard as a named step, `migrate` smoke-tested as `sms_migrator` and refused as the superuser, the API
  smoke-tested as `sms_app` and refused as the superuser and as `sms_migrator`, a govulncheck scan of sqlc, and
  the local stack check extended with role checks and the existing-volume upgrade. The required status-check
  names are unchanged.

**Windows validation (owner, 2026-11-26):** run with the checklist
[`infra/local/windows-validation.md`](../../infra/local/windows-validation.md#validation-record) on commit
`1ce253a`.

- **Environment:** Windows PowerShell 5.1, Docker Desktop 4.98.0, Engine 29.9.2, Compose v5.6.1.
- **Part A (fresh database): passed.** Every step from 0.1 to A11 passed:
  - role separation and role attributes;
  - the tenants migration and its privileges;
  - permission denials;
  - unsafe-role refusal and repair by re-provisioning;
  - health and readiness;
  - restart and persistence.
- **Part B (existing-volume upgrade): not tested on Windows.** No existing volume was present. It is verified on
  Linux only, by the local stack check in CI.

**Open follow-ups (not decided here):** the reporting role and the break-glass role (neither may receive a
blanket `BYPASSRLS` without its own approved design); production role provisioning and credential management;
the separately designed, controlled procedure for any future cross-tenant **data** migration (G1-9); the
retention period for the *account* class (legal review).

---

## 19. Owner decisions — messaging backend and provider integration foundation (Phase 4 Group 2, 2026-11-27)

On 2026-11-27 the owner approved **Phase 4 Group 2**: a working messaging backend with a provider-independent
integration boundary, as one Draft pull request. **No ADR status changed.** ADR-0012 stays *accepted — limited
scope*: the provider interface remains **provisional** and the simulator the only provider (§15).

**Approved scope (implemented):**

| Part | Implementation |
| ---- | -------------- |
| Public API v1 | `POST /v1/messages`, `GET /v1/messages/{message_id}`, `GET /v1/messages`, exactly as the contract defines them (statuses, reason codes, problem types, idempotency, cursor pagination) |
| Authentication | Bearer API keys (D-143): random 256-bit secret, only its SHA-256 hash stored, shown once, scopes `messages:send` / `messages:read`, revocable, tenant derived from the key; inactive tenants refused (`403`) |
| Persistence | Migration `20261127150000_create_messaging.sql`: tenant-owned tables with forced RLS and the approved policy; column-level `sms_app` grants; no `DELETE` or `TRUNCATE` |
| Durable dispatch | Transactional outbox (`dispatch_jobs` committed with the message), per-tenant claiming with `FOR UPDATE SKIP LOCKED` and a lease, attempts recorded before the provider call, recovery of abandoned attempts as uncertain |
| Provider boundary | `internal/messaging/provider`: submission, capability declaration (unknown is never support), normalized outcomes (accepted with reference, rejected, not sent, uncertain), normalized receipts |
| Simulator | The first and only adapter, in-process, deterministic scenarios by synthetic destination (backend README, "Messaging") |
| Receipts | Platform-owned inbox matched inside each tenant's context; duplicates and conflicts recorded without overwriting (D-098 open) |
| Local administration | `smsctl` (development and test only): tenants, sender IDs, API keys, message traces. No public management endpoint |

**Engineering decisions recorded with this group** (within the approved scope; listed so they can be reviewed):

| # | Decision |
| - | -------- |
| G2-1 | **No cross-tenant processing.** The dispatcher works tenant by tenant in each tenant's transaction-local context. Receipts, which carry only a provider reference, are stored in the platform-owned `provider_receipts` table (no `tenant_id`, no RLS) and correlated per tenant through RLS-protected submission attempts. No role bypasses RLS |
| G2-2 | **API key format** `smsk_<tenant>_<key id>_<secret>`: the visible part names the tenant, so authentication sets the tenant context before the key lookup, which RLS therefore also protects |
| G2-3 | **Uncertain outcomes** (timeout, adapter failure, an acceptance without a provider reference, an attempt abandoned by a crashed dispatcher) become `submit_uncertain` and are never resubmitted or failed (D-095 interim rule). Only definite "not sent" outcomes are retried, with backoff, an attempt limit and a maximum message age |
| G2-4 | **Destinations:** Philippine mobile numbers only (`+639` and nine digits, D-043); others get `422 destination-not-supported` |
| G2-5 | **Messages of a pending or suspended tenant stay queued**; they are neither sent nor failed |
| G2-6 | **Segment limit and reporting window** come from the configured provider; both are unknown/disabled by default (no universal default, messaging reliability §5.3). The simulator's values are synthetic |
| G2-7 | **The simulator is refused in production**, and production has no default provider (S6, PG-6) |
| G2-8 | **Not implemented** (no decided values or features): rate limits (`429`), credit reservation and `402`, suppression lists, sender ID and API key management endpoints, webhooks, retention expiry |

**Out of scope (unchanged):** real SMPP or telco adapters, any SMPP library, real credentials or endpoints,
third-party aggregators, fallback or multi-provider routing, billing, pricing, production deployment, frontend
changes, Kafka, RabbitMQ and Redis.

## 20. Owner decisions — first working client portal (Phase 4 Group 3, 2026-11-27)

On 2026-11-27 the owner approved **Phase 4 Group 3**: the first working version of the client portal (sign in,
view the organization's messages, compose and submit one SMS, see its status and details), connected to the Group 2
messaging backend, as one Draft pull request. Before implementation the agent identified four decisions that
blocked a secure implementation; the owner chose the recommended option for each on 2026-11-27 (G3-1 to G3-3 and
G3-6). **No ADR status changed.**

**Owner decisions:**

| # | Decision |
| - | -------- |
| G3-1 | **Login directory — the first approved exception to the RLS catalog guard.** Signing in with only an email address and a password needs one lookup before any tenant is known. The platform-owned table `portal_login_directory` maps a normalized email address to its tenant and user and holds **nothing else** (columns `email`, `tenant_id`, `user_id`, `created_at`; a test enforces the list). Portal users, password hashes, roles, lockout state and sessions stay in tenant-owned tables under forced RLS and are read only inside the tenant's transaction-local context. An email address is unique across the platform. Recorded in `rlsguard.Exceptions`; `TestOnlyApprovedExceptions` allows exactly this one |
| G3-2 | **Passwords are hashed with Argon2id** (OWASP parameters: 19 MiB memory, 2 iterations, 1 lane; 16-byte salt; PHC string format), using `golang.org/x/crypto` v0.59.0 (maintained by the Go project, BSD-3-Clause; already present in the module graph indirectly). At most four hashes run at once. Resolves the "Argon2id (proposed)" item of the security baseline for portal users |
| G3-3 | **Account and session policy:** roles Owner and Sender may read and send, Viewer may only read (Owner management functions are not in this group); **no MFA for client users** in this group (MFA stays mandatory for internal admin accounts, D-021); sessions end after **30 minutes without a request**, **12 hours after sign-in**, at sign-out or on revocation; **five consecutive failed sign-ins lock the account for 15 minutes**; passwords have **at least 12 characters**; local provisioning through `smsctl` (development and test only) |
| G3-6 | **Frontend:** a session-authenticated portal API contract (`contracts/openapi/portal-api-v1.yaml`), Go server code generated with the existing oapi-codegen, TypeScript types generated with **`openapi-typescript` 7.13.0** (development dependency only, MIT, types only; it declares a peer range of TypeScript 5 and is verified to work with the pinned TypeScript 6.0.3), one typed API client in `src/lib/api/`, and **no router or data-fetching library** (a small History-API router). Supersedes F3 and F4 of §10 for the client portal |

**Engineering decisions recorded with this group** (within the approved scope; listed so they can be reviewed):

| # | Decision |
| - | -------- |
| G3-4 | **No self-registration, no email.** `smsctl portal-user create` generates a random password and prints it once, or reads one from standard input (`--password-stdin`), never from a command-line flag. `portal-user list`, `unlock` and `revoke-sessions` complete the local administration |
| G3-5 | **Session and CSRF design.** The session cookie `__Host-sms_session` is `HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/`; its value is `<tenant>.<session id>.<secret>` (the tenant part lets authentication set the tenant context first, like API keys, G2-2); only the SHA-256 hash of the 256-bit secret is stored. The CSRF token is derived from the secret (synchronizer token, not stored) and required in `X-CSRF-Token` on every state-changing request; sign-in accepts only `application/json`. Unknown addresses, wrong passwords and locked accounts get the same `401` after the same hashing work. The last-seen time is written at most once a minute. Sign-in and sign-out are logged with tenant and user IDs, never the email address or password |
| G3-7 | **One messaging engine.** Portal submissions go through `messaging.Service.Accept` with the same idempotency records (scope: organization + `create_message`), dispatcher, provider and status history as `POST /v1/messages`. The portal generates one idempotency key per intended send and reuses it on retries. The portal shows customer-visible statuses and history only, never provider details or the message text |
| G3-8 | **Narrowed frontend guardrails.** `fetch` is allowed only in `src/lib/api/client.ts`; the production CSP allows `connect-src 'self'`; the development proxy forwards `/portal` (never `/v1`); browser storage stays forbidden; tests keep the network guard and use an injected fake transport |
| G3-9 | **Not implemented** (out of scope or not decided): billing and cost estimates (the confirmation step says cost is not available), bulk sending, user and API key management, registration, password recovery, inbound SMS, webhooks, admin portal, analytics; per-IP sign-in rate limiting; an audit log table (S-8); a retention job for expired sessions (§10.8); serving the portal from a production host (D-145) |

**Out of scope (unchanged):** real SMPP or telco adapters, real credentials, third-party aggregators, billing,
pricing, production deployment, Kafka, RabbitMQ and Redis. The simulator remains the only provider.

## 21. Phase 4 Group 4 — enterprise client portal and API key management (2026-11-27)

On 2026-11-27 the owner approved **Phase 4 Group 4**: an enterprise-quality redesign of the client portal and
customer-facing API key management (list, create, revoke) for the public messaging API, as one Draft pull request.
No blocking decision was found: the existing approved decisions cover the authorization question. **No ADR status
changed.** G4-1 to G4-5 are the existing decisions applied and the engineering decisions made within the approved
scope, listed so they can be reviewed. G4-6 to G4-9 are **owner decisions of 2026-11-28** on the questions the
pull request left open.

| # | Decision |
| - | -------- |
| G4-1 | **Only owners manage API keys**, applying MVP-03 (§14: "Owner (manages users and API keys)"). The portal permission `api_keys:manage` belongs to the Owner role only; Sender and Viewer receive `403`. The tenant comes from the session; a key of another organization is reported as `404` |
| G4-2 | **One key service.** The portal endpoints (`GET`/`POST /portal/v1/api-keys`, `DELETE /portal/v1/api-keys/{id}`) call the same `apikey.Service` as `smsctl` and the public API's Bearer authentication, which is unchanged. Only the SHA-256 hash of a key's secret is stored; the full key is returned once, in the `201` response (`Cache-Control: no-store`), and never logged (creation and revocation are logged with tenant, user and key IDs). Revocation takes effect for the next public API request; revoking an already revoked key returns it unchanged. Key names are validated against the existing column constraint (1–100 characters, no control characters) |
| G4-3 | **No schema change.** The `api_keys` table has no last-used time, so the portal says that last use is not recorded rather than showing an invented value |
| G4-4 | **Design system extended, no UI library.** New semantic tokens (subtle surfaces and status tints, code-sample colours) with contrast tests; new shared primitives `Badge`, `Icon` (hand-drawn SVG line icons, decorative only), `Dialog` (native `<dialog>` with `showModal()`), and refined `Button` and `Card`. Navigation: sidebar on large screens, menu button below 1024 px; tables become stacked rows below 1280 px |
| G4-5 | **Not implemented** (out of scope): user management and invitations; MFA for client users; billing, pricing and costs; bulk sending; analytics. Last-used tracking, the audit log and key limits are decided in G4-6, G4-8 and G4-9 |

**Owner decisions (2026-11-28):**

| # | Decision |
| - | -------- |
| G4-6 | **API key last-used tracking — deferred** to a later group. When implemented, prefer **throttled** database updates (for example at most one write per key per interval, like the portal's last-seen time, G3-5) rather than a write on every public API request |
| G4-7 | **Password re-authentication before creating an API key — approved, required.** The signed-in owner re-enters their current password (`current_password` in `POST /portal/v1/api-keys`). Enforced by the backend (`portal.Service.Reauthenticate`), checked against the user's tenant-owned Argon2id credentials under the tenant context. Failed attempts count toward the existing sign-in lockout (five consecutive failures lock the account for 15 minutes, G3-3); while locked every attempt fails; a success clears the count. A wrong password or locked account receives `403` (`reauthentication-failed`), no key is created and nothing secret is returned. The password is never logged, stored or echoed; the frontend clears it after every attempt. The one-time display of a new key is unchanged |
| G4-8 | **Durable security audit log — required before production.** API key creation and revocation (with the other events of the security baseline, §12 of AGENTS.md) must be recorded as auditable security events in a durable, append-only audit trail. Ordinary application logs are **not** a substitute. The implementation (S-8) may follow in a subsequent group; until then the structured log lines (tenant, user and key IDs) remain operational logging only |
| G4-9 | **No fixed limit on API keys per organization** for now. No arbitrary limit is introduced; configurable limits are revisited when customer usage and operational requirements justify them |

**Out of scope (unchanged):** real SMPP or telco adapters, real credentials, third-party aggregators, billing,
pricing, production deployment, Kafka, RabbitMQ and Redis. The simulator remains the only provider.

---

## 22. Phase 4 Group 5 — enterprise client portal UI (2026-11-28)

On 2026-11-28, after Phase 4 Group 4 was merged, the owner approved **Phase 4 Group 5**: a refinement of the existing
client portal into an enterprise-grade SaaS console (application shell and navigation, page headers, typography,
spacing and surfaces, the messages list, message details, the compose and review flow, API key management, and
shared components and tokens), as one Draft pull request. It is a **frontend-only** group: routes, API contracts,
authentication, CSRF protection, role permissions, backend behaviour and database schemas are unchanged, and no
dependency or UI library is added. **No ADR status changed.** G5-1 to G5-5 are the engineering decisions made within
the approved scope, listed so they can be reviewed.

| # | Decision |
| - | -------- |
| G5-1 | **Tokens refined, not rebranded.** Cooler neutral surfaces and borders, a clearer primary blue, and navigation tokens (`nav-*`) for a dark sidebar, all `#rrggbb` with WCAG 2.2 AA contrast tests (4.5:1 text, 3:1 focus and boundaries), including a separate focus colour on the dark navigation. Still the light theme of owner decision F7; branding remains open |
| G5-2 | **Application shell.** A fixed dark sidebar from 1024 px (organization, navigation by permission, account and sign-out). Below 1024 px a top bar opens the same navigation in a modal panel on the native `<dialog>` (focus kept inside, Escape and outside click close it, focus returns to the menu button, closes after navigation). Pages use breadcrumbs instead of a back link |
| G5-3 | **Messages list density.** The status filter and refresh sit in a toolbar inside the table card, the loaded count and "Load more" in its footer. The table is used from 768 px (stacked rows below), with segments and last status update from 1280 px; the whole row opens the message (the message ID remains the row's link). No summary counts or charts are shown, because the API returns pages, not totals |
| G5-4 | **Details and compose.** Message details show a status panel (label, explanation, reason), a label–value list, a copy action for the message ID and a status history with status icons and the current status marked. Compose shows its two steps (compose, review and send) and the review includes the message text as entered; the idempotency, confirmation and error handling of Group 3 are unchanged |
| G5-5 | **Fixes found in browser checks.** After a key is revoked, focus moves to "Create API key" instead of being lost with the removed row button; table rows draw their own separators so that a row moved after a revoke cannot show a dark border; the API key permission and password re-authentication controls are grouped and labelled as before |

**Not implemented (out of scope, unchanged):** new features or endpoints, billing or cost display, analytics, user
management, admin portal, dark mode, new dependencies. G4-6 (last-used tracking) and G4-8 (durable audit log) remain
open (implemented in Phase 4 Group 6, §23).

---

## 23. Phase 4 Group 6 — security auditability and operational controls (2026-11-28)

On 2026-11-28, after Phase 4 Group 5 was merged, the owner approved **Phase 4 Group 6**: the outstanding security and
production-readiness requirements — a durable security audit log (G4-8), API key last-used tracking (G4-6) and per-IP
rate limiting of portal sign-in (G3-9) — with the database changes, tests and portal UI they need, as one Draft pull
request. Earlier decisions are not reopened: the account lockout (G3-3), password re-authentication (G4-7), the RLS
policy (RLS-2), role separation (RLS-4) and the one RLS guard exception (G3-1) are unchanged, and no RLS exception is
added. No dependency is added and Redis is not introduced. **No ADR status changed.** G6-1 to G6-9 are the
engineering decisions made within the approved scope, listed so they can be reviewed.

| # | Decision |
| - | -------- |
| G6-1 | **Two audit tables.** Events of an organization go to the tenant-owned `security_audit_events` (RLS enabled and forced, the approved policy). Events that identify no organization — a sign-in for an address that is not registered, malformed sign-in input, a rate-limited sign-in — go to the platform-owned `platform_security_events`, which has **no tenant column** (so the RLS guard needs no exception) and which the application role may insert into but **not read**. No platform-wide record is shown to any portal user and no internal operator role is introduced; database administrators read platform events until an approved admin function exists |
| G6-2 | **Append-only under the application's permissions.** `sms_app` has `INSERT` (and `SELECT` on its tenant's events) only — no `UPDATE`, `DELETE` or `TRUNCATE`; triggers also reject those statements by any role, including the table owner. Superusers, or the owner after disabling the triggers, can still alter rows: the log is **not** described as tamper-proof. Tamper evidence remains open (S-8) |
| G6-3 | **Same transaction.** API key creation and revocation, session creation (sign-in), sign-out, and each failed sign-in or re-authentication (with its failure count and any lock) are committed together with their audit event; when the event cannot be written the operation fails (`500`) instead of succeeding unaudited. Refusals by role are refused regardless, and a failure to record them is logged |
| G6-4 | **Events and contents.** Recorded: sign-in (success, failure, denied for an inactive organization), sign-out, account lock, API key creation (success, failed password confirmation, denied), revocation (success, denied), and refused API key list and audit log requests. Each event has a UUIDv7 ID, UTC time, tenant, actor type and ID, action, target, outcome, request ID, client IP, sanitized user agent and fixed non-secret details. Never passwords, tokens, API keys or hashes, authorization headers or message text; the address tried in a sign-in for an unregistered account is not stored. Ordinary message operations are not audited |
| G6-5 | **Owners read the audit log** (`audit_log:read`, Owner role only, as for API keys under MVP-03): `GET /portal/v1/audit-events` with action, outcome and time filters and cursor pages, and a read-only portal page. No export and no bulk operations. No automatic deletion: the **retention period remains an open decision** (S-4, §10.8) |
| G6-6 | **API key last use** (G4-6): after a key is authenticated **and authorized** for a public API request, `last_used_at` is written at most once per key per minute (a conditional update, safe across instances); the shown time can be up to a minute older than the latest request. Invalid, revoked or wrongly scoped requests never update it. A failure to record it does not fail the request |
| G6-7 | **Superseded by G6-11 (§23.1).** *Original:* **Per-source sign-in limit in PostgreSQL.** Default **50 attempts per source per 15 minutes** (`SIGNIN_RATE_LIMIT_MAX_ATTEMPTS`, `SIGNIN_RATE_LIMIT_WINDOW`); a source is an IPv4 address or an IPv6 `/64`. One atomic upsert per attempt, shared by all instances and surviving restarts; `429 too-many-sign-in-attempts` with `Retry-After`, before any credential check, so it never touches an account's lockout and reveals nothing about accounts. Ended windows are deleted every 5 minutes. Only the first refusal per source and window is audited |
| G6-8 | **Client IP.** The direct peer address, unless the peer is a configured trusted proxy (`TRUSTED_PROXIES`, none by default); then `X-Forwarded-For` is read right to left, skipping trusted proxies. Other forwarding headers are ignored. **A production deployment behind a load balancer must configure it** (hosting is undecided, D-145) |
| G6-9 | **Contract changes (portal API only, additive).** New `GET /portal/v1/audit-events` and schemas, permission `audit_log:read`, `ApiKey.last_used_at` (nullable, required), and `429` on sign-in. The public API is unchanged |

### 23.1 Security review remediation (2026-11-28)

On 2026-11-28 an independent security review of the Draft PR found: the Local Stack CI check expected a stale
migration version (B1); a signed-in Sender or Viewer could write one audit event per refused request without limit
(B2); the account lock was stored with the outcome `success` and relabelled "Locked" by the portal (B3); every
attempt on a locked account and every unknown-address sign-in wrote an event, and IPv6 address rotation escaped the
per-/64 limit (N1); 50 attempts per address and 15 minutes, counting successes, blocked shared addresses (N2); an
unset `TRUSTED_PROXIES` behind a load balancer was accepted silently in production (N3); combinations of broad
prefixes could trust every address (N4); the application supplied the audit time (back-dating possible); the
migration altered `api_keys` without `lock_timeout`; and `smsctl` user administration was not audited. The owner
authorized the remediation below (G6-10 to G6-18 are **owner decisions**; G6-19 and G6-20 record a requirement and
the contract changes). G6-7 is **superseded** by G6-11; G6-2, G6-4 and G6-8 are amended by G6-13 to G6-16.

| # | Decision |
| - | -------- |
| G6-10 | **Account lockout unchanged:** five failed attempts per account lock it for 15 minutes (G3-3). Nothing below weakens it |
| G6-11 | **Layered sign-in limits (supersedes G6-7).** (1) Failed-attempt budgets per IPv4 `/32` (100), IPv6 `/64` (100) and IPv6 `/48` aggregate (500) per 15 minutes; each attempt reserves a slot in every budget of its source atomically before the password is checked, and a successful sign-in refunds **only its own** slot, so earlier failures stay counted. (2) An all-attempt token bucket per IPv4 address or IPv6 `/64`: 10 requests per second, burst 100. Both live in PostgreSQL (atomic upserts; correct across instances and restarts). All values are initial, configurable defaults, not hard-coded |
| G6-12 | **Bounded Argon2 concurrency.** Password hashing runs with a configured concurrency, wait queue and maximum wait; beyond them `503 service-busy` with `Retry-After`, without checking the password and refunding the attempt's slot. Initial defaults (4, 32, 1 s) were measured on the development container only; measuring them on the production hardware is a production gate (S-12) |
| G6-13 | **Account lock outcome `enforced`.** `portal.account_locked` is stored with the outcome `enforced` (a database check makes `enforced` the outcome of this action and of nothing else); the API contract, the generated types and the portal filters and badges show the stored value; the portal's "Locked" override is removed |
| G6-14 | **Deduplicated refusals.** A refused Sender or Viewer request is recorded at most once per actor, action and five-minute interval; an attempt on a locked account at most once per account, action and lock. A unique `(tenant_id, dedup_key)` index and `INSERT … ON CONFLICT DO NOTHING`: no existing event is modified and no auxiliary record exists |
| G6-15 | **Trusted-proxy policy (amends G6-8).** In production an unset or empty `TRUSTED_PROXIES` prevents the API from starting; `none` declares that there is no proxy; otherwise the proxies' actual addresses or CIDRs. Forwarded headers are read only when the direct peer is a configured proxy. Prefixes broader than an IPv4 `/8` or an IPv6 `/32` are refused unless `TRUSTED_PROXIES_ALLOW_BROAD_RANGES=true` (startup warning); malformed entries, and entries that together cover a whole address family, are always refused |
| G6-16 | **Database-assigned audit identity and time (amends G6-4).** PostgreSQL assigns each event's `id` and `occurred_at`; the application role has no `INSERT` privilege on them, so events cannot be back-dated, collide with or overwrite existing ones. UTC throughout |
| G6-17 | **`smsctl` user administration audited.** Creating a portal user, clearing a lockout and revoking a user's sessions record `portal_user.create`, `portal_user.unlock` and `portal_user.sessions_revoke` (system actor, `via: smsctl`) in the same transaction as the change, as `sms_app` inside the tenant's context: role separation, RLS and the platform-event restrictions are unchanged. Tenant registry commands remain unaudited (platform-level; no platform audit design yet) |
| G6-18 | **Wording (amends G6-2).** The portal and the contract say that application permissions and triggers prevent ordinary application modification, and that a database superuser can still alter records; nothing describes the log as tamper-proof. Platform-wide event visibility (G6-1) and the open retention period (S-4) are unchanged; no retention period or automatic deletion is introduced |
| G6-19 | **Production requirement:** an external immutable audit export or externally anchored integrity evidence (security baseline S-8). An internal PostgreSQL hash chain is not claimed to protect against a database superuser |
| G6-20 | **Engineering corrections and contract changes.** The migration sets `lock_timeout` (5 s; tested); the local stack check derives the expected migration versions from the migration files and checks `migrate status`. Portal API contract: `AuditOutcome` gains `enforced` (a stored outcome changes from `success` to `enforced` for one action — the portal API is not yet published, and the Group 6 PR is unmerged, so no client depends on the old value); `AuditAction` gains the three `portal_user.*` actions; `AuditDetails` gains `dedup_interval_seconds`; sign-in and API key creation gain `503 service-busy`. The public API is unchanged |

### 23.2 Final remediation (2026-11-28)

The final review of commit `761487a` confirmed one defect. The rate-limit cleanup was one `DELETE` that locked
expired rows in table order, and it could deadlock with a sign-in reservation, which locks an IPv6 `/48` budget
before its `/64`. It was reproduced in a throwaway database. The review also found gaps: cleanup failures had no
metric, the token-bucket description in the PR was inaccurate, `smsctl sender-id approve` was not audited, and the
authentication-availability and monitoring requirements were not written down.

The owner authorized the remediation below on 2026-11-28, and on the same day **approved** it as implemented in
commit `e388f55` (PR #23). G6-21 to G6-25 are **owner decisions**:
- G6-21, G6-23, G6-24 and G6-25 follow the owner's instructions;
- the cleanup defaults in G6-21, the handling of empty budgets in G6-22, and the sender ID audit's visibility and
  actor in G6-25 were proposed in the implementation and then approved by the owner.

The approvals are for the development stage. The production requirements they leave open (S-12, S-13, S-14) stay
open. No rate-limit threshold changes.

| # | Decision |
| - | -------- |
| G6-21 | **Cleanup without lock waits.** Cleanup deletes bounded batches whose rows are chosen with `FOR UPDATE SKIP LOCKED`, so it never waits for a row a sign-in (or another instance's cleanup) holds and cannot deadlock with a sign-in. The sign-in lock order (`/48` before `/64`) is unchanged. Each batch is its own transaction. **Approved cleanup defaults (owner, 2026-11-28):** 1,000 rows per batch, at most 50 batches per table per cycle, a 10 s batch timeout and a 60 s cycle timeout (constants, not configuration). A cycle runs at process start and then every minute. A batch is chosen through the `window_start_at` / `refilled_at` index and deleted through the primary key. The two tables are cleaned independently. Correctness never depends on cleanup. Regression tests drive the original interaction step by step, synchronized on PostgreSQL lock waits; a control test shows the former statement deadlocks |
| G6-22 | **Empty budgets stay until their window ends.** The `OR failure_count = 0` predicate, which forced a full scan, is removed. It is not split into a second query, because that would need an index on the counter that every reservation and refund changes (no HOT updates). An empty budget behaves like an absent one. **Approved by the owner on 2026-11-28** |
| G6-23 | **Cleanup metrics and monitoring requirements.** `sms_signin_limit_cleanup_runs_total{result}`, `_incomplete_runs_total`, `_duration_seconds`, `_deleted_rows_total{table}` and `_last_success_timestamp_seconds`, with no address, user or tenant labels. A failed cycle never moves the last-success time. The alert conditions production monitoring must configure, and the monitoring not yet implemented, are in security baseline §9.1 (S-13) |
| G6-24 | **Authentication availability is a production gate.** Valid-account sign-ins refund their failure slots and can saturate the shared hashing queue from several sources. Production requirements (S-12): Argon2 throughput measured on production hardware; database-pool contention tested during sign-in floods; an aggregate all-attempt limit per IPv6 `/48` evaluated; fair or per-source hashing admission evaluated; edge rate limiting or a WAF before public deployment; 429, 503 and hashing-queue monitoring. No new threshold without a measured rationale and owner approval |
| G6-25 | **Sender ID approval audited; platform administration audit is a gate.** `smsctl sender-id approve` (and `bootstrap`) records `sender_id.approve` in the organization's log in the same transaction as the approval, as `sms_app` in the tenant's context. The actor is `system`, with `details.sender_id` and `via: smsctl`; no operator identity is invented. A repeated approval records nothing. Contract: `AuditAction` gains `sender_id.approve` and `AuditDetails` gains `sender_id` (additive). **Approved by the owner on 2026-11-28:** sender ID approvals are recorded in the tenant audit log, visible to organization Owners, and the `system` actor attribution through `smsctl` is acceptable for this development stage. **Production requirement (S-14):** human operator attribution remains required before production. Tenant creation, activation, suspension and reactivation remain unaudited until a platform administration audit design is approved (owner: the admin portal / platform administration group) |

**Open (owner decisions or later groups):** audit retention period and expiry (S-4); the external immutable audit
export (S-8, G6-19); edge rate limiting and production capacity measurements (S-12, G6-24); production monitoring
and alerting (S-13, G6-23); the platform administration audit (S-14, G6-25); an internal, MFA-protected view of platform security events (admin portal, D-021); rate limits of the
public API per tenant and key (security baseline §7); trusted-proxy configuration of the production hosting
(D-145). **Out of scope (unchanged):** real SMPP or telco adapters, billing, pricing, user management, admin portal,
Kafka, RabbitMQ and Redis.

## 24. Phase 4 Group 7 — public API protection, quota enforcement and usage metering (2026-11-28)

On 2026-11-28, after Phase 4 Group 6 was merged (PR #23), the owner reviewed the Group 7 proposal and approved
**Phase 4 Group 7**: per-organization and per-API-key request-rate limits of the public API, configurable
organization usage quotas, and durable usage metering of accepted messages, with the database changes, contracts,
tests and a read-only portal usage page they need, as one Draft pull request. G7-1 to G7-14 are **owner decisions**
(approved policies). G7-15 to G7-25 are the engineering decisions made within the approved scope, listed so they can
be reviewed. On 2026-11-28 the owner also reviewed the three decisions left open by the first implementation and
approved them: G7-20 (a message larger than a quota, with a machine-readable reason), G7-25 (the two database
functions, with conditions) and G7-26 (unauthenticated requests left to edge protection in this group); G7-27 records
the load-test configuration the owner asked to be stated. Earlier decisions are not reopened: idempotency (ADR-0018, D-094a–e), the RLS policy (RLS-2), role
separation (RLS-4), the sign-in limits (G6-11) and the account lockout (G3-3) are unchanged, and no RLS exception is
added. No dependency is added and Redis is not introduced. **No ADR status changed.**

**Development defaults, not production values.** The rate-limit values below are the approved defaults of this
development-stage, simulator-only platform. They were not derived from measured traffic, contracted telco throughput
(D-101) or customer agreements. Reviewing them against measured production traffic and capacity is a production
requirement (security baseline S-15). Usage records are **operational metering**, not financial records: accepted
messages and segments are not delivered messages and are not described as chargeable; billing, pricing, credit and
refunds remain out of scope (ADR-0019, D-080, D-162).

| # | Decision |
| - | -------- |
| G7-1 | **Request-rate buckets.** Token buckets in PostgreSQL, shared by every API instance. **Organization:** submit 20 requests per second, capacity 100; read 20 per second, capacity 100. **API key:** submit 10 per second, capacity 50; read 10 per second, capacity 50. Every organization and every key has independent submit and read buckets; the organization buckets are shared by all of its keys, so more keys do not raise the organization's limit. New organizations and new keys get these defaults |
| G7-2 | **Order and atomicity.** Every `/v1` request is authenticated and authorized first, then rate-limited, before the request body is read (`POST` uses the submit buckets, `GET` the read buckets). A request must be allowed by both its key bucket and its organization bucket; the tokens are taken in one transaction, and if either bucket refuses, neither loses a token. Revoked, invalid, suspended or wrongly scoped requests are refused before the buckets and consume nothing |
| G7-3 | **Portal.** Portal reads use no public API bucket. A portal message submission takes a token from the organization's submit bucket (the same row the public API uses) and from no key bucket, so the organization's submission limit cannot be bypassed through the portal |
| G7-4 | **`429 rate-limited`.** `Retry-After` is the time until both required buckets would accept the request, in whole seconds rounded up (at least 1). The response does not say which limit was exceeded. No `RateLimit-*` headers on successful responses |
| G7-5 | **Rate-limit policy administration.** Organization and API key limits are changed with `smsctl` and recorded in the organization's audit log (system actor, `via: smsctl`; G6-25 actor semantics). Values are validated: whole requests per second and capacities of at least 1 and within fixed upper bounds; there is no unlimited value |
| G7-6 | **Usage records.** Every newly accepted message, whether or not a quota is configured, gets one durable usage record: organization, message ID, API key ID or portal user ID, channel (`api` or `portal`), acceptance time and its `Asia/Manila` date, encoding and segment count (copied from the message, which uses the one shared segmentation function), the SHA-256 of the idempotency scope and key (never the raw key), and the request ID. Unique per organization and message. Never an API key, its hash, or message text |
| G7-7 | **Same transaction.** The usage record and the usage counters are written in the transaction that stores the message, its body, dispatch job, status history and idempotency record. A rejected request or a rolled-back transaction leaves no usage. An accepted message stays recorded when it later fails, expires, is rejected by the provider or has an uncertain submission outcome; nothing is refunded or reversed |
| G7-8 | **Quotas.** Organization quotas on **accepted messages** and **accepted segments**, each with an optional **daily** and an optional **monthly** limit, in any combination; calendar days and months in `Asia/Manila`. No per-key quota. **Default for all new and existing organizations: no quota.** Usage is counted while no quota is set, so a quota introduced during a period applies to all usage since the period started |
| G7-9 | **Enforcement.** The counters are updated atomically in the acceptance transaction; concurrent requests never exceed a configured quota. A message that would exceed any configured quota is refused entirely: no message, no idempotency record, no usage record, no dispatch job, no counter change. No overage, notifications, refunds or credit behaviour |
| G7-10 | **`429 quota-exceeded`.** A separate problem type from `rate-limited`, for the public API and the portal. `Retry-After` is the time until every exceeded quota's period has reset (the latest of them), except for a message larger than a quota (G7-20). HTTP `402` is not used (it remains reserved for insufficient credit) |
| G7-11 | **Idempotency first.** An existing idempotency record is found before any quota check: a replay returns the original result and creates no usage record, counter change or dispatch job. Request-rate limits apply to replays. A quota refusal stores no idempotency key, so the client can retry with the same key later |
| G7-12 | **Portal usage page.** A read-only page for all three roles (permission `usage:read`): accepted messages and segments by day and month, the configured quotas and their use, and the recent history. Only the caller's own organization. No prices, balances, provider costs or delivery statistics |
| G7-13 | **Retention and cleanup.** Usage records have their own retention class, **usage metering**; no automatic deletion until a retention period is approved (§10.8, S-4). Rate-limit buckets are temporary and deleted in bounded batches with the Group 6 cleanup pattern; quota counters are kept only for the periods needed to enforce quotas and reconcile usage (G7-22) |
| G7-14 | **Audit.** Changes of organization and API key rate-limit policies and of organization quotas are recorded in the organization's audit log in the same transaction as the change. No human operator identity is invented; human attribution stays a production requirement (S-14) |
| G7-15 | **Policies stored in PostgreSQL.** An override row per organization or key and operation; the approved defaults are code constants used when there is no row, so every API instance applies the same policy (no per-instance environment variables). `smsctl rate-limit reset` deletes an override, returning to the default |
| G7-16 | **Validation bounds.** Rate 1 to 10,000 requests per second; capacity 1 to 100,000 tokens. Quotas: a whole number from 1 to 1,000,000,000,000, or the explicit word `none` to remove it |
| G7-17 | **Bucket transaction.** The key bucket is locked before the organization bucket (portal submissions take only the organization bucket, so the lock order is the same everywhere), by one call of the database function `take_rate_tokens` (G7-25); a token is taken from each only if both have one, and a refusal changes nothing. `synchronous_commit` is off for this transaction only (a crash can lose at most a fraction of a second of token use, never usage or messages). A lock wait over 1 s returns `503` with `Retry-After: 1` (`about:blank` in the public API, as its contract defines for `503`; `service-unavailable` in the portal API) |
| G7-18 | **Clocks.** Buckets use the API instance's clock (as in Group 6; the refill time never moves backwards). Usage periods use the message's acceptance time, which PostgreSQL assigns, so records and counters always agree |
| G7-19 | **Counters.** One counter row per organization per `Asia/Manila` day and per month, updated last in the acceptance transaction (day before month) to keep the row locks short, together with the usage record, by one call of `record_message_usage` (G7-25), which also returns the quotas. The application checks the new totals against them and rolls the whole transaction back when any quota would be exceeded. A wait of more than 2 s for a counter lock returns `503` with `Retry-After: 1` (not `409`) |
| G7-20 | **A message larger than a quota** (*owner decision, 2026-11-28*). `429 quota-exceeded` carries a machine-readable `reason` member that tells the two cases apart, in the public API and the portal API: **`quota_exhausted`** — the usage already counted in the current period leaves no room for the message; `Retry-After` is the time until every exceeded quota's period has reset. **`message_exceeds_quota`** — the message alone is larger than a configured quota (for example 3 segments against a daily segment quota of 2), so it cannot fit even after the period resets; **no** `Retry-After`. When both apply at once (one quota exhausted, another smaller than the message), the reason is `message_exceeds_quota`, because waiting cannot help. Nothing is stored in either case. Covered by unit, service, HTTP and contract tests |
| G7-21 | **Metrics.** Refusals by operation, channel and layer, quota refusals by channel, and cleanup runs; no tenant, key or user labels |
| G7-22 | **Counter retention.** Day counters are kept for 92 days and month counters for 13 months (the portal shows the last 31 days and 12 months). Older rows are deleted in bounded batches. Usage records keep all history, so any counter can be recomputed from them |
| G7-23 | **Cleanup.** Every 5 minutes, per organization, in batches of 1,000 rows chosen with `FOR UPDATE SKIP LOCKED` (never waiting for a row an acceptance or a request holds, so cleanup cannot deadlock with either). A bucket is deleted when it has refilled completely under the policy it last used, or when its key is revoked. Bounded per cycle; an incomplete cycle is reported to the metrics |
| G7-24 | **Contract changes (additive).** Public API: `429` documents `rate-limited` and `quota-exceeded` with examples and `Retry-After` semantics, and the optional problem member `reason` (`quota_exhausted`, `message_exceeds_quota`; G7-20) in both APIs; `503` on `POST /v1/messages` for limit contention. Portal API: `GET /portal/v1/usage`, permission `usage:read`, `429` and `503` on `POST /portal/v1/messages`, and the `rate_limit.update`, `rate_limit.reset` and `quota.update` audit actions with their details |
| G7-25 | **Two database functions on the hot paths** (*owner decision, 2026-11-28, with conditions*). `take_rate_tokens` and `record_message_usage` (PL/pgSQL) each replace several statements with one call. Conditions, all met and tested: declared **`SECURITY INVOKER`** (no `SECURITY DEFINER` function exists in the schema); they run with the application role's existing privileges (owned by `sms_migrator`; `EXECUTE` revoked from `PUBLIC` and granted to `sms_app` only; no new table grant); their only function-level setting is a fixed `search_path`, so they cannot change `row_security` or the role; forced row-level security and tenant isolation apply to every statement inside them (a call without a tenant context, or for another tenant, is refused); the counter row locks they take are held until the acceptance transaction ends, so they are still held while Go makes the quota decision; and a quota refusal rolls back the whole transaction: message, body, status history, idempotency record, dispatch job, usage record and both counters. They fix the lock order. Measured effect: about 10 % more submissions per second for one organization (G7-27) |
| G7-26 | **Unauthenticated requests** (*owner decision, 2026-11-28, for this development group*). Requests with a missing, malformed, unknown or revoked API key are refused with `401` before any bucket and are not rate-limited by the application; no application-level per-source limiter is added to the public API in this group. Before production they are bounded by edge rate limiting or a WAF (S-12), and **the API origin must not be publicly reachable in any way that bypasses those edge controls** (for example a directly reachable origin address or port, or a second unprotected hostname) |
| G7-27 | **Load-test configuration** (development container, 4 vCPUs, two API instances, one PostgreSQL 18.7; synthetic data; not production capacity). **(1) Effective throughput under the approved defaults** (organization 20/s, capacity 100; key 10/s, capacity 50; two keys per organization; no quota): one organization accepted 498 messages in 20 s (bound 100 + 20 × 20 = 500), 16 organizations 7,870 (each at most 500; one started with a bucket emptied by the previous run); all other requests `429 rate-limited` with `Retry-After: 1`; the earlier 10 s run with four keys accepted 299 (bound 300). **(2) Data-path throughput with the limits raised** to the maximum (organization and key, submit and read, 10,000/s and capacity 100,000, set with `smsctl rate-limit set`; no quota), to isolate metering and per-organization row contention: one organization 586–736 accepted/s, 16 organizations 829–906/s (three 20 s runs each, 32 workers); reads 973–1,193/s; the same workload before Group 7: 1,342/s and 1,423/s, reads 2,666/s. The one-organization case concentrates its key buckets, its organization bucket and its day and month counter rows; the difference to 16 organizations (11–35 % between paired runs) is that combined per-organization serialization, not the counters alone. Afterwards, messages, usage records, day counters, month counters and recorded segments agreed exactly (101,610). The quota-boundary run raised the limits the same way and set a daily quota of 800: exactly 800 messages were stored. **(3) Production capacity is unverified** (S-15); the approved defaults were not changed for the benchmarks |

**Production requirements (open):** the rate-limit defaults reviewed against measured traffic and capacity, with no
new value without a measured rationale and owner approval; the per-organization counter contention measured on the
production database (S-15); monitoring and alerting of refusals, contention and cleanup (S-13); edge rate limiting
or a WAF before public deployment, also for unauthenticated requests, which the application limits do not cover, with
no public route to the API origin that bypasses them (S-12, G7-26);
human operator attribution of policy changes (S-14); a retention period for usage records (S-4); reconciliation
against actual telco usage records before production traffic (PG-3). **Out of scope (unchanged):** billing, wallets,
credit balances, pricing plans, invoices and payments, provider costs, real telco adapters, per-key quotas, an admin
portal, Redis and Kafka.

## 25. Phase 4 Group 8 — platform administration foundation (2026-11-29)

On 2026-11-29, after Phase 4 Group 7 was merged (PR #24, `3a9d104`), the owner formally approved **Phase 4
Group 8: Platform Administration Foundation**. G8-1 to G8-9 (the approved scope) and G8-10 (the exclusions) are
**owner decisions**. The owner also instructed that the group's authorization and design decisions be prepared
first and that **the group is not implemented yet**: implementation starts only after the owner approves the design
decisions listed in §25.2, which are **proposals** until then.

The group implements MVP-01 (admin-controlled tenant onboarding) and MVP-04 (internal Super Admin, Operations and
Finance roles with mandatory MFA, D-021) of the approved MVP scope (§14), and the admin application foreseen by
D-091 and ADR-0013 (§10). It adds no product scope beyond them: MVP-01 and MVP-04 remain *owner-approved, pending
partner ratification* (§17.2), and nothing here records a partner approval. **No ADR status changed.**

### 25.1 Approved scope and exclusions (owner decisions)

| # | Decision |
| - | -------- |
| G8-1 | **Separate internal administrator identity.** Internal administrators are a separate identity population from client portal users and API keys |
| G8-2 | **Mandatory MFA for all human administrators** (D-021, MVP-04) |
| G8-3 | **Admin RBAC** with the roles **Super Admin**, **Operations** and **Finance** (MVP-04) |
| G8-4 | **Separate admin sessions and authorization**, independent of the client portal's sessions and permissions |
| G8-5 | **A new `frontend/apps/admin-portal` application**, sharing `packages/ui` (D-091, ADR-0013) |
| G8-6 | **Tenant creation, activation, suspension and reactivation** by administrators (MVP-01) |
| G8-7 | **Platform administration audit logging with authenticated human attribution** (S-14, G6-25) |
| G8-8 | **Administrative workflows for sender ID approvals and for rate-limit and quota policies** (G6-25, G7-5, G7-14) |
| G8-9 | **Appropriately restricted access to platform security events** (G6-1, §23 open items) |
| G8-10 | **Out of scope:** cross-tenant access to customer message contents; customer impersonation; billing, wallet and credit management; client Owner user-management workflows (MVP-03 in the portal); real telco adapter implementation; new messaging channels. The standing exclusions remain: SMPP, real telco credentials, third-party and fallback routing, pricing, Kafka, RabbitMQ, Redis and ClickHouse |

**Earlier decisions not reopened:** role separation and the platform-owned tenant registry (RLS-4, G1-4 to G1-6), forced RLS on
tenant-owned control-plane tables with the approved policy (RLS-1, RLS-2), no blanket `BYPASSRLS` (G1-9), the one
RLS guard exception (G3-1), client portal sessions, passwords and lockout (G3-2, G3-3, G3-5), re-authentication
before API key creation (G4-7), the tenant audit log's append-only rules, database-assigned identity and time and
same-transaction writes (G6-2, G6-3, G6-16), the sign-in limits (G6-11, G6-12), the rate-limit and quota policies
and their validation bounds (G7-1 to G7-27), and the simulator-only rule (§15). G6-1's statement that platform
security events are not readable by the application, and G6-25's `system` actor for `smsctl`, stay in force until
the design decisions that replace them (DG-4, DG-5) are approved and implemented.

### 25.2 Design decisions pending owner approval

The design of the group is proposed in [platform administration design](../architecture/platform-administration-design.md)
as ten decision groups, in four review batches (DG-10 was added by G8-25). Each is recorded here as a G8 owner
decision when the owner approves it. **All of them were approved by 2026-12-10** (§25.10), with the implementation plan (G8-85).

| Batch | Decision group | Prerequisite it closes or advances | Status |
| ----- | -------------- | ---------------------------------- | ------ |
| 1 | DG-1 Admin RBAC permission matrix | S-2 ("before identity implementation") | **Approved 2026-11-29, with additions** (G8-11 to G8-17, G8-23; §25.3) |
| 1 | DG-7 Admin backend deployment and route separation | ADR-0009 (Proposed), §6.2 | **Approved 2026-11-29, with adjustments** (G8-18 to G8-22; §25.3) |
| 2 | DG-2 TOTP MFA, recovery codes and account recovery | S-3, D-021 | **Approved 2026-11-29, with adjustments** (G8-26 to G8-32; §25.4) |
| 2 | DG-3 Admin session lifetimes, step-up authentication and CSRF | S-3 | **Approved 2026-11-29, with adjustments** (G8-33 to G8-39; §25.4) |
| 2 | DG-8 First Super Admin bootstrap and administrator invitations | S-14 (attribution), G8-13 | **Approved 2026-11-29, with adjustments** (G8-40 to G8-46; §25.4) |
| 2 | DG-3.7 Admin sign-in throttling: design and values (required by G8-38) | S-3, S-12, S-13 | **Approved 2026-11-29** (G8-47; §25.5) |
| 2 | DG-8.3 Restricted bootstrap privilege (required by G8-42) | G8-19, S-14 | **Approved 2026-11-29** (G8-48; §25.5) |
| 2 | DG-8.5 Two-Super-Admin enforcement (G8-45) | G8-17 | **Approved 2026-11-29** (G8-49; §25.5) |
| 3 | Owner corrections to Batch 3 (source IP masking, S-8 attestation, normalization, sharing registry) | S-8, D-022 | **Approved 2026-11-29** (G8-76 to G8-79; §25.8) |
| 4 | QR-code library for local enrolment (G8-30) | `AGENTS.md` §2 rule 5 | **`uqr@0.1.3` approved 2026-11-29, subject to source review and exact-version pinning** (G8-50); not installed |
| 3 | DG-4 Platform audit schema, ownership, writer and reader permissions, atomicity | S-14, S-8 | **Approved 2026-11-29** (G8-51 to G8-56; §25.6) |
| 3 | DG-5 Platform security-event access | G6-1, D-021 | **Approved 2026-11-29** (G8-57; §25.6) |
| 3 | DG-6 Cross-tenant access boundaries under RLS-3 | RLS-3, G1-9 | **Approved 2026-11-29** (G8-58 to G8-61; §25.6) |
| 3 | DG-10 Sender ID lifecycle design (added by G8-25) | D-022, S-7, G6-25 | **Approved 2026-11-29, with the owner's sharing rule** (G8-62 to G8-71; §25.6) |
| 3 | Batch 3 closure: TD-1, TD-3 to TD-5, TD-7, TD-8, TD-11 to TD-17, G8-H1, attestation ([closure specification](../architecture/platform-administration-batch3-closure.md)), and its review against Groups 9 to 14 | S-8, D-022, G8-24 | **Approved 2026-12-10** (G8-82, G8-83; §25.10) |
| 4 | DG-9 Frontend architecture and dependency choices | ADR-0013, D-140 | **Approved 2026-12-10** (G8-84; §25.10) |

**Production requirements unchanged by this authorization:** the external immutable audit export (S-8, G6-19),
retention periods (S-4), edge rate limiting or a WAF (S-12), monitoring and alerting (S-13), the public API limits
in production (S-15), secret management (S-6) and the penetration test (S-10), which must include the admin
application.

### 25.3 Batch 1 owner decisions and scope additions (2026-11-29)

On 2026-11-29 the owner approved decision groups DG-1 and DG-7 of the
[platform administration design](../architecture/platform-administration-design.md), with the additions and
adjustments below, and three scope decisions. G8-11 to G8-25 are **owner decisions**. G8-8 is **amended** by G8-25
(the sender ID workflow is wider than an approval). DG-2 to DG-6, DG-8, DG-9 and DG-10 remain proposals.

| # | Decision |
| - | -------- |
| G8-11 | **Admin role model (DG-1).** Each administrator has exactly **one fixed role**: Super Admin, Operations or Finance. **Deny by default**; **no custom roles** initially; the role-to-permission mapping is fixed in code. Client users and internal administrators remain **separate identity populations**: an administrator cannot use the client portal or API keys, and a client user cannot use the admin application |
| G8-12 | **Permission matrix (DG-1.3), as proposed.** Super Admin: every permission. Operations: `tenants:read`, `tenants:create`, `tenants:change_status`, `sender_ids:read`, `sender_ids:approve`, `rate_limits:read`, `rate_limits:manage`, `quotas:read`, `quotas:manage`, `security_events:read`. Finance: `tenants:read`, `quotas:read`. Super Admin only: `platform_audit:read`, `admin_users:read`, `admin_users:manage`. Each admin operation declares exactly one permission. Permission names for the sender ID lifecycle (G8-25) are set in DG-10 |
| G8-13 | **Administrator management by Super Admin.** Only a Super Admin manages internal administrators: invitations, creation, disabling and re-enabling, role assignments, MFA resets and session revocation (`admin_users:manage`) |
| G8-14 | **Fresh MFA verification** is required for these sensitive actions at least: role changes, MFA resets, tenant suspension and reactivation, sender ID approval and revocation, and rate-limit and quota changes. The exact mechanism and any further actions are proposed in DG-3 |
| G8-15 | **Reasons.** Sensitive actions require an appropriate reason, in particular tenant suspension and sender ID rejection and revocation. The reason is recorded with the action. Its length, visibility and storage are proposed in DG-4 and DG-10 |
| G8-16 | **Session revocation.** Disabling an administrator, changing their role or resetting their MFA revokes all of that administrator's existing sessions |
| G8-17 | **Last active Super Admin.** The last active Super Admin cannot be disabled or demoted, and the check is safe against concurrent operations. Administrators cannot change their own role, disable themselves or reset their own MFA (DG-1.4) |
| G8-18 | **Separate executable and routes (DG-7.1, DG-7.2).** A separate `cmd/admin` executable in the existing Go module serves the admin API under `/admin/v1`, with its own contract (`contracts/openapi/admin-api-v1.yaml`). The public API executable (`cmd/api`) must not mount admin routes. Admin code lives in its own module (`internal/admin`) and uses other modules only through their Go APIs (DG-7.5) |
| G8-19 | **`sms_admin` database role and pool (DG-7.3).** The admin executable connects as a separate role, `sms_admin`, with its own credentials and connection pool. It is not a superuser, has `NOBYPASSRLS` and owns no application table; it holds no unrestricted access to customer data and no migration credentials. Every tenant-specific operation establishes the tenant context (`InTenantTx`) and is subject to the existing RLS policies. Its exact grants are proposed in DG-4, DG-5, DG-6 and DG-10 |
| G8-20 | **Origins (DG-7.4, adjusted).** The admin and client applications use **separate origins**. The admin frontend and the admin API are preferably served through the **same origin by a reverse proxy** (static admin application at the root, `/admin/v1` forwarded to `cmd/admin`); in development the admin dev server proxies `/admin/v1` |
| G8-21 | **Production access layer (DG-7.4, adjusted).** Production administrator access is protected by a **trusted access layer**, such as a VPN or an identity-aware proxy, in front of the admin origin. The design does **not** assume that administrators have fixed IP addresses. The access layer does not replace the application's own sign-in and MFA |
| G8-22 | **No further approval implied.** DG-7 does not approve ADR-0009 and does not require a separate database server |
| G8-23 | **Internal administrator management is in scope of Group 8**, restricted to Super Admin (G8-13). Client Owner management of customer users remains **out of scope** (G8-10) |
| G8-24 | **S-8 remains a production prerequisite.** Group 8 may be developed and tested in non-production environments, but **production admin functionality must not be enabled until the external immutable audit export (S-8, G6-19) is operational and verified**. The platform administration audit is designed to support that export (DG-4) |
| G8-25 | **Sender ID lifecycle (amends G8-8).** (1) A customer submits a sender ID request through the client portal; (2) the request enters a pending-review queue; (3) Operations or a Super Admin approves or rejects it; (4) a rejection requires a reason; (5) an approved sender ID can be suspended or revoked, with a recorded reason; (6) every transition is audited with the authenticated administrator's identity and its time. **No carrier-specific documentary requirements are invented**: they depend on actual partner agreements (D-022, `AGENTS.md` §2 rule 4). The design is proposed in DG-10 |

### 25.4 Batch 2 owner decisions (2026-11-29)

On 2026-11-29 the owner approved decision groups DG-2, DG-3 and DG-8 of the
[platform administration design](../architecture/platform-administration-design.md) with the adjustments below.
G8-26 to G8-46 are **owner decisions**. Where a decision changes the proposal (recovery-code entropy, QR enrolment,
key versions, the lockout, the setup-link lifetime, the bootstrap credentials and attribution, two Super Admins), the
decision here wins. G8-37 extends G8-14. Two follow-up designs are required by these decisions and are **not yet
approved**: admin sign-in throttling values (DG-3.7, G8-38) and the restricted bootstrap privilege (DG-8.3, G8-42).
No dependency is added: the QR-code library needs separate approval (G8-30).

| # | Decision |
| - | -------- |
| G8-26 | **TOTP (DG-2.1, DG-2.2).** RFC 6238 TOTP with SHA-1, 6 digits, a 30-second period and a tolerance of ±1 time step, implemented with the Go standard library. WebAuthn remains a later option needing its own approval |
| G8-27 | **Secret encryption (DG-2.3).** Each TOTP secret (160 random bits) is encrypted with AES-256-GCM, bound to its administrator by additional authenticated data. `ADMIN_MFA_ENCRYPTION_KEY` is **mandatory**: there is no default, and `cmd/admin` refuses to start without a valid key. Each ciphertext stores **encryption-key version metadata**, so that keys can be rotated later. Production key management remains a gate (S-6) |
| G8-28 | **Replay protection (DG-2.5).** The accepted TOTP time-step counter is stored per administrator and advanced by an atomic conditional update; a code of the same or an earlier time step is refused, also under concurrent requests |
| G8-29 | **Recovery codes (DG-2.6, adjusted).** At least **128 bits of entropy per code**, generated with a cryptographically secure random source, stored only as SHA-256 hashes, shown once and single-use (atomically). Regeneration requires fresh MFA (G8-37) and replaces every earlier code |
| G8-30 | **QR-code enrolment (DG-2.4, adjusted).** Enrolment includes a QR code generated **locally**; no external QR service is used. The secret and `otpauth://` URI remain available for manual entry. The frontend library that would generate the QR code is a **new dependency needing separate approval**; it is identified, not added |
| G8-31 | **Recovery codes never establish fresh MFA.** A sign-in completed with a recovery code does not open the fresh-MFA window; sensitive actions always need a code from the authenticator |
| G8-32 | **Enrolment and recovery as proposed (DG-2.4, DG-2.7).** Enrolment is mandatory before any other admin endpoint and is confirmed with a valid code; there is no self-service re-enrolment in this group. A Super Admin resets another administrator's MFA or issues a credential reset (a setup link, G8-41), each with fresh MFA and a reason, revoking the target's sessions. Verifying who requests a reset is an operational procedure |
| G8-33 | **Session lifetimes (DG-3.2).** Admin sessions end after **15 minutes** without a request and **8 hours** after sign-in |
| G8-34 | **Pre-MFA state and fresh-MFA window (DG-3.3, DG-3.4).** A correct password creates a server-side pre-MFA state of **5 minutes** that can reach only the MFA and enrolment endpoints. Fresh MFA opens a **5-minute window bound to the session** |
| G8-35 | **Session and request protection (DG-3.1, DG-3.3, DG-3.6).** The session identifier and secret are rotated when MFA succeeds; only hashes of session secrets are stored; CSRF tokens are required on state-changing requests; the `Origin` header is checked strictly; no CORS; a strict Content-Security-Policy; `no-store` responses. Unknown, wrong-password and disabled accounts receive the same response |
| G8-36 | **Cookie.** `__Host-sms_admin_session` with `HttpOnly`, `Secure`, `SameSite=Strict`, **`Path=/` set explicitly and no `Domain` attribute** |
| G8-37 | **Fresh MFA for every action in the reviewed table (DG-3.4; extends G8-14):** role changes; MFA resets; administrator invitations; credential resets; disabling and re-enabling administrators; revoking another administrator's sessions; tenant activation, suspension and reactivation; sender ID approval, rejection, suspension, reinstatement and revocation; rate-limit and quota changes and resets; regenerating one's own recovery codes; changing one's own password. Each such operation is marked in the admin contract and tested. Reasons follow DG-3.5 (G8-15) |
| G8-38 | **Admin sign-in throttling replaces the account lockout (DG-3.7, adjusted).** The Group 3 lockout (five failures, 15 minutes) is **not** used for administrators. Instead, separate admin-specific throttling per account and per source, with **progressive, bounded delays**, plus monitoring and alerts. Unauthenticated attempts from one source must not be able to lock an administrator out globally. The admin limit values are defined **independently** of the Group 6 defaults and are proposed in DG-3.7 for owner approval |
| G8-39 | **Revocation and passwords as proposed (DG-3.8, DG-3.9).** Sessions are revoked on disable, role change, MFA reset and credential reset (all of the target's), on a password change (the administrator's other sessions), on sign-out and on self-service revocation; concurrent sessions are allowed and listed. Passwords follow the client rules and Argon2id parameters (G3-2, G3-3); changing one's own password needs the current password and fresh MFA; no expiry |
| G8-40 | **First Super Admin bootstrap (DG-8.2).** A bootstrap operation of `cmd/admin` creates an invited Super Admin with a setup link, **only when no administrator record exists** (invited, active or disabled), safe against concurrent runs. No password is printed or stored |
| G8-41 | **Setup tokens (DG-8.1, adjusted).** Invitations, credential resets and the bootstrap use 256-bit random setup tokens, stored only as hashes, single-use and revocable, valid for **24 hours** (not 72). Links are handed over out of band; no email is sent (G3-4). An invited account holds no permission and does not count as an active Super Admin |
| G8-42 | **Restricted bootstrap privilege.** First-admin creation does **not** use the normal runtime `sms_admin` credentials. It uses a separately restricted database privilege or a one-time operation, designed in DG-8.3 for owner approval |
| G8-43 | **Bootstrap attribution.** The bootstrap is recorded in the platform audit under a **distinct bootstrap actor**, with the initiating operator and a deployment or change reference where available. It is never attributed to an authenticated administrator |
| G8-44 | **Break-glass** handling is out of scope of Group 8 and remains a **production prerequisite** |
| G8-45 | **Two Super Admins.** At least **two active Super Admins** are required before normal production administration begins |
| G8-46 | **Development and test (DG-8.5).** Local stacks and tests use the same bootstrap and invitation paths; no `smsctl` command creates administrators |

### 25.5 Batch 2 follow-up decisions and the QR-code dependency (2026-11-29)

On 2026-11-29 the owner approved the follow-up designs DG-3.7, DG-8.3 and DG-8.5 of the
[platform administration design](../architecture/platform-administration-design.md), with the refinements of the
review that presented them, and the QR-code library. G8-47 to G8-50 are **owner decisions**. Batch 3 (DG-4, DG-5,
DG-6, DG-10) was submitted for review the same day and is **not approved**.

| # | Decision |
| - | -------- |
| G8-47 | **Admin sign-in throttling (DG-3.7; implements G8-38).** (1) A throttled attempt is refused at once with `429` and `Retry-After`; the server never sleeps on a connection. (2) **Per source** (IPv4 address or IPv6 /64), failures of any factor: after 5 failures in 15 minutes, each further attempt waits 2^(n−5) seconds, capped at **5 minutes**; a success from the source resets it. (3) **Per account and source:** from the third failure, 1, 2, 4 … seconds, capped at **15 minutes**. (4) **Per account, all sources:** after 20 failures in an hour, at most one attempt every **30 seconds**, never more; sources without recent failures are not delayed by it. (5) Every delay is bounded; no account is ever locked. (6) Unknown and known emails are throttled identically (state keyed by a hash of the normalized email). (7) State in PostgreSQL, shared by all instances and cleaned in bounded batches (the Group 6 pattern, with its own tables). (8) Metrics without email, address or account labels, and alert conditions added to security baseline §9.1; delivering alerts is S-13. The values are **initial defaults that were not measured**; a change needs a measured rationale and owner approval |
| G8-48 | **Restricted bootstrap privilege (DG-8.3; implements G8-42).** A dedicated login role, `sms_admin_bootstrap`: not a superuser, `NOBYPASSRLS`, owning no table, with only the privileges first-admin creation needs (`INSERT` on administrators, setup tokens, the bootstrap record and the platform audit, and the `SELECT` the existence check needs) and no privilege on any tenant table. It has its own credentials, issued for the bootstrap and disabled (`NOLOGIN`) afterwards; the role guard checks it. A **single-row bootstrap table** (a primary key that admits one row), written in the same transaction as the first administrator, guarantees that only one bootstrap can ever succeed. A `SECURITY DEFINER` function is not used. How the credentials are issued and removed in each environment remains open (S-6, D-145) and is a production prerequisite |
| G8-49 | **Two-Super-Admin enforcement (DG-8.5; implements G8-45).** In production, until **two active, MFA-enrolled Super Admins** exist, `cmd/admin` permits only sign-in, enrolment and administrator management, refuses every other admin action with `403` and shows why in the admin application. Disabling one of exactly two Super Admins is allowed (G8-17 protects only the last one); it returns production to that restricted mode until a second Super Admin is active again |
| G8-50 | **QR-code library.** `uqr@0.1.3` (MIT, no runtime dependencies) is approved for local QR-code enrolment (G8-30), **subject to a source review and exact-version pinning**. It is **not installed** yet. The implementation PR that adds it records the source review (the published package compared with its repository at that version, no install scripts, no network access, no dynamic code), pins `0.1.3` exactly (no range) in `package.json` and the lockfile, renders the QR code as inline SVG without relaxing the CSP, and gives the `AGENTS.md` §2 rule 5 statement. Any other version, or another library, needs a new approval |

### 25.6 Batch 3 owner decisions (2026-11-29)

On 2026-11-29 the owner approved the complete Batch 3 decision set of the
[platform administration design](../architecture/platform-administration-design.md) (§7): DG-4, DG-5, DG-6 and
DG-10, with every recommendation of the review that presented them, except the sender ID sharing rule, which the
owner set differently (G8-69). G8-51 to G8-71 are **owner decisions**. G8-57 **amends G6-1** once implemented: platform
security events become readable by Super Admins and Operations in the admin application, and stay unreadable by the
client API and portal. G8-69 **replaces** the proposal of DG-10.7 (sharing allowed with a conflict indicator). Batch 4
(DG-9) is not yet proposed in full. **No ADR status changed.**

| # | Decision |
| - | -------- |
| G8-51 | **Platform administration audit table (DG-4.1).** One platform-owned, append-only table owned by `sms_migrator`. PostgreSQL assigns the UUIDv7 `id`, an identity `seq` (the export cursor; not gap-free) and `occurred_at`. Each record has the actor type (`admin`, `bootstrap` or `anonymous`), the administrator, their role at the time and the session, the action and outcome, the target and the affected organization, whether fresh MFA was used, the internal reason, request ID, source IP, user agent and closed details (at most 4 KiB, never a secret, code, token, key, hash or message text). The Group 6 change-rejecting trigger rejects `UPDATE`, `DELETE` and `TRUNCATE` by any role |
| G8-52 | **`target_tenant_id` (DG-4.2).** Platform-owned records name the affected organization `target_tenant_id`. These are platform references, not tenant-owned data. A catalog test lists the platform-owned tables allowed to reference `tenants` under another column name, and fails on any other |
| G8-53 | **Writer and reader permissions (DG-4.3).** `sms_admin`: `INSERT` (not `id`, `seq` or `occurred_at`) and `SELECT`. `sms_admin_bootstrap`: `INSERT` only, restricted by a `SECURITY INVOKER` trigger to `bootstrap` rows of `admin.bootstrap`, and `bootstrap` rows from any other role are refused. `sms_app`: no privilege. Reading in the application: `platform_audit:read` (Super Admin), filters, cursor pages of at most 100, no export |
| G8-54 | **Atomicity and failure behaviour (DG-4.4).** An administrative state change, its platform audit record, the organization's audit record where applicable (in the tenant's context) and any sender ID history commit in **one transaction**; any failure rolls all of them back. Refusals stand regardless, and are recorded once per administrator, action and five minutes; a failure to record them is logged and counted. Reads of sensitive data are audited first and **fail closed**. Admin authentication events of known accounts are platform audit records. No asynchronous, buffered or log-only audit |
| G8-55 | **Export support and production interlock (DG-4.5; implements G8-24; interlock strengthened by G8-77).** Export reads `seq` with a settle delay longer than the bounded admin transaction time, records the gaps it sees and re-checks them once. Records are never deleted. In production, `cmd/admin` and the bootstrap refuse to start without `ADMIN_AUDIT_EXPORT_VERIFIED_REF`, and the first start with a reference records `admin.production_enabled`. This is an interlock, not proof. A **continuous export check** (state-changing actions refused while the exporter's latest checkpoint is older than an approved lag) is added with the exporter. The tenant audit log export is part of the same S-8 work, through its own future RLS-3 exporter role. The exporter, write-once storage and external anchoring are S-8's own work, outside Group 8 |
| G8-56 | **Recorded actions and retention (DG-4.6, DG-4.7).** The closed action list of DG-4.6, extended with each new admin endpoint. Reads are deduplicated per administrator, action, organization and filter set per five minutes; every state change is recorded individually. Retention class **audit**; no automatic deletion while S-4 is open |
| G8-57 | **Platform security events (DG-5; amends G6-1; source-IP visibility amended by G8-76: the "full source IP" rule below is superseded).** They keep anonymous signals, including admin sign-ins for unknown accounts (`admin.sign_in`, `admin.sign_in_throttled`), without storing the address tried. Events of known admin accounts go to the platform audit. Super Admin and Operations read them, **both with full source IP and user agent**; Finance has no access. Queries require a time range of at most 31 days, pages of at most 100, no export, plain-text rendering and `no-store`; every list request is audited and fails closed. `sms_admin` gets `SELECT` (and `INSERT` for `admin.*` events); `sms_app` stays insert-only |
| G8-58 | **Cross-tenant principles (DG-6.1).** Least privilege by grants first: `sms_admin` has **no** privilege on message, body, recipient, idempotency, dispatch, submission, receipt, status-history, usage-record, portal-user, session or login-directory tables. No admin statement touches more than one organization's rows, except through the reviewer role. **No cross-tenant writes**: every write runs in `InTenantTx` for one organization. Every read of organization data is audited. The data access inventory of DG-6.2 is approved |
| G8-59 | **Reviewer role (DG-6.3, option A).** `sms_admin_review`: a login role, not a superuser, `NOBYPASSRLS`, owning nothing, with its own credentials and a small pool in `cmd/admin`, used only by the review queue and conflict endpoints. Column-limited `SELECT` only: the pending-request columns of the request table, `(tenant_id, sender_id, status)` of the sender ID table, `(id, display_name, status)` of `tenants`, and the platform-owned sender ID records that G8-69 needs. Permissive `FOR SELECT TO sms_admin_review` policies, requests `USING (status = 'pending')` and sender IDs `USING (true)` |
| G8-60 | **RLS catalog guard allowlist.** The guard accepts the reviewer policies of G8-59, and only those, through an owner-approved allowlist. The exact requirements are in §25.7 (G8-74). Any other additional policy still fails CI |
| G8-61 | **Organization names in the review queue and conflict view.** Display names, platform registry data, are shown in the queue and in conflicts |
| G8-62 | **States (DG-10.1).** Request: `pending` → `approved` \| `rejected` (reason) \| `withdrawn` (customer). Sender ID: `approved` → `suspended` (reason); `suspended` → `approved` (reinstatement, reason); `approved` \| `suspended` → `revoked` (reason; **terminal**). Only `approved` sender IDs can be used. Every administrator transition needs fresh MFA (G8-37) and a reason (G8-15) |
| G8-63 | **Requests (DG-10.2).** The sender ID (current validation, 1–32 characters, no control characters, until carrier rules are known), a purpose of 10–500 characters, an optional customer reference of up to 64 characters. No documents or uploads. One pending request per organization and sender ID; `409` for a sender ID the organization already holds; at most **10 pending requests** per organization (initial default); the customer can withdraw |
| G8-64 | **Queued messages (DG-10.3).** **Suspension:** messages not yet handed to the provider are held and resume on reinstatement; beyond `MaxMessageAge` they end `failed / expired_before_submission`. **Revocation:** messages not yet handed to the provider end `rejected / policy_violation`, with status history. Messages handed to the provider are unaffected. Changes apply to submissions that start after they commit (G8-73). New messages with a sender ID that is not `approved` are refused as today, without revealing its state. No public API contract change; no new reason code |
| G8-65 | **Client permissions (DG-10.4).** `sender_ids:read` for Owner, Sender and Viewer; `sender_ids:request` (submit and withdraw) for **Owner only**. This is the one client RBAC extension G8-25 allows |
| G8-66 | **Review queue (DG-10.5).** Pending requests, oldest first, through `sms_admin_review`; a request's history through `sms_admin` in its organization's context. Approve and reject run under `sms_admin` in the organization's context with fresh MFA and a reason; a conditional update makes concurrent decisions safe (the second gets `409`) |
| G8-67 | **`smsctl` (DG-10.6).** `smsctl sender-id approve` and `smsctl bootstrap` stay **development and test fixtures**. `smsctl` already refuses other environments. They write the lifecycle records, with actor `system`, `via: smsctl` and source `fixture`, and they obey G8-69. They are documented as outside the authenticated lifecycle |
| G8-68 | **Reinstatement and re-requests (DG-10.6).** Suspended sender IDs can be reinstated. After a rejection or a revocation, the organization may request the sender ID again as a new request, without a cool-down, within the pending limit; reviewers see the earlier decisions |
| G8-69 | **Sender ID sharing (owner rule; replaces DG-10.7's proposal; registry requirements in G8-79, normalization in G8-78).** **One organization per sender ID by default.** Sharing a sender ID between organizations requires **documented authorization and carrier or partner approval**. The relationship and its authorization are recorded in the audit history. Conflicts (the same sender ID held or requested by another organization) are shown to authorized reviewers. The enforcement mechanism and the authorization record are specified in §25.7 and the design document (DG-10.7) |
| G8-70 | **Customer-visible actor (DG-10.8).** Customers see "platform operator" (actor type `platform_operator`, no ID), the time, the action and a **customer-facing reason**. The latter is required for rejection, suspension and revocation, optional otherwise, 10–500 characters, and separate from the internal reason. The administrator's identity, internal reason and fresh-MFA flag stay in the platform audit |
| G8-71 | **Audit of every transition (DG-10.9).** Customer requests and withdrawals: lifecycle history and the organization's log (portal user). Administrator transitions: lifecycle history, the organization's log (`platform_operator`) and the platform audit, in one transaction. Revocation finalization of queued messages: summary records with the number of messages affected. Fixtures: history and the organization's log (`system`, `via: smsctl`). The lifecycle history is tenant-owned (RLS forced, approved policy), insert-only and change-rejecting; times are database-assigned |

### 25.7 Engineering specifications within the approved decisions (2026-11-29)

The owner asked for these to be written down with the Batch 3 approval. They specify how approved decisions are met.
They are **engineering specifications for review, not new owner decisions**. The remaining open technical decisions
are listed in the design document (§10).

| # | Specification |
| - | ------------- |
| G8-72 | **State machine alignment (G8-64; revised 2026-11-29 after review against the code).** The implemented transitions (`internal/messaging/status.go`) allow `queued → submitting \| failed` only. One transition is added: **`queued → rejected`**, with reason `policy_violation`, used only when the sender ID is revoked before an attempt starts. Consistency checks: (1) the public API contract: `rejected` is "not sent because the platform or the provider refused it", `policy_violation` is a `rejected` reason, and an accepted message may already end `rejected`; (2) messaging reliability §3.1: `REJECTED` covers "rejected by us … policy"; (3) the `ck_messages__status_reason` constraint already allows `rejected` with `policy_violation`; (4) the status-history rule: a history row is written only when the conditional state update changes exactly one row, so a message cannot be finalized twice, and a final state is never left. Suspension adds no transition: the message stays `queued` and its job is rescheduled with the existing `RescheduleDispatchJob`; no attempt is counted, because attempts are counted from attempt rows. Past the maximum age it takes the existing `queued → failed` with `expired_before_submission`. Customer-visible statuses, categories and reason codes are unchanged, and the public API contract does not change |
| G8-73 | **Submission-authorization boundary (revised 2026-11-29 after review against the code).** **Authorization is per attempt.** The dispatcher's attempt-start transaction (`startAttempt`: lock the message `FOR UPDATE OF m`; if `queued`, record a submission attempt and move it `queued → submitting`; commit) also reads the sender ID row with **`SELECT … FOR SHARE`**. It then, in order: revoked → `queued → rejected / policy_violation`, complete the job; suspended → if past the maximum age, `queued → failed / expired_before_submission`; otherwise reschedule the job without an attempt; approved → age check, record the attempt, `queued → submitting`. A missing sender ID row (impossible, because rows are never deleted) is treated as revoked and logged. A suspension, reinstatement or revocation is an `UPDATE` of that row, which conflicts with `FOR SHARE` (`FOR KEY SHARE` must not be used: it does not conflict with an update of a non-key column). **The commit of the attempt-start transaction is the authorization boundary.** A status change that commits first is seen by every later attempt start, so **no submission is authorized after a suspension or revocation commits**. An attempt that committed before it **finishes normally**: the provider call and the outcome transaction (`finishAttempt`) do not re-check the sender ID, and its outcome (submitted, rejected, failed or uncertain) is recorded as usual. A retry after a retryable not-sent outcome (`submitting → queued`) is a **new** attempt and must pass the boundary again. Uncertain submissions are never resubmitted (D-095 interim rule) and are unaffected. **Lock order:** the dispatcher locks message, then sender ID. The status-change transaction locks only the sender ID row (plus platform registry and audit rows) and **never** message rows. Revocation's finalization batches run in **separate transactions after** the change commits. They lock queued messages with `FOR UPDATE SKIP LOCKED`, skip rows a dispatcher holds (that dispatcher rejects them itself at the boundary), apply the conditional transition, write status history and complete the job, so there is no lock-order inversion or deadlock. Acceptance keeps an unlocked read; a message accepted concurrently with a revocation is rejected at the boundary before any hand-off. Status changes use a `lock_timeout` (`503` and no change on timeout). The contention of `FOR SHARE` on a hot sender ID row is measured before production (TD-6) |
| G8-74 | **RLS reviewer-policy allowlist (G8-60).** Each entry names the schema-qualified table, policy name, `PERMISSIVE`, command `SELECT`, the role list exactly `{sms_admin_review}`, the `USING` expression exactly as PostgreSQL prints it (`pg_get_expr`) and no `WITH CHECK`. Initial entries: the request table, `USING (status = 'pending'::text)`; the sender ID table, `USING (true)`. The guard still requires the approved tenant-isolation policy on each table, and fails on any policy that is neither that nor an exact allowlist entry. Further checks in CI: `sms_admin_review` is `NOSUPERUSER`, `NOBYPASSRLS`, owns no relation, and holds only the approved column `SELECT` privileges (no `INSERT`, `UPDATE`, `DELETE`, `TRUNCATE`, `REFERENCES` or `TRIGGER`, and nothing on other tables). Each allowlist entry cites this decision; a new entry (for example the future S-8 exporter role) needs its own owner approval |
| G8-75 | **Audit export prerequisites and production activation conditions (G8-24, G8-55).** *(The activation evidence is strengthened by G8-77.)* Production admin functionality is enabled only when all of these hold:<br>• the external write-once storage exists, with immutability configured (hosting D-145; period S-4);<br>• the exporter exports the platform audit, the tenant audit log (through its own approved RLS-3 exporter role) and the platform security events, by `seq` or time, with settle delay and gap handling;<br>• per-batch integrity evidence chained across batches and stored outside the database's administrative control;<br>• a recorded verification: a database-to-export comparison, and a tamper test that shows a changed or removed row is detected;<br>• export lag monitoring (S-13);<br>• the continuous export check active in `cmd/admin`;<br>• `ADMIN_AUDIT_EXPORT_VERIFIED_REF` set to that verification's reference.<br>**Other production conditions** for admin functionality: two active MFA-enrolled Super Admins (G8-49), the trusted access layer (G8-21), the break-glass procedure (G8-44), bootstrap credential issuance and removal (G8-48), the TOTP encryption key in a secret manager (G8-27, S-6), edge protection (S-12), monitoring (S-13), the penetration test (S-10), and the launch approvals of §17 |

### 25.8 Owner corrections to Batch 3 (2026-11-29)

Before reviewing the final diff, the owner corrected and clarified four Batch 3 decisions and asked for G8-72 and
G8-73 to be checked against the code; both were revised in §25.7. G8-76 to G8-79 are **owner decisions**. They amend
G8-55, G8-57, G8-69, G8-75 and TD-1 and TD-2 of the design document as marked there; where they differ, they win. The
mechanisms described with them that the owner did not specify are listed as open in the design document (§10).

| # | Decision |
| - | -------- |
| G8-76 | **Source IP visibility (amends G8-57).** Super Admin and Operations see platform security events with **masked** source IP addresses by default, masked by the server before the response. Full addresses are never sent to the browser without an explicit reveal. Revealing a full address requires a **separate permission**, **fresh MFA** (G8-37), an **investigation justification** and an **audit record**. Stored values are unchanged (full addresses stay in the database). The masking widths, which roles hold the reveal permission, the reveal's scope and whether exact-address search is allowed are proposed in the design document (DG-5.2) and are open |
| G8-77 | **S-8 activation evidence (strengthens G8-55 and G8-75).** A non-empty `ADMIN_AUDIT_EXPORT_VERIFIED_REF` is **not** sufficient. The production release process must **independently validate** the referenced export-verification evidence, preferably a **signed or otherwise independently attestable verification**, produced and signed by someone other than the person deploying, with a key the deployment cannot use. It is checked before production admin functionality is enabled. The exporter and continuous export monitoring remain **explicit production prerequisites** |
| G8-78 | **Sender ID normalization stays unresolved (TD-2).** Until carrier format and case-sensitivity rules are confirmed (telco checklist §9), no canonical comparison rule is approved. The **original submitted value is preserved** and is the value shown and used. The proposed canonical comparison (trimmed, case-folded) is **conditional on partner requirements** |
| G8-79 | **Sharing registry (TD-1; implements G8-69).** The registry must be able to represent **several organizations sharing a sender ID**, but only through an **explicit, approved and auditable authorization relationship**. No uniqueness constraint may prevent approved sharing; exclusivity is enforced only against holders **without** such an authorization |

### 25.9 Public API contract: recipient suppression wording (2026-11-29)

G8-81 (below) corrects G8-80 and also marks `402 insufficient-credit` as reserved. The design review found a contradiction that predates Group 8 (design document §9.5). The public API contract said
that suppression is checked again before provider hand-off. No suppression or opt-out enforcement exists (D-024 and
MVP-14 are approved, not implemented). The owner decided to correct the contract now. **This is a documentation-only
contract change. It changes no runtime behaviour, state machine, schema or test, and it is not a Group 8 design
decision.**

| # | Decision |
| - | -------- |
| G8-80 | **Suppression wording in the public API contract (owner, 2026-11-29).** (1) The contract must not imply that accepted messages are currently checked against suppression before hand-off; the statement is removed. (2) The contract and its guide state that **recipient suppression and opt-out enforcement are not implemented**. (3) `422 recipient-opted-out` is retained as a **reserved, future** response, marked as not currently returned. (4) *Amended by G8-81:* the enforcement point and resulting behaviour are undecided; neither a refusal before acceptance nor a status change after acceptance is approved behaviour. (5) D-024 and MVP-14 record the implementation status; their requirement is unchanged. No new suppression behaviour is specified, and the message state machine is not changed. The `recipient_opted_out` code stays in the `StatusReason` reason list unchanged, because that description is copied into generated code |
| G8-81 | **Final corrections (owner, 2026-11-29; amends G8-80 (4)).** (1) `recipient-opted-out` stays **reserved and not currently returned**. Neither a refusal before acceptance nor a status change after acceptance is approved future behaviour. **The enforcement point and the resulting API and message behaviour remain undecided until suppression is designed**; the documents may describe both only as possible design approaches. (2) `402 insufficient-credit` is marked **reserved and not currently returned**, because **billing and credit enforcement are not implemented**. It is distinguished from the implemented `429 quota-exceeded` usage-quota response (G7-10). The approved meaning of `402` (D-146, D-094c) is unchanged. No billing is implemented and quota behaviour is unchanged. (3) Messaging reliability §3.1 no longer lists validation as a cause of `REJECTED`; it documents `provider_rejected` as the implemented path and keeps suppression explicitly unimplemented. Documentation and contract descriptions only; no runtime, generated code, migration, schema, dependency or test changes |

### 25.10 Batch 3 closure, Batch 4 and the implementation plan (2026-12-10)

On 2026-12-10, after Groups 9 to 14 were merged (PR #33, `4cf45a2`), the owner asked for Group 8 to continue. The
following were presented together:

- the Batch 3 closure checklist ([closure specification](../architecture/platform-administration-batch3-closure.md) §9);
- that specification's review against Groups 9 to 14 (its §10, amendments R1 to R8);
- the full Batch 4 proposal (DG-9, [platform administration design](../architecture/platform-administration-design.md) §8);
- the implementation plan (design §11).

The owner approved all four, each with the recommended option. They are **owner decisions**. **No ADR status
changed**, and no partner approval is recorded: MVP-01 and MVP-04 remain *owner-approved, pending partner
ratification* (§17.2).

| # | Decision |
| - | -------- |
| G8-82 | **Batch 3 closure approved (owner).** Items 1 to 20 of the closure specification's checklist (§9) are approved as written, which resolves TD-1, TD-3 to TD-5, TD-7, TD-8, TD-11 to TD-17 and G8-H1. With them, the amendments they state are approved: G8-12 gains `sender_ids:authorize_sharing`, `security_events:reveal_source_ip` and `platform_audit:reveal_source_ip`; G8-51 gains the actor type `system`; G8-55 loses `ADMIN_AUDIT_EXPORT_VERIFIED_REF`; G8-71 and DG-5.2 are amended. **Item 2a:** `messages` gets an index on the columns of `fk_messages__sender_id_generation`, created `CONCURRENTLY` in its own migration, so there is no exception to `AGENTS.md` §10.5. **Item 18:** the owner names the attestation custodian and deputy later; the names are kept outside Git. **Item 20:** TD-2, TD-6 and TD-9 stay open; the comparison rule is usable only outside production (G8-78) |
| G8-83 | **Amendments after Groups 9 to 14 (owner).** R1 to R8 of the closure specification §10 are approved: (R1) `policy_violation` uses the existing `queued → rejected` transition; (R2) the order at the boundary is sender ID, age, opt-out, then attempt, and a released message is checked against the opt-out lists again; (R3) a rejection or expiry releases the reserved credit through the existing hook, a held message keeps its reservation, and a refusal at acceptance reserves nothing; (R4) a hold changes no status and sends no status callback; (R5) blasts store `sender_id_generation`, copied to each message at expansion; (R6) throughput tokens are counted per hand-off, and **the held marker on `dispatch_jobs` is the default design**, owned by the dispatcher, with G8-H1 run without `DISPATCH_MAX_RATE`; (R7) new sender ID requests are 1 to 11 characters (M360's documented limit), and approval records M360's provisioning; (R8) no billing pages in Group 8 |
| G8-84 | **Batch 4 approved (owner).** DG-9.1 to DG-9.7 of the design §8 are approved: (1) `frontend/apps/admin-portal` on the client portal's stack; (2) the client portal's generic components, router and HTTP helpers move into `@sms/ui`, one package with subpath exports; (3) a visibly different admin shell, with admin tokens under `data-app="admin"` and the environment from the server always shown; (4) the pages of the approved scope, with shared reason and fresh-MFA dialogs; (5) no new library other than `uqr@0.1.3` (G8-50), whose QR code is drawn as SVG elements with no CSP change; D-140 stays deferred; (6) a client portal Sender IDs page; (7) the build, CI and test rules, with no browser end-to-end tool. This resolves TD-10 |
| G8-85 | **Implementation plan approved (owner).** Group 8 is implemented as five pull requests, each reviewed and merged before the next starts (design §11): **8.1** identity, MFA, sessions, admin RBAC and the platform audit; **8.2** the admin portal shell; **8.3** organizations, limits and quotas; **8.4** platform security events; **8.5** the sender ID lifecycle. **Every Batch 1 to 4 decision is now approved**, so implementation starts with PR 8.1 once this documentation is merged. Production admin functionality stays disabled until G8-24, G8-75 and G8-77 are met. The production prerequisites of design §10.3 are unchanged |

### 25.11 Platform audit page in pull request 8.4 (2026-12-11)

The implementation plan (G8-85) gives pull request 8.4 the platform security events and their admin pages; it does not
say which pull request adds the admin page of the platform administration audit and its source-address reveal (TD-14,
`platform_audit:reveal_source_ip`), whose endpoint list exists since 8.1. Asked on 2026-12-11, the owner chose the
recommended option. It is an **owner decision** within the approved scope; **no ADR status changed**.

| # | Decision |
| - | -------- |
| G8-86 | **The platform audit page joins pull request 8.4 (owner).** Pull request 8.4 also adds the admin portal's Platform audit page (`platform_audit:read`, Super Admins) and the reveal of an audit record's full source address (`platform_audit:reveal_source_ip`, Super Admins; fresh MFA and a justification; recorded as `platform_audit.reveal_source_ip`, never deduplicated), with the same masking and reveal implementation as the security events (G8-76, TD-14). |

### 25.12 Pull request 8.2 carry-overs and the split of pull request 8.5 (2026-12-11)

On 2026-12-11, before pull request 8.5 started, the owner was asked about two behaviours implemented in pull request
8.2 that the design described only in outline, and about the size of pull request 8.5. The owner accepted both
behaviours as implemented and chose the recommended option for the split. They are **owner decisions** within the
approved scope; **no ADR status changed**, and no partner approval is involved.

| # | Decision |
| - | -------- |
| G8-87 | **Pull request 8.2 behaviours accepted as implemented (owner).** (1) The admin session's `environment` field (`development`, `test` or `production`, shown in the admin shell, DG-9.3) is the value of `APP_ENV` of the `cmd/admin` process; the browser never chooses it. (2) A setup link is `ADMIN_ORIGIN/setup#<token>`, printed by the bootstrap command and built by the admin portal from an invitation or credential reset: the token is in the URL fragment, so it is never sent to a server or written to an access log, and the setup page reads it from the fragment. Neither changes a contract or the approved design; this records the owner's acceptance of the details. |
| G8-88 | **Pull request 8.5 is split in two (owner amendment of G8-85).** **8.5a:** the full sender ID schema (including the sharing tables, unused until 8.5b); the exclusive lifecycle (request, withdrawal, approval, rejection, suspension, reinstatement, revocation); the dispatcher boundary (held marker, token give-back, revocation finalization, expiry of held jobs); the `sms_admin_review` role, its RLS guard allowlist and the review queue; the admin and client portal pages; the `smsctl` fixtures (G8-67). **8.5b:** sharing authorizations (share, renew terms, end an authorization, the expiry sweep with actor `system`, abandonment) and the G8-H1 gate run against the simulator. Each is reviewed and merged before the next starts, as for the other Group 8 pull requests. |

## 26. Owner decisions — M360 upstream provider, SMS blasts and the M360-compatible simulator (2026-12-09)

On 2026-12-09 the owner changed the operating model and set the platform's main use case. Context: the business is
applying for M360's SMS service, and the business's Chinese partners report that their clients (organizations on this
platform) will send SMS blasts to many recipients and need a status for every SMS. The owner chose to record
everything and to implement as soon as possible. Under governance rule G1 ([§17](#17-owner-decisions--business-decisions-review-phase-2-ex-9-2026-11-26)),
the operating-model and product-scope decisions below are **owner-approved, pending partner ratification (PR)**; no
partner approval is recorded. No ADR status changed.

| # | Decision |
| - | -------- |
| M360-1 | **Upstream provider (PR; reverses D-160 and D-118).** The platform uses **M360** as its upstream SMS aggregator for SMS to Philippine numbers, instead of direct telco integration only. M360 is the platform's "provider" in the sense of the public API contract (the immediate upstream SMS provider). The service application is **in progress; M360 has not yet approved it**. Whether direct telco integration is pursued later is **open**. Routing to any other third party remains prohibited, and so does fallback routing |
| M360-2 | **M360-compatible simulator until M360 approves (engineering decision).** Until the application is approved and the owner separately approves production use (gates PG-1, PG-9), development and tests use the simulator, extended to **mimic M360's documented SMS API**: the send request and per-recipient responses, the documented HTTP and error responses, and the delivery-report webhook with SMS status codes 8, 16 and 34. This uses settings for a named provider based on that provider's official documentation, which S2 ([§15](#15-owner-decisions--simulator-only-development-phase-2-ex-3-2026-11-26)) permits. S6 still applies: no outbound connection to M360, no M360 credentials, never configurable as a production provider. Results are described as "verified against the M360-compatible simulator (M360 documentation rev. 1.2.3)", never as "verified against M360". Building the M360 adapter itself against this simulator extends ADR-0012's limited scope (provider interface and simulator only); the owner confirms that extension when authorizing the implementation group |
| M360-3 | **Source document.** M360's *One API Technical Documentation* (M360-L3-AP-001, rev. 1.2.3, 2024-12-20) is **confidential** and is kept **outside Git**. Its SMS facts, the fit with the platform and the open questions are in the [M360 integration note](../integrations/m360/integration-note.md) |
| M360-4 | **Use case and status requirement (owner-stated; D-164).** Clients send **SMS blasts** to many recipients and need a **status for every SMS**. For them, a message is successful once it is **sent** (accepted by the provider or the network); handset delivery is not required. The partners ask for at least 95 % sent; the measurement and any commercial commitment remain open (D-164, PR). M360's SMS delivery reports only state acknowledgment by the telco (status 8), rejection (16) or expiry (34) |
| M360-5 | **Volume (owner-stated estimate; D-165).** About **1.5 million SMS per day**. Unverified. It exceeds the approved design capacity of 1,000,000 messages per day (D-163), so a capacity re-baseline (PG-10) and load tests at the new target are required before production |
| M360-6 | **Product direction (PR; reverses the deferral of bulk sending in D-089).** The platform will provide, as soon as possible: **(1)** the M360 adapter and the endpoint receiving M360's delivery reports; **(2)** **SMS blasts**: one message to many recipients, through recipient-file upload in the client portal and a batch submission in the public API, with validation (invalid, duplicate and opted-out numbers), a review and confirmation step, progress, and a per-blast report with per-recipient statuses and CSV export; **(3)** **status callbacks (webhooks)** to API clients; **(4)** prepaid credits (MVP-20) and opt-out lists (MVP-14), as already approved; **(5)** fair sending across organizations at M360's contracted throughput, and the capacity work of M360-5. Each item's detailed design, limits and acceptance criteria are approved in its own implementation group; nothing here authorizes code |
| M360-7 | **Documented M360 constraints adopted for design.** Sender ID at most **11 characters** and **provisioned on the M360 account** before use (partly settles TD-9); content at most 1,530 characters (default alphabet) or 670 (UCS-2), which is 10 segments, to be aligned with D-144; `dcs` 0 for GSM-7 and 8 for UCS-2. Clients are expected to send **English or Tagalog**, which fit the default alphabet |
| M360-8 | **Priority.** Implementation is to start as soon as possible. The proposed order is in the [roadmap](../roadmap/development-roadmap.md) (M360 and blast groups). `AGENTS.md` still requires each group's explicit authorization, one group at a time; the owner decides how these groups are ordered relative to Group 8 |

**Unchanged:** the public API's status model and contract (no change until a group proposes one); Group 8's
authorization and its pending Batch 3 closure ([closure specification](../architecture/platform-administration-batch3-closure.md));
destinations limited to the Philippines (D-043); all security, tenant-isolation and messaging-reliability rules.

## 27. Phase 4 Group 9 — M360 adapter and M360-compatible simulator (2026-12-09)

On 2026-12-09 the owner authorized this group ("start with the M360 adapter and simulator group") and answered its four
design questions. It implements decisions M360-2 and M360-7 of [§26](#26-owner-decisions--m360-upstream-provider-sms-blasts-and-the-m360-compatible-simulator-2026-12-09)
from M360's official documentation (M360-L3-AP-001 rev. 1.2.3; summary in the
[M360 integration note](../integrations/m360/integration-note.md)). Results are "verified against the M360-compatible
simulator", never against M360.

| # | Decision |
| - | -------- |
| G9-1 | **Scope.** (1) An M360 adapter behind the provider interface (`internal/messaging/provider/m360`): submission over M360's documented SMS send API, classification of every outcome, and a delivery-report webhook receiver run by the adapter inside the dispatcher process (`Provider.Run`), storing reports through the existing receipt inbox. (2) An **M360-compatible simulator**: a local fake M360 server reproducing the documented send API, errors and delivery-report webhook (`internal/messaging/provider/m360/m360sim`, executable `cmd/m360sim`). (3) Configuration (`SMS_PROVIDER=m360` and `M360_*` settings), an optional `m360` profile in the local Compose stack, tests and documentation. **Excluded:** any connection to M360, real M360 credentials, production use, SMS blasts, client webhooks, database or public API contract changes, and Group 8 work |
| G9-2 | **M360 SMS status 8 maps to `delivered`** (owner, option A of the integration note §5). For M360, `delivered` means "acknowledged by the mobile network (M360 SMS status 8)"; M360 does not report handset delivery. Status 16 maps to `undelivered` / `provider_reported_undelivered`, status 34 to `undelivered` / `provider_reported_expired`. No contract change |
| G9-3 | **10-segment limit** (owner). The M360 adapter declares M360's documented maximum (1,530 characters with `dcs` 0, 670 with `dcs` 8, which is 10 segments) as its `MaxSegments` capability, so the existing acceptance rule refuses longer messages with `422 message-too-long` when M360 is the provider. Applies D-144's deferral to provider policy; no contract change |
| G9-4 | **Webhook authentication until M360 documents its own** (owner). The delivery-report endpoint requires a secret token of at least 32 characters in its URL path, compared in constant time, and optionally a source-address allowlist (CIDR list); `POST` with JSON only, at most 64 KiB, answered within M360's 10-second limit. `TODO(telco-confirm): M360's webhook authentication and source addresses`. Production stays blocked until M360 answers (G9-5) |
| G9-5 | **No route to M360 (S6, M360-2).** Configuration refuses `SMS_PROVIDER=m360` in production, and refuses an M360 base URL whose host is `m360.com.ph` or one of its subdomains, until the owner approves production use (gates PG-1, PG-9). The app key and secret are secrets (no defaults, never logged); only synthetic values exist, for the simulator |
| G9-6 | **ADR-0012 scope extended** (owner) to this one HTTP adapter (ADR-0012 status line and extension note). No SMPP library and no other real adapter |
| G9-7 | **Ordering** (owner instruction to start now). The group starts before PR #25 (Group 8 documentation and §26) is merged: its branch is stacked on that PR and its pull request targets that branch until #25 merges. Group 8 implementation still waits for the Batch 3 closure approval |
| G9-8 | **Request mapping** (from the documentation): one recipient per request; `request_id` is the submission attempt's UUID without hyphens (32 hexadecimal characters; `TODO(telco-confirm)` on the allowed characters and length); `dcs` 0 for GSM-7 and 8 for UCS-2; credentials are body fields, so request bodies are never logged |
| G9-9 | **Classification** (integration note §5): per-recipient 201 accepted; sender ID not provisioned or inactive, or invalid number, rejected; insufficient credits, HTTP 401, 404, 410 and 503 not sent and retryable, with an operator-visible log; other HTTP 4xx answers not sent, retryable (a request the platform built wrongly is not the message's fault); undocumented 5xx answers, an unreadable answer and a timeout or connection loss after the request was written are **uncertain** and never resubmitted; a failure before the request was written is not sent, retryable |
| G9-10 | **Receipt details.** Duplicate key `transid:status_code`. The report time is not used until M360 confirms its time zone (`TODO(telco-confirm)`). Reports for other channels or unknown status codes are acknowledged and counted but not stored as receipts (they cannot be mapped) |

## 28. Phase 4 Group 10 — SMS blasts (2026-12-09)

On 2026-12-09 the owner authorized this group ("start the SMS blasts group next") and answered its four design
questions. It implements item (2) of decision M360-6 of
[§26](#26-owner-decisions--m360-upstream-provider-sms-blasts-and-the-m360-compatible-simulator-2026-12-09) (bulk
sending, D-089), except opt-out checking (G10-5). The product-scope decisions below (G10-1 to G10-5) are
**owner-approved, pending partner ratification (PR)** under governance rule G1
([§17](#17-owner-decisions--business-decisions-review-phase-2-ex-9-2026-11-26)); the others are engineering decisions
within them. No ADR status changed. Verified against the simulators only.

| # | Decision |
| - | -------- |
| G10-1 | **Scope (PR).** An **SMS blast** is one message text sent by one organization to many recipients. Each distinct recipient gets an **ordinary message** with its own ID, status, history, retries and delivery reports, readable through the existing message endpoints. Included: the `blasts`, `blast_bodies` and `blast_recipients` tables; blast acceptance; asynchronous creation of the messages by the dispatcher; `POST/GET /v1/blasts`, `GET /v1/blasts/{blast_id}` and `GET /v1/blasts/{blast_id}/recipients` in the public API; in the client portal, `POST /portal/v1/blast-previews` (review), `POST/GET /portal/v1/blasts`, the blast and its recipients, and `GET /portal/v1/blasts/{blast_id}/reports` (CSV report); and the portal pages *Blasts*, *New blast* and the blast details. **Excluded:** opt-out lists (G10-5), status callbacks (webhooks), scheduling, saved contact lists, templates or per-recipient personalization, cancelling a blast, campaign approval (MVP-13), credits and charging, fair sending across organizations, and Group 8 work |
| G10-2 | **Channels (owner): the client portal and the public API.** Portal users with `messages:send` (owners and senders) send blasts; every portal role with `messages:read` reads them. API keys need the `messages:send` scope to submit and `messages:read` to read. No new permission or scope |
| G10-3 | **At most 100,000 entries per blast (owner)**, duplicates included. A larger request is refused with `400 validation-error` (`/recipients`, `too_long`); larger lists are sent as several blasts. Blast submission routes accept request bodies up to 4 MiB; every other route keeps the 1 MiB limit |
| G10-4 | **Quotas: the whole blast or nothing (owner).** At acceptance, all of a blast's messages and segments are reserved in the organization's day and month usage counters in the same transaction as the blast, before any message exists. If any quota would be exceeded, nothing is stored and the request is refused with `429 quota-exceeded`: reason `quota_exhausted` with `Retry-After` when the quota resets in time for it to fit, and the new reason `blast_exceeds_quota`, without `Retry-After`, when the blast is larger than the quota itself. A blast is never half-accepted. The messages created later carry usage records but do not count again. A blast submission takes **one** token of the submit request-rate limit (G7-1), not one per recipient |
| G10-5 | **Opt-out lists: a separate group, required before production (owner).** Blasts do not check opt-out or suppression lists yet (D-024, MVP-14, not implemented). Until that group is implemented, blasts are used with the simulators only; **production use of blasts requires opt-out lists** (recorded on D-024 in the discovery register). The contract's reserved `recipient_opted_out` wording (G8-80, G8-81) is unchanged |
| G10-6 | **Validation and duplicates.** The text follows the single-message rules (1 to 1,600 characters; the provider's segment limit, `422 message-too-long`). Every entry must be a Philippine mobile number in E.164 (D-043); **any invalid entry refuses the whole blast** with `400 validation-error`, listing the first 100 entries with pointers `/recipients/<index>` and codes `invalid_phone_number` or `destination_not_supported`. Duplicates are removed, keeping each number's first entry, and counted in `duplicate_count`. The public API requires E.164; the portal also accepts the local forms `09XXXXXXXXX` and `639XXXXXXXXX` and common separators (spaces, dashes, dots, brackets), normalized by the server. The sender ID must be approved for the organization (`422 sender-id-not-approved`) |
| G10-7 | **Idempotency (ADR-0018).** `POST /v1/blasts` and `POST /portal/v1/blasts` require an `Idempotency-Key`, scoped to the organization with the operation `create_blast`, kept for the same period as message keys. The fingerprint covers the sender ID, text, client reference and the entries in order; the same key and request replay the acceptance (`Idempotent-Replayed: true`), a different request with the key is `422 idempotency-key-reused`. The portal review step (`blast-previews`) stores nothing |
| G10-8 | **Expansion.** The dispatcher creates a blast's messages in chunks of 1,000 recipients (at most 10 chunks per organization per cycle, before dispatching), each chunk in one transaction that creates the messages, their texts, dispatch jobs, first status-history entries and usage records and links them to the blast's recipients. Progress is recorded in `messages_created`; the blast row is locked with `SKIP LOCKED`, so several dispatchers never create a recipient's message twice. Every message takes the blast's acceptance time. Expansion runs for every tenant status, so an accepted blast is completed even if the organization is suspended later; dispatch then follows the existing rules |
| G10-9 | **Blast status.** `processing` while any of its messages is waiting to be handed to the provider (`accepted`) or not created yet; `completed` when none is. `status_counts` gives the number of recipients in each customer-visible message status; recipients whose message is not created yet are counted as `accepted`, so the counts always sum to `recipient_count`. The message text is never returned (data minimization), as for messages |
| G10-10 | **Recipients and report.** Recipients are listed in request order (cursor pagination, filter by status). The portal's CSV report has the columns position, number, message ID, status, status category, status reason and status time (UTC), read page by page; cells starting with `=`, `+`, `-`, `@`, a tab or a carriage return are prefixed with a single quote against formula injection (`AGENTS.md` §12), except E.164 numbers. The report is served to the session with `messages:read` as an attachment, `Cache-Control: no-store` |
| G10-11 | **Estimated cost.** The review step shows the recipient count, duplicates, invalid entries, segments per message and in total (the shared segmentation function), and "Estimated cost: not available: billing is not enabled yet", as for single messages (`AGENTS.md` §8.6), until credits exist |
| G10-12 | **Database.** Tenant-owned tables with forced RLS and the standard tenant policy; composite keys and foreign keys include `tenant_id`; `messages.blast_id` and `idempotency_keys.blast_id` added (an idempotency record refers to a message or to a blast, by operation); `sms_app` receives only the column privileges the code uses. Retention class: *message metadata* for `blasts` and `blast_recipients`, *message content* for `blast_bodies`; periods remain undefined (D-099). The migration sets `lock_timeout` and has a down migration for local development |
| G10-13 | **Ordering** (as G9-7). The group's branch is stacked on PR #25; its pull request targets that branch until #25 merges |

## 29. Phase 4 Group 11 — opt-out lists (2026-12-10)

On 2026-12-10 the owner authorized this group ("start the opt-out lists group next") and answered its four design
questions (check point, blasts, who adds numbers, removal). It implements MVP-14 / D-024 (manually maintained
platform-wide and organization-specific suppression lists, checked for every outbound message, changes audited) and
lifts the precondition of G10-5 that blasts may not be used in production without opt-out lists. The product-scope
decisions below (G11-1 to G11-5) are **owner-approved, pending partner ratification (PR)** under governance rule G1
([§17](#17-owner-decisions--business-decisions-review-phase-2-ex-9-2026-11-26)); the others are engineering decisions
within them. **It supersedes the "reserved, not currently returned" wording of G8-80 (3) and G8-81 (1)** for
`422 recipient-opted-out` and the `recipient_opted_out` status reason: the enforcement point and the resulting API and
message behaviour are now decided (G11-1, G11-2). No ADR status changed. Verified against the simulator only.

| # | Decision |
| - | -------- |
| G11-1 | **Check points: at acceptance and before each hand-off (PR, owner).** Two lists apply to every outbound message of an organization: its **own list** and the **platform-wide list**. A single message (public API or portal) to a listed number is refused with `422 recipient-opted-out`; nothing is stored, nothing is counted against quotas, and the idempotency key is not used up. Just before each submission attempt the dispatcher checks both lists again: a message whose number was listed after acceptance is **not handed to the provider**; it moves from `queued` to `rejected` with reason `recipient_opted_out` (source `dispatcher`) and its dispatch job is completed. This adds the transition `queued → rejected` to the state machine ([messaging reliability §3.1](../architecture/messaging-reliability.md)). A message already handed to the provider is not recalled; an ambiguous submission is never retried, as before |
| G11-2 | **Blasts skip listed numbers (PR, owner).** At acceptance, entries on either list are **skipped**, like duplicates: they are not sent, not counted against quotas and not counted in `recipient_count`; they are counted in the new `opted_out_count` of the blast (public API and portal) and of the portal review step (`blast-previews`). Skipped entries are stored after the blast's other recipients (positions `recipient_count + 1` onwards) without a message, and appear in the recipient list and the CSV report as `rejected` with reason `recipient_opted_out` and no message ID. `status_counts` still sums to `recipient_count`. A blast whose every valid entry is listed is refused whole with `422 recipient-opted-out`. Numbers listed after a blast's acceptance are caught at hand-off (G11-1). The 100,000-entry limit (G10-3) counts skipped entries |
| G11-3 | **Who adds numbers (PR, owner): owners and senders in the portal, API keys through the API.** Portal users with `messages:send` add numbers (one, a pasted list or a CSV or text file) with `POST /portal/v1/opt-outs`; API keys with the `messages:send` scope use `POST /v1/opt-outs`. Every portal role and API keys with `messages:read` read the list (`GET /portal/v1/opt-outs`, `GET /v1/opt-outs`, newest first, cursor pagination, search by number). At most **10,000 numbers per request**; every entry must be a Philippine mobile number (D-043) or the whole request is refused with `400 validation-error`; duplicates and numbers already listed are counted (`duplicate_count`, `already_listed_count`) and left unchanged. The public API requires E.164; the portal also accepts the local forms, as for blasts (G10-6). Adding counts as a submit request for the request-rate limit (G7-1), like other `POST` requests of the public API |
| G11-4 | **Removal (PR, owner): organization owners only, audited.** A new portal permission **`opt_outs:remove`**, held by the Owner role only, allows `DELETE /portal/v1/opt-outs/{opt_out_id}`; a refused attempt is recorded as `denied`, like the other owner-only operations. The public API cannot remove numbers. Numbers on the platform-wide list cannot be removed by customers |
| G11-5 | **Platform-wide list (PR, defaults stated to the owner on 2026-12-10).** It belongs to no organization, is **never shown to customers** (no endpoint lists or reveals it; a refused message only says that the recipient is on *an* opt-out list), and until the admin application (Group 8) exists it is maintained only with the local tool: `smsctl platform-opt-out add|remove|list` |
| G11-6 | **Audit.** Every change of either list is recorded in the same transaction. Organization lists: security audit events `opt_out.add` and `opt_out.remove` (readable by owners in the portal's audit log), with the number of entries changed and, when one number changed, the number **masked** (`+63917****567`); the actor is the portal user or the **API key** (new actor type `api_key`). Platform list: platform security events `opt_out.platform_add` and `opt_out.platform_remove` (via `smsctl`), with the same details. Full numbers are never written to the audit log or to logs. A request that adds nothing records nothing |
| G11-7 | **Database.** `opt_outs` (tenant-owned, forced RLS with the standard tenant policy; unique per organization and number; composite foreign keys to the portal user or API key that added it) and `platform_opt_outs` (platform-owned, keyed by number). `blasts.opted_out_count` and `blast_recipients.opted_out` added; the blasts entry-limit check now includes skipped entries. `sms_app` may read, add and delete entries (column privileges only; it cannot set an entry's ID or time). Retention class: *opt-out records* (personal data); periods remain undefined (D-099, D-122). The migration sets `lock_timeout`; its down migration keeps the audit events and the wider audit checks (`AGENTS.md` §10.9) |
| G11-8 | **Excluded (PR).** Keyword opt-out (STOP replies) — it needs inbound messages (MVP-15, Post-MVP) and M360's inbound support is unconfirmed; consent records and the legal distinction between marketing and transactional messages (D-122, open); imports from external do-not-contact registries; expiry of entries; status callbacks; Group 8 admin pages for the platform list. Opt-out lists apply to every message type, OTPs included, until D-122 is decided |
| G11-9 | **Ordering.** The group's branch starts from `main` after Group 10 (PR #27) merged; its pull request targets `main` |

## 30. Phase 4 Group 12 — status callbacks (webhooks) (2026-12-10)

On 2026-12-10 the owner authorized this group ("start the status callbacks group next") and answered its four design
questions (where the callback URL is set, which events, how long to retry, what owners see in the portal). It implements
item (3) of M360-6 and MVP-18, which was Post-MVP until M360-6 reversed the deferral, and **settles the webhook part of
D-099** (webhook semantics). The product-scope decisions below (G12-1 to G12-4 and G12-11) are **owner-approved, pending
partner ratification (PR)** under governance rule G1
([§17](#17-owner-decisions--business-decisions-review-phase-2-ex-9-2026-11-26)); the others are engineering decisions within
them, following `AGENTS.md` §12, the [security baseline](../security/security-baseline.md) (signed payloads, SSRF
protection) and [messaging reliability §2.4](../architecture/messaging-reliability.md) (customer webhooks are
at-least-once and carry an event ID). No ADR status changed. Verified against local test receivers only.

| # | Decision |
| - | -------- |
| G12-1 | **Callback endpoints per organization, managed in the portal (PR, owner).** An organization registers **at most 5** HTTPS endpoints (URL of at most 2,048 characters, optional description of at most 100). Every endpoint that is enabled receives every event of the organization: messages sent through the public API, the portal and blasts alike. There is **no per-request callback URL**, and the public API has no endpoint-management operations. Only organization owners manage endpoints, with the new portal permission **`webhooks:manage`** (Owner role only); a refused attempt is recorded as `denied`, like the other owner-only operations |
| G12-2 | **Events: every customer-visible status change (PR, owner).** One `message.status_changed` event is recorded **in the same transaction** as each change of a message's customer-visible status after acceptance (`provider_accepted`, `submission_uncertain`, `delivered`, `undelivered`, `unknown`, `rejected`, `failed`), for every message including blast messages (transactional outbox, `AGENTS.md` §11.1). Internal changes that keep the same customer-visible status (for example a retry back to the queue) produce no event. An event is recorded only if the organization has at least one enabled endpoint at that moment; it is then delivered to each of them. A `webhook.test` event is sent when an owner asks for one. There are no blast-level events |
| G12-3 | **Delivery and retries: at-least-once, 24 hours (PR, owner).** Each event is delivered to each endpoint **at least once**; receivers deduplicate with the event ID (`webhook-id`). Any `2xx` response within **10 seconds** is success. Anything else — another status, a redirect (redirects are not followed), a timeout, a connection or TLS error, or a refused destination — is retried with exponential backoff and jitter (from 30 seconds, doubling, at most 1 hour apart) until **24 hours** after the event was recorded; the delivery is then `failed` and stays visible in the delivery log. Callbacks are **not ordered**: a receiver applies `status_updated_at` and the precedence of final statuses, as when polling. Polling `GET /v1/messages/{message_id}` remains available and authoritative |
| G12-4 | **Portal (PR, owner).** A *Status callbacks* page for owners (`/webhooks`): add an endpoint (the signing secret is shown **once**), enable or disable it, change its description, delete it, rotate its secret (the new secret is shown once and the old one stops working immediately), send a test event, and see the **delivery log** of each endpoint (newest first: event, message, status, delivery state, number of attempts, last response code or error, last and next attempt). There is no manual resend. Adding an endpoint and rotating a secret require the owner's current password, like creating an API key (G4-7) |
| G12-5 | **Signing (engineering).** Callbacks follow the *Standard Webhooks* convention so that receivers can use existing libraries: headers `webhook-id` (the event ID), `webhook-timestamp` (Unix seconds) and `webhook-signature` (`v1,` followed by the Base64 HMAC-SHA256 of `{webhook-id}.{webhook-timestamp}.{body}`), with a per-endpoint secret `whsec_` + Base64 of 32 random bytes. Receivers should refuse timestamps more than 5 minutes old (replay protection) and compare signatures in constant time. The body is JSON: `id`, `type`, `created_at` and `data` (for `message.status_changed`: the message's `message_id`, `client_reference`, `to`, `sender_id`, `blast_id`, `status`, `status_category`, `status_reason` and `status_updated_at`, the same fields and values as the public API's message). The message text is never sent. The callbacks are described in their own contract, `contracts/openapi/status-callbacks-v1.yaml` (OpenAPI `webhooks`), kept out of the public API contract so that no server code is generated for them |
| G12-6 | **Destination protection (engineering, SSRF).** An endpoint URL must use `https`, have no user information or fragment, and its host may not be a literal private, loopback, link-local, unique-local, multicast, unspecified or cloud-metadata address. Because names can change, **every address a host resolves to is checked again at connection time**, by the dialer, and a refused address fails the attempt (`blocked_destination`). For local development and tests only, `WEBHOOK_ALLOW_PRIVATE_DESTINATIONS=true` permits `http` and private addresses; it is **refused in production** |
| G12-7 | **Secrets at rest (engineering).** Signing secrets must be readable by the platform to sign callbacks, so they cannot be hashed like API keys: they are **encrypted** with AES-256-GCM (Go standard library) under a 32-byte key from `WEBHOOK_SECRET_KEY` (Base64), which the API and the dispatcher both need. Without it, webhooks are unavailable: the portal answers `503 webhooks-unavailable` and the dispatcher does not deliver callbacks (no events are lost: they wait). Rotating `WEBHOOK_SECRET_KEY` itself is not supported yet (open item). Secrets are never logged or written to the audit log |
| G12-8 | **Process and limits (engineering).** Callbacks are delivered by the **dispatcher** process (data plane), never inside a database transaction: a delivery is claimed with a lease, sent, and its outcome recorded in a second transaction; a crash in between causes a retry, which at-least-once allows. Concurrency is bounded (`WEBHOOK_CONCURRENCY`, default 8); the per-attempt timeout is `WEBHOOK_TIMEOUT` (default and maximum 10 seconds). Response bodies are read up to 4 KiB and discarded. Disabling an endpoint marks its pending deliveries `failed` (`endpoint_disabled`); deleting an endpoint deletes its deliveries and delivery log with it |
| G12-9 | **Audit.** Changes to endpoints are recorded in the security audit log in the same transaction: `webhook_endpoint.create`, `webhook_endpoint.update`, `webhook_endpoint.delete` and `webhook_endpoint.rotate_secret`, with the endpoint as target and its **host** only (a URL's path or query may contain the customer's own tokens). Sending a test event is not audited. Individual deliveries are not audited; they are in the delivery log |
| G12-10 | **Database.** `webhook_endpoints`, `webhook_events` and `webhook_deliveries`, all tenant-owned with forced RLS and the standard tenant policy; deliveries are unique per event and endpoint and are deleted with their endpoint. `sms_app` gets column privileges only. Retention class: *message metadata* (events reference messages and carry their status); retention periods remain undefined, so nothing expires yet (open item, as for messages). The migration sets `lock_timeout`; its down migration keeps the audit events and the wider audit checks (`AGENTS.md` §10.9) |
| G12-11 | **Excluded (PR).** A callback URL per request or per API key; manual resend; filtering events per endpoint; blast-level events; inbound messages; overlapping old and new secrets during rotation; mutual TLS or other receiver authentication; a public-API operation to manage endpoints; expiry of old events and deliveries; credits and charging |
| G12-12 | **Ordering.** The group's branch starts from `main` after Group 11 (PR #28) and the receipt fix (PR #29) merged; its pull request targets `main` |

## 31. Phase 4 Group 13 — prepaid credits (2026-12-10)

On 2026-12-10 the owner authorized this group ("start the credits group next") and answered its four design questions
(how money is stored, when a message is charged, how rates and top-ups are entered without an admin portal, and what
happens when the balance is too low). It implements item (4) of M360-6: the prepaid balance and ledger (MVP-20), one
flat rate per organization (MVP-21) and the client's transaction history (MVP-22), on the provisional billing rules of
[§17.4](#174-charging-refunds-balance-and-pricing-all-pending-partner-approval). Pricing and billing rules need
business-partner approval: the decisions labelled **OP** below are **owner-approved, pending partner approval**, and no
partner approval is recorded (governance rule G1, [§17](#17-owner-decisions--business-decisions-review-phase-2-ex-9-2026-11-26)).
The others are owner engineering decisions. **Non-production only:** a rate entered with `smsctl` is not an approved rate
(D-084 3), so gate PG-5 (no message sent with a missing or unapproved rate) is not met by this group; production billing
also needs Group 8's Finance role and the external evidence of G2. No real payment is taken. Verified against the
simulators only.

| # | Decision |
| - | -------- |
| G13-1 | **Money (owner; ADR-0019 option B, D-092, D-093).** Every amount and rate is in **Philippine pesos (PHP)** (D-081) and stored as a **whole number of ₱0.0001** (`bigint` in PostgreSQL, `int64` in Go): ₱1 = 10,000 units. A client rate is per segment, with at most **4 decimals**, greater than zero and at most ₱100.0000 (an engineering bound against typing errors). A message's price is **rate × its segment count** and a blast's is that price × its sending recipients: products of whole numbers, so **nothing is ever rounded** (D-093 needs no rounding rule under this model). Amounts cross APIs as **decimal strings with exactly 4 decimals** (`"12.3550"`), never JSON numbers; the portal only formats them (financial integrity F1–F3, §3.1). The scale is revisited when actual M360 or telco rates are known (F4); changing it needs a data migration |
| G13-2 | **Balance and ledger (engineering; ADR-0011 option B).** Each organization has one **balance** (`available` and `reserved`) and an **append-only ledger**. Every change to the balance is a ledger entry written in the same transaction, recording the amount and the balance after it: `top_up` and `adjustment` (positive or negative, with a reason) change `available`; `reservation` moves an amount from `available` to `reserved`; `charge` removes a reserved amount (the message is paid for); `release` returns a reserved amount to `available`. There are no `refund` or `reversal` entries yet (no automatic refunds, G13-4). The database enforces `available >= 0` and `reserved >= 0`; entries are never updated or deleted (the application role may only insert and read them); the balance always equals the sum of its entries, which `smsctl billing show` verifies |
| G13-3 | **Rates (OP; MVP-21, D-084 1–2).** One rate per organization per segment, the same for every destination network, encoding and volume. Setting a rate creates a new **version**, effective immediately for messages and blasts accepted afterwards; versions are never edited. Every reserved message records the rate version and the amount reserved, so a later rate change never alters the price of an accepted message. **An organization without a rate cannot send**: the message or blast is refused with `402 rate-not-configured` (PG-5 at runtime; nothing is stored) |
| G13-4 | **When a message is charged (OP; D-080, D-083 1–4).** At **acceptance**, the message's price is **reserved** (for a blast, the whole blast's price at once, G13-5). It is **charged** when the message reaches provider acceptance (`provider_accepted`, or `delivered` or `undelivered` reported directly after an uncertain submission). The reservation is **released** when the message ends `rejected` or `failed` before provider acceptance (including a recipient opted out at hand-off and a message expired before submission). While `submission_uncertain` it **stays reserved** (D-083 3; its final treatment remains open, D-096). A message that is `undelivered` or `unknown` after provider acceptance stays charged: there is **no automatic refund**; corrections are manual adjustments with a reason (D-083 2, 4, 5). Each charge and release is written in the same transaction as the status change and happens at most once per message (a conditional update of the message's reservation and a unique entry per message and type), so duplicate or late receipts never charge or release twice (D-083 6). Messages accepted before this group have no reservation and are never charged |
| G13-5 | **Insufficient balance (OP; D-146, D-094c).** A message, or a whole blast, whose price is more than the **available** balance is **refused whole** with `402 insufficient-credit`: nothing is stored and the idempotency key is not recorded, so the same request can be retried after a top-up. There are no partial blasts. Recipients skipped because they opted out are not reserved. The check and the reservation happen in the acceptance transaction under a lock on the balance row, so concurrent requests never spend more than the balance. The quota checks (G7-9) come first; `429 quota-exceeded` and `402` stay distinct |
| G13-6 | **Administration with `smsctl` (owner; development and test).** Until the admin portal's Finance pages exist (Group 8), rates, top-ups and corrections are entered with `smsctl billing`: `set-rate` (a new rate version), `top-up` (an amount and a unique reference per organization, such as a payment reference), `adjust` (a positive or negative amount and a reason) and `show` (balance, rate, recent entries and the ledger check). Each change is one ledger entry or rate version and one security audit event (`billing.rate_set`, `billing.top_up`, `billing.adjust`; system actor, via `smsctl`) in the same transaction. A top-up with a reference already used is refused, so a repeated command never credits twice |
| G13-7 | **What customers see (OP; MVP-22, MVP-10).** Owners get a **Billing** page in the portal (new permission `billing:read`, Owner role only): available and reserved balance, the current rate and since when, and the ledger history, newest first (type, amount, balance after, the message or blast, the reference or reason, time). The compose and blast review steps show the **estimated cost**, computed by the server with the shared segmentation function and the current rate, together with the available balance; without a rate they say so. Senders see estimates but not the Billing page. The public API returns `402 insufficient-credit` and `402 rate-not-configured`; it has no balance endpoint (G13-10) |
| G13-8 | **Audit.** Rate changes, top-ups and adjustments are audited (G13-6). Reading the Billing page is not audited, like the usage page (G7). Reservations, charges and releases are not audit events: they are ledger entries linked to their message or blast |
| G13-9 | **Database.** `billing_rates` (rate versions), `billing_balances` (one row per organization), `billing_ledger_entries` (append-only) and `message_charges` (each message's reservation and whether it was charged or released), all tenant-owned with forced RLS and the standard tenant policy. Unique keys make a second charge or release of a message, or a second top-up with the same reference, impossible. `sms_app` gets column privileges only and no `UPDATE` or `DELETE` on ledger entries or rates. Retention class: **financial** (never deleted, `AGENTS.md` §10.9); periods remain undefined. The migration sets `lock_timeout`; its down migration keeps the audit events and the wider audit checks. The balance row is a contention point for very busy organizations (ADR-0011); the capacity group's load tests (PG-10) measure it |
| G13-10 | **Excluded (OP).** Automatic refunds; cash refunds of a balance (D-083 7); postpaid accounts (D-082); invoices, receipts and taxes (D-127); online payment; a public-API balance endpoint; partial blasts; pricing by network, encoding, message type or volume (D-084 1); wholesale (M360) cost tracking and reconciliation; low-balance notifications; the admin portal's Finance pages (Group 8); the final treatment of uncertain messages' reservations (D-096) |
| G13-11 | **Ordering.** The group's branch starts from `main` after the local stack's status callback key (PR #31) merged; its pull request targets `main` |


## 32. Phase 4 Group 14 — fair sending and capacity (2026-12-10)

On 2026-12-10 the owner authorized this group ("start the fair sending group next") and answered its four design
questions (scope, what the throughput limit counts, how the rate is shared, and the load-test target). It implements
item (5) of M360-6 ([§26](#26-owner-decisions--m360-upstream-provider-sms-blasts-and-the-m360-compatible-simulator-2026-12-09)):
fair sending across organizations at M360's throughput, and the load tests that M360-5 requires. M360's contracted
throughput is **unknown** (`AGENTS.md` §11.4, [M360 integration note](../integrations/m360/integration-note.md)): the
limit is a setting, never an assumed value. Decisions labelled **PR** affect product scope and are **owner-approved,
pending partner ratification**; the others are owner engineering decisions. Verified against the simulators only.

| # | Decision |
| - | -------- |
| G14-1 | **Scope (owner).** (1) One **throughput limit** on hand-offs to the provider, shared by every dispatcher; (2) **fair sharing** of that rate between organizations; (3) **several dispatchers** running safely against one database; (4) a **load test** at the target of G14-6 against the simulator. **Excluded:** partitioning and expiry of the message tables (a later group, once retention periods are decided, `AGENTS.md` §10.8); limits per sender ID or per network; weights or service tiers per organization; priority classes other than G14-3; several providers, routing or fallback; automatic scaling; a message broker (ADR-0006 stays deferred: the queue remains `dispatch_jobs` in PostgreSQL) |
| G14-2 | **The limit counts messages per second (owner).** `DISPATCH_MAX_RATE` is the maximum number of **hand-offs to the provider per second**, across all dispatchers; the M360 adapter sends one recipient per request, so a hand-off is one message and one request. Every submission attempt takes one unit, retries included; segments are not counted. `DISPATCH_RATE_BURST` (default: one second's worth) is how many hand-offs may happen at once after an idle period. With `SMS_PROVIDER=m360` the limit is **required and has no default**: its value must come from the M360 agreement (`TODO(telco-confirm)`; how M360 measures throughput is added to the integration note's questions). With the simulator it is optional (unset means no limit). Changing the setting needs a restart of the dispatchers; all of them must use the same value |
| G14-3 | **Fair sharing (owner; PR).** In each dispatch cycle the available rate is shared **equally between the active organizations that have messages waiting**: an organization that needs less than its share gets what it needs, and the rest is shared among the others (max-min fairness). When the rate is smaller than the number of waiting organizations, the organizations take turns from cycle to cycle. Within an organization, **single messages go ahead of blast messages**, then the oldest due message goes first; a large blast never holds up that organization's single messages or another organization's messages. No organization can buy or configure a larger share |
| G14-4 | **Mechanism (engineering).** Each cycle: (1) per organization, the existing recovery and blast expansion, then a count of its due messages (at most `DISPATCH_BATCH_SIZE`, which stays the most one organization can send in one cycle); (2) the dispatcher takes up to the total demand from the shared **token bucket** (`provider_rate_buckets`, one row per provider; refilled at `DISPATCH_MAX_RATE`, capacity `DISPATCH_RATE_BURST`; one short transaction with a row lock, the database clock, `synchronous_commit` off as in G7) and divides it by G14-3; (3) each organization claims its share (`FOR UPDATE SKIP LOCKED`, singles first); tokens not used because another dispatcher claimed the jobs are returned; (4) the claimed messages of all organizations are handed off **interleaved** (one from each organization in turn) through one pool of `DISPATCH_CONCURRENCY` workers; (5) receipts and overdue messages per organization, as before. A token is spent when a job is claimed, before the provider call, so a crash can only under-use the rate, never exceed it. A message refused by the limit simply waits in the queue (back-pressure, `AGENTS.md` §11.3); nothing is failed or expired because of the limit other than by the existing maximum message age |
| G14-5 | **Database (engineering).** `dispatch_jobs` gains `is_blast` (set when a blast's message is created; existing waiting blast jobs are backfilled) and the due-job index becomes `(tenant_id, is_blast, available_at) WHERE completed_at IS NULL`. New platform-owned table `provider_rate_buckets` (provider name, tokens, last refill time): no tenant data, so outside RLS (like `tenants`); `sms_app` may read, insert and update it. Retention class: operational (one row per provider). The migration sets `lock_timeout` |
| G14-6 | **Load-test target (owner engineering decision under PG-10).** The design load target becomes **1,500,000 messages per day** (M360-5), with the TR-3 formula: **375 messages/s sustained for 15 minutes** (design peak) and **750 messages/s for 15 minutes** (stress), 1.3 segments per message on average. This replaces the growth figures of TR-2 and TR-3 (1,000,000 per day; 250 and 500 messages/s) for design and load testing. Results are **development measurements** on the stated hardware against the simulator, not production sizing: PG-10 still requires a re-baseline against validated pilot volume (PG-8) and M360's contracted throughput (PG-1) before production rollout |
| G14-7 | **Load tool (engineering; development and test only).** `cmd/smsload` submits synthetic messages to the public API at a fixed rate for a fixed time through a bounded pool of workers and reports accepted, refused and failed requests and acceptance latency. It refuses a non-loopback API address unless explicitly allowed, uses only the simulator's synthetic numbers, reads API keys from a file and never prints them. Dispatch throughput and queueing delay are measured from the database (submission attempts per second; time from acceptance to hand-off); the procedure and the results are recorded in the [load test notes](../../tests/load/README.md) |
| G14-8 | **Ordering.** The group's branch starts from `main` after prepaid credits (PR #32) merged; its pull request targets `main` |

## 33. Owner decision — Go 1.27.5 security update (2026-12-11)

On 2026-12-11 the owner approved moving the pinned Go toolchain of [§7.1](#71-toolchain) from **1.27.4** to **1.27.5**
("yes, open the Go 1.27.5 PR"). `govulncheck` (the CI "Go vulnerability check") reports four Go standard-library
advisories in 1.27.4 that reach the platform's code, all fixed in 1.27.5: GO-2026-7052 (`net/http/internal/http2`),
GO-2026-7051 and GO-2026-7049 (`net/http`), and GO-2026-7038 (`encoding/json`). The check failed on `main` and on every
pull request once the advisories were published. This is an owner engineering decision; it changes no API, schema or behaviour,
and no dependency of the API module (GO-4).

| # | Decision |
| - | -------- |
| GO-1 | **Go 1.27.5.** The same exact pin everywhere: `toolchain go1.27.5` in `backend/go.mod` and `backend/tools/go.mod` (the `go 1.27` language line is unchanged), `GO_VERSION` in the backend and security CI workflows, and the Go builder image below. The rest of §7.1 stands: the same version locally and in CI, no substitution |
| GO-2 | **Builder image.** `infra/docker/backend.Dockerfile` builds with `golang:1.27.5-trixie`, pinned by its index digest `sha256:523e75d7317f946a01ec5c2be132f9b54a7440a23c82cc1c05410652921e8001` (recorded 2026-12-11). It replaces the Go builder row of the image table in §7; the other images are unchanged |
| GO-3 | **Records stay as they were.** Documents that record what was measured or decided with Go 1.27.4 (the RLS evaluation's evidence base, the load-test environment, §7.1 and the image table) are not rewritten |
| GO-4 | **Tools module.** The same advisory GO-2026-7051 is reported in `golang.org/x/net` v0.62.0 of the code-generation tools module (`backend/tools`, reached through sqlc's WASM plugin fetcher), so it is raised to **v0.64.0**, with `golang.org/x/mod`, `sync`, `sys`, `text` and `tools` moved by minimum version selection, as the module already did for earlier advisories. These are existing indirect dependencies of the code generators, never linked into the platform's binaries; the generated code is unchanged. **Approved by the owner on 2026-12-11** ("yes, approve the x/net bump") |

## 34. Owner decision — local settings file `backend/.env` for native development (2026-12-12)

On 2026-12-12 the owner decided that the backend commands read the local settings file `backend/.env` themselves when
run natively (`go run ./cmd/...`), so that developers on Windows without Docker need not load the file into each
terminal ("Go reads it, dev only"). This is an owner engineering decision on local development tooling; it changes no
API, schema or production behaviour, and adds no dependency (the file is parsed with the standard library).

| # | Decision |
| - | -------- |
| ENV-1 | **Which commands and when.** `api`, `dispatcher`, `migrate`, `smsctl` and `admin` read `.env` from their working directory (`backend/` with `go run`) only when the environment sets `APP_ENV` to `development` or `test`, or does not set it. With any other `APP_ENV` the file is never opened, so a production process never reads it; a file that sets `APP_ENV` to anything but `development` or `test` is refused. A missing file changes nothing. `m360sim`, `smsload` and the integration tests do not read it |
| ENV-2 | **The environment wins.** A variable set in the environment is never replaced by the file, so the Docker Compose stack, CI and anything set in a terminal behave as before |
| ENV-3 | **One file, every role.** The file holds one password per database role (`DB_MIGRATOR_PASSWORD`, `DB_APP_PASSWORD`, `DB_ADMIN_PASSWORD`, `DB_ADMIN_BOOTSTRAP_PASSWORD`, `DB_ADMIN_REVIEW_PASSWORD`). Unless the environment sets `DB_USER` or `DB_PASSWORD`, each command connects as its own role (RLS-4): `migrate` as `sms_migrator`; `api`, `dispatcher` and `smsctl` as `sms_app`; `admin serve` and `admin mfa-rekey` as `sms_admin`, with the reviewer role's password from `DB_ADMIN_REVIEW_PASSWORD`; `admin bootstrap` as `sms_admin_bootstrap`. The file's own `DB_USER` and `DB_PASSWORD` stay the bootstrap superuser's, for the integration tests only, and no command uses them |
| ENV-4 | **Format and errors.** `KEY=VALUE` lines, `#` comments, an optional `export ` prefix, Windows line endings and a byte order mark; unquoted values are trimmed, quoted values are taken as written; no inline comments; a key may appear once; at most 64 KiB. Errors name the file, line and key, never a value. Each command says when it read the file |
