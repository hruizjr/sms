# backend/

The Go backend: one Go module (`github.com/hruizjr/sms/backend`) that builds two executables, `api` and
`migrate` (ADR-0002, ADR-0003). Phase 3 is built in reviewed groups
([decision log §7](../docs/engineering/decision-log.md#7-owner-decisions--phase-3-walking-skeleton-2026-11-25)).

**Current state — Phase 3 Groups 1, 2, 4 and 6, and Phase 4 Group 1:** an HTTP API with configuration,
structured logging, `/healthz`, `/readyz` (which checks PostgreSQL), Prometheus metrics on a separate
loopback-only listener, graceful shutdown, a PostgreSQL connection pool, goose migrations, Go types and Chi
routes generated from the public API contract (not mounted in production; see
[OpenAPI code generation](#openapi-code-generation-public-api-v1)), unit and integration tests, CI, and a
container image for the local Docker Compose stack (Group 6).

**Phase 4 Group 1** ([decision log §18](../docs/engineering/decision-log.md#18-owner-decisions--database-role-separation-and-tenant-registry-phase-4-group-1-2026-11-26))
adds the database foundation: separate database roles for migrations (`sms_migrator`) and the API
(`sms_app`), with checks that refuse unsafe roles; the transaction-local tenant-context helper for
Row-Level Security; the platform-owned tenant registry (the `tenants` table, sqlc queries and the
`internal/tenancy` repository); and the RLS catalog guard in CI.

**Phase 4 Group 2** ([decision log §19](../docs/engineering/decision-log.md#19-owner-decisions--messaging-backend-and-provider-integration-foundation-phase-4-group-2-2026-11-27))
adds the working messaging backend: the public API v1 (`POST /v1/messages`, `GET /v1/messages`,
`GET /v1/messages/{message_id}`) with Bearer API keys, the `dispatcher` executable that hands messages to the
configured provider through the provider-independent interface, the **simulator** provider (the only one;
no real telco adapter, no SMS is ever sent), delivery receipts, and the local administration tool `smsctl`.
See [Messaging](#messaging-phase-4-group-2). **Phase 4 Group 9** ([decision log §27](../docs/engineering/decision-log.md#27-phase-4-group-9--m360-adapter-and-m360-compatible-simulator-2026-12-09)) adds the **M360
adapter** and the **M360-compatible simulator** `m360sim`; the adapter never connects to M360 (see
[M360 adapter](#m360-adapter-phase-4-group-9)). **Phase 4 Group 10** ([decision log §28](../docs/engineering/decision-log.md#28-phase-4-group-10--sms-blasts-2026-12-09))
adds **SMS blasts**: one message text to up to 100,000 recipients through `/v1/blasts` and the client portal (see
[SMS blasts](#sms-blasts-phase-4-group-10)). **Phase 4 Group 11** ([decision log §29](../docs/engineering/decision-log.md#29-phase-4-group-11--opt-out-lists-2026-12-10))
adds **opt-out lists**, checked at acceptance and before each hand-off (see
[Opt-out lists](#opt-out-lists-phase-4-group-11)).

**Phase 4 Group 8, pull request 8.1** ([decision log §25](../docs/engineering/decision-log.md#25-phase-4-group-8--platform-administration-foundation-2026-11-29),
G8-85) adds the identity and audit foundation of platform administration: the separate executable `admin`
(`cmd/admin`, connected as `sms_admin`), internal administrator accounts with mandatory TOTP MFA, recovery codes,
setup links and the one-time bootstrap, admin sessions with fresh-MFA step-up, admin sign-in throttling, the admin
permission matrix and the platform administration audit (see
[Platform administration](#platform-administration-phase-4-group-8-pull-request-81)). Pull request 8.2 adds the admin
portal, pull request 8.3 the administration of organizations, rate limits and quotas, and pull request 8.4 the
platform security events and the reveal of masked source addresses. **Production admin
functionality stays disabled** (G8-24): `admin` refuses to start with `APP_ENV=production`.

## Layout

```
backend/
├── go.mod                      Module github.com/hruizjr/sms/backend; toolchain go1.27.5
├── .golangci.yml               Linter configuration (golangci-lint v2)
├── .env.example                Every configuration variable, with defaults
├── sqlc.yaml                   sqlc configuration (pgx/v5)
├── .dockerignore               Build context rules for infra/docker/backend.Dockerfile
├── tools/                      Separate Go module that version-locks code generators (oapi-codegen, sqlc)
├── cmd/
│   ├── api/main.go             HTTP API: load config → open pool → serve → shut down → close pool
│   ├── migrate/main.go         Migrations: up | status | version | down
│   ├── dispatcher/main.go      Messaging engine: hand-off to the provider, receipts, recovery, reporting window
│   ├── smsctl/main.go          LOCAL admin tool (development/test only): tenants, sender IDs, API keys, portal
│   │                           users, traces
│   ├── smsload/main.go         LOAD tool (development/test only, Group 14): synthetic messages at a fixed rate
│   ├── admin/main.go           Platform administration API (Group 8): serve | bootstrap | mfa-rekey, as sms_admin
│   └── healthcheck/main.go     Container health check: GET http://127.0.0.1:8080/readyz → exit 0/1
├── migrations/                 Versioned goose SQL migrations, embedded into cmd/migrate
├── queries/                    SQL queries for sqlc, one file per module (tenancy, apikeys, messaging, portal,
│                               audit, signinlimit, ratelimit, usage)
└── internal/
    ├── config/                 Environment configuration: parsing, defaults, validation
    ├── database/               PostgreSQL pool (pgxpool): Open, Ping, InTx, InTenantTx, role checks, Close
    │   ├── dbroles/            Role names and provision.sql, the idempotent role provisioning script
    │   ├── dbtest/             Integration-test helper: throwaway, provisioned databases (build tag "integration")
    │   ├── rlsguard/           Row-Level Security catalog guard (run in CI after the migrations)
    │   ├── sqlcgen/            GENERATED by sqlc from queries/ and migrations/ — never edit by hand
    │   └── rlseval/            RLS evaluation spike: tests and benchmark only, synthetic tables (tags "integration,rlseval")
    ├── tenancy/                Tenant registry: create, get, list, activate, suspend, reactivate (no HTTP)
    ├── apikey/                 API keys: issue (shown once, SHA-256 hash stored), authenticate, revoke
    ├── portal/                 Client portal accounts: Argon2id passwords, lockout, server-side sessions, CSRF
    ├── passwordhash/           Bounded Argon2id hashing shared by the portal and admin accounts
    ├── admin/                  Platform administration (Group 8): administrators, TOTP MFA, recovery codes,
    │                           setup links, bootstrap, sessions, throttling, RBAC, platform audit
    ├── auditattest/            Audit-export statement bundles and attestation verification (G8-77; no key pinned)
    ├── ratelimit/              Public API request-rate limits per organization and API key (token buckets)
    ├── usage/                  Usage metering of accepted messages, Asia/Manila counters, organization quotas
    ├── messaging/              Messaging engine: accept (idempotent), status model, segmentation, dispatcher,
    │   │                       receipts; every query inside the tenant's transaction-local context
    │   ├── provider/           PROVISIONAL provider interface, capability model, normalized results (ADR-0012)
    │   │   ├── simulator/      Simulated provider (in-process, synthetic, deterministic scenarios)
    │   │   └── m360/           M360 adapter (Group 9): send API, outcome classification, DLR webhook
    │   │       └── m360sim/    M360-compatible simulator: local fake of M360's documented SMS API
    │   └── providers/          Builds the configured adapter (SMS_PROVIDER); the only place naming adapters
    ├── migration/              goose runner: advisory lock, one transaction per migration
    ├── httpserver/             Router, /healthz and /readyz, problem responses, listeners, shutdown;
    │                           /v1 handlers with API key authentication and contract validation;
    │                           /portal/v1 handlers with session, CSRF and permission checks;
    │                           the separate admin router (/admin/v1 only, its own origin and cookie)
    ├── publicapi/              GENERATED from contracts/openapi/public-api-v1.yaml — never edit by hand
    ├── portalapi/              GENERATED from contracts/openapi/portal-api-v1.yaml — never edit by hand
    ├── adminapi/               GENERATED from contracts/openapi/admin-api-v1.yaml — never edit by hand
    ├── middleware/             Request ID, access log, metrics, panic recovery, security headers, body limit
    └── observability/          slog logger and Prometheus metrics registry
```

Further business modules (identity, billing, …) will be added under `internal/` in later
groups, each owning its own data (AGENTS.md §5, §7.1).

## How the API uses PostgreSQL

```
cmd/api ── config.Load ──▶ database.Open (pgxpool, lazy: no connection yet; every new connection
        │                    runs the application-role check, database.RequireApplicationRole)
        ── startup Ping (bounded by DB_CONNECT_TIMEOUT) ── unreachable: logged, not fatal
                                                         ── unsafe role: the API refuses to start
        ── httpserver.Run
              GET /healthz ──▶ 200 always while the process serves HTTP (no database check)
              GET /readyz  ──▶ listeners serving? ──▶ Ping (bounded: 2 s) ──▶ 200 ready | 503 problem
        ── SIGTERM: stop accepting → finish in-flight requests → close the pool
```

- **One pool per process**, created at startup and shared (AGENTS.md §7.5). Its size is bounded by
  `DB_MAX_CONNS`; requests beyond that wait for a free connection (bounded by their context).
- **Connections are established lazily.** The API starts even if PostgreSQL is down, reports `503` on
  `/readyz`, and recovers by itself when PostgreSQL becomes reachable. Invalid *configuration*, by contrast,
  stops the process at startup.
- **Each connection** has a bounded connect timeout (`DB_CONNECT_TIMEOUT`) and is recycled after
  `DB_MAX_CONN_LIFETIME` or `DB_MAX_CONN_IDLE_TIME`. pgx health-checks idle connections every minute.
- Connections identify themselves with `application_name` `sms-api` or `sms-migrate`
  (visible in `pg_stat_activity`).
- `database.DB.InTx` runs a function in a transaction: commit on success, rollback on error or panic.
- `database.DB.InTenantTx` does the same for tenant-owned data: it validates the tenant ID (a non-nil
  RFC 9562 UUID) before any SQL, then sets `app.tenant_id` **transaction-locally**
  (`set_config(..., true)`) as the first statement. The setting ends with the transaction, so it never
  stays on a pooled connection; it is never set at session level. Every tenant-scoped query must use the
  `pgx.Tx` it receives (for sqlc: `sqlcgen.New(tx)`); a query through any other connection has no tenant
  context and Row-Level Security returns no tenant rows. No tenant-owned table exists yet.
- The API **never runs migrations**. Use `cmd/migrate`.

### Database roles (Phase 4 Group 1, owner decision RLS-4)

| Role | Used by | Attributes and privileges |
| ---- | ------- | ------------------------- |
| bootstrap superuser (`DB_USER` of the PostgreSQL container, `sms` locally) | role provisioning and test helpers only | Superuser. Never used by `api` or `migrate`. |
| `sms_migrator` | `migrate` | Owns the application tables. Not a superuser; no `BYPASSRLS`, `CREATEROLE`, `CREATEDB` or `REPLICATION`; no role memberships. Database: `CONNECT`. Schema `public`: `USAGE`, `CREATE`. Does not own the database or the schema. |
| `sms_app` | `api` | Owns nothing. Not a superuser; no `BYPASSRLS`, `CREATEROLE`, `CREATEDB` or `REPLICATION`; no role memberships. Database: `CONNECT` only (no `TEMPORARY`, no `CREATE`). Schema `public`: `USAGE` only. Table privileges are granted per table by the migration that creates it, never `TRUNCATE`. |
| `sms_admin` | `admin` (Group 8, G8-19) | The same attributes and limits as `sms_app`; it receives only the privileges the Group 8 migration grants on the admin tables (no tenant table), never `TRUNCATE`. `admin` refuses any other role by name. |
| `sms_admin_bootstrap` | `admin bootstrap` only (G8-42, G8-48) | The same attributes and limits; only `INSERT` on administrators, setup links, the bootstrap guard and the platform audit, and the `SELECT` of the existence check. Created able to log in; the database administrator disables it (`NOLOGIN`) after the bootstrap, and provisioning never re-enables it. |

- **Provisioning:** [`internal/database/dbroles/provision.sql`](internal/database/dbroles/provision.sql), an
  idempotent script run by a superuser in the application database. It never drops a role or data, sets no
  password (the caller does), and fails without changing anything if it finds an unsafe state (memberships,
  an application role owning the database or a schema, objects in `public` owned by another role). Locally
  it runs from [`infra/local/postgres-init/10-sms-roles.sh`](../infra/local/postgres-init/10-sms-roles.sh)
  (fresh volumes automatically; existing volumes by the documented upgrade command, see
  [`infra/local/README.md`](../infra/local/README.md)). Production provisioning is **not** part of this group.
- **The API checks its role on every new connection** and refuses a role that is a superuser, has
  `BYPASSRLS`, `CREATEROLE`, `CREATEDB` or `REPLICATION`, is a member of another role, owns the database, a
  schema, a table or a function, may create schemas or objects, or has `TRUNCATE` on any table. At startup
  this is fatal (the API exits with the reasons); later, an unsafe connection is closed and `/readyz` fails.
- **`migrate` checks its role** before every command and refuses a superuser or a role with `BYPASSRLS`,
  `CREATEROLE`, `CREATEDB`, `REPLICATION` or role memberships, so tables are always owned by `sms_migrator`.
- Because tenant-owned tables will use `FORCE ROW LEVEL SECURITY`, the migration role (their owner, with
  `NOBYPASSRLS` by owner decision G1-9) is subject to their policies for its ordinary data queries; a test
  proves it. No role has a blanket RLS bypass. A future cross-tenant data migration needs a separately
  designed, controlled procedure, approved when it is needed.

### Liveness vs. readiness

| Endpoint | Question it answers | Depends on PostgreSQL? | Use it for |
| -------- | ------------------- | ---------------------- | ---------- |
| `GET /healthz` | Is the process alive and serving HTTP? | **No** | Restarting a hung process. A database outage must not restart the API. |
| `GET /readyz` | Can this instance serve requests now? | **Yes** (ping, 2 s timeout) | Routing traffic. `503` while starting, shutting down, or when PostgreSQL is unreachable. |

`/readyz` returns the same generic problem document for every failure. The cause (for example
`connection refused` or an authentication error) is logged server-side once when readiness starts failing
(`readiness check failed`) and once when it recovers (`readiness check recovered`); it is never returned
to the client. Under heavy load, a readiness ping waits for a free pool connection, so `/readyz` can
report `503` when the pool is exhausted.

## Endpoints

| Listener | Endpoint | Behaviour |
| -------- | -------- | --------- |
| Application | `GET /healthz` | Liveness. `200 {"status":"ok"}` while the process runs. Checks no dependencies; reveals no configuration. |
| Application | `GET /readyz` | Readiness. `200 {"status":"ready"}` when both listeners are serving **and** PostgreSQL answers a ping within 2 s; otherwise `503` problem. |
| Metrics | `GET /metrics` | Prometheus exposition format. Not served on the application listener. |
| Application | `POST /v1/messages` | Accept one message (`202`; `Idempotency-Key` required). Permission `messages:send`. |
| Application | `GET /v1/messages/{message_id}` | Current status of one message of the caller's tenant (`404` otherwise). Permission `messages:read`. |
| Application | `GET /v1/messages` | The caller's messages, newest first, cursor pagination and filters. Permission `messages:read`. |
| Application | `POST /v1/blasts` | Accept an SMS blast (`202`; `Idempotency-Key` required; body up to 4 MiB). Permission `messages:send`. |
| Application | `GET /v1/blasts`, `GET /v1/blasts/{blast_id}`, `GET /v1/blasts/{blast_id}/recipients` | The caller's blasts, one blast's progress and counts per status, its recipients with their statuses (cursor pagination, status filter). Permission `messages:read`. |
| Application | `POST /v1/opt-outs`, `GET /v1/opt-outs` | Add up to 10,000 numbers to the organization's opt-out list (`messages:send`); read it, newest first, search by number (`messages:read`) (Phase 4 Group 11). |
| Application | `POST`, `GET`, `DELETE /portal/v1/session` | Client portal sign-in (sets the session cookie), current session (user, organization, permissions, CSRF token), sign-out. |
| Application | `GET /portal/v1/sender-ids`, `POST /portal/v1/message-estimates` | The organization's approved sender IDs; encoding and segment estimate from the shared segmentation function. |
| Application | `GET`, `POST /portal/v1/messages`, `GET /portal/v1/messages/{message_id}` | Portal list, submission (same engine and idempotency as `/v1`) and detail with customer-visible status history. |
| Application | `GET`, `POST /portal/v1/api-keys`, `DELETE /portal/v1/api-keys/{api_key_id}` | Owners only: list the organization's API keys (metadata only), create one (the full key is in the `201` response only), revoke one (Phase 4 Group 4). |
| Application | `GET /portal/v1/audit-events` | Owners only: the organization's security audit log (Phase 4 Group 6). |
| Application | `POST /portal/v1/blast-previews`, `GET`, `POST /portal/v1/blasts`, `GET /portal/v1/blasts/{blast_id}`, `GET /portal/v1/blasts/{blast_id}/recipients`, `GET /portal/v1/blasts/{blast_id}/reports` | SMS blasts in the portal: review (nothing stored), send (`messages:send`), list, read, recipients and the CSV report (`messages:read`) (Phase 4 Group 10). |
| Application | `GET`, `POST /portal/v1/opt-outs`, `DELETE /portal/v1/opt-outs/{opt_out_id}` | The organization's opt-out list: every role reads it, owners and senders add numbers (`messages:send`), owners remove them (`opt_outs:remove`, audited) (Phase 4 Group 11). |
| Application | `GET /portal/v1/usage` | Every role (`usage:read`): accepted messages and segments by Asia/Manila day and month, and the configured quotas with their use (Phase 4 Group 7). |

The `/v1` endpoints follow [`contracts/openapi/public-api-v1.yaml`](../contracts/openapi/public-api-v1.yaml)
exactly. Not implemented (no features yet):

- **Billing and credit enforcement.** No credit is checked or reserved; `402 insufficient-credit` is reserved in
  the contract and never returned.

Opt-out lists are enforced since Phase 4 Group 11 (`422 recipient-opted-out`, status reason `recipient_opted_out`;
[below](#opt-out-lists-phase-4-group-11)).

Request-rate limits (`429 rate-limited`) and usage quotas (`429 quota-exceeded`) are implemented (Phase 4 Group 7,
below). A quota refusal is a `429`, never a `402`.

Errors use RFC 9457 problem documents (`application/problem+json`) with type `about:blank`, the
HTTP status title, a fixed client-safe detail, and the request ID. Internal error text, panic values,
database errors, and stack traces are never returned. The public API's own problem types
(`https://api.example.invalid/problems/<slug>`, contract §5) are used by the `/v1` endpoints.

A recovered panic is logged as one `panic recovered` entry with the request ID, method, route, the
panic value's Go **type** (`panic_type`), and a stack of function names with `file:line` positions.
The raw panic value is **never logged**, because it may contain connection strings, credentials,
tokens, or personal data; the stack omits argument values for the same reason.

## Configuration

Both executables read the same environment variables. Defaults are safe for local development (all
listeners and the database host are on `127.0.0.1`). Invalid values stop the process at startup with an
error naming each offending variable; the error never contains the database password. See also
[`.env.example`](.env.example).

**Local settings file `backend/.env`** (owner decision ENV-1 to ENV-4,
[decision log §34](../docs/engineering/decision-log.md#34-owner-decision--local-settings-file-backendenv-for-native-development-2026-12-12)).
In development and test, `api`, `dispatcher`, `migrate`, `smsctl` and `admin` also read `.env` from the directory they
run in (`backend/` with `go run`); create it from [`.env.example`](.env.example). It is never opened when `APP_ENV` in
the environment is anything other than `development` or `test`, and a variable set in the environment always wins over
the file. The file holds one password per role, and each command connects as its own role (`migrate` as
`sms_migrator`; `api`, `dispatcher` and `smsctl` as `sms_app`; `admin` as `sms_admin`, `admin bootstrap` as
`sms_admin_bootstrap`) unless `DB_USER` or `DB_PASSWORD` is set in the environment. The file's own `DB_USER` and
`DB_PASSWORD` are the bootstrap superuser's, used only by the integration tests (which do not read the file). Each
command prints `settings read from .env` when it used the file.

| Variable | Default | Rules |
| -------- | ------- | ----- |
| `APP_ENV` | `development` | `development`, `test`, or `production` |
| `HTTP_ADDR` | `127.0.0.1:8080` | `host:port`; host empty (all interfaces), `localhost`, or an IP; port 1–65535 |
| `HTTP_READ_TIMEOUT` | `15s` | Positive Go duration (`5s`, `1m30s`) |
| `HTTP_READ_HEADER_TIMEOUT` | `5s` | Positive duration, not greater than `HTTP_READ_TIMEOUT` |
| `HTTP_WRITE_TIMEOUT` | `15s` | Positive duration |
| `HTTP_IDLE_TIMEOUT` | `60s` | Positive duration |
| `SHUTDOWN_TIMEOUT` | `15s` | Positive duration; graceful-shutdown deadline for in-flight requests |
| `METRICS_ADDR` | `127.0.0.1:9090` | `ip:port` with a **loopback IP** (`127.0.0.1`, anything in `127.0.0.0/8`, or `[::1]`); must not share the application listener |
| `LOG_FORMAT` | `text` in development, otherwise `json` | `text` or `json` |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `DB_HOST` | `127.0.0.1` | One host name or IP address (no spaces, no host lists) |
| `DB_PORT` | `5432` | 1–65535 |
| `DB_NAME` | `sms` | Database name; at most 63 bytes |
| `DB_USER` | `sms` | Role name; at most 63 bytes. Set it to `sms_app` for `api` and `sms_migrator` for `migrate` (each process refuses an unsafe role; see "Database roles"). |
| `DB_PASSWORD` | **none — required** | Secrets have no default (AGENTS.md §7.7). Read verbatim (spaces are kept). Never logged or printed. |
| `DB_SSLMODE` | `disable` in development and test; `verify-full` in production | `disable`, `require`, `verify-ca`, `verify-full`. `disable` is **rejected in production**. `allow`/`prefer` are not accepted because they silently fall back to plaintext. For `verify-ca`/`verify-full`, provide the CA with the standard `PGSSLROOTCERT` variable. |
| `DB_MAX_CONNS` | `10` | 1–100. Maximum pooled connections **per process**; the sum over all processes must stay below the server's `max_connections`. |
| `DB_MIN_CONNS` | `0` | 0–`DB_MAX_CONNS`. Connections kept open while idle. |
| `DB_CONNECT_TIMEOUT` | `5s` | Positive duration. Time to establish one connection (TCP, TLS, authentication); also bounds the startup ping. |
| `DB_MAX_CONN_LIFETIME` | `1h` | Positive duration. Connections are replaced after this age (picks up failovers and password rotation). |
| `DB_MAX_CONN_IDLE_TIME` | `30m` | Positive duration. Idle connections are closed after this time. |

Messaging (Phase 4 Group 2; `api` reads `SMS_PROVIDER` for the provider's capabilities, `dispatcher` reads all):

| Variable | Default | Rules |
| -------- | ------- | ----- |
| `SMS_PROVIDER` | `simulator`; **none** in production | `simulator` or `m360`. Both are **refused in production** (decision S6, PG-6; G9-5); the dispatcher refuses to start without a provider. |
| `M360_BASE_URL` | none (required with `m360`) | `http(s)://host[:port]`, no path. **Refused if it points at `m360.com.ph`** until production use is approved; use the M360-compatible simulator |
| `M360_APP_KEY`, `M360_APP_SECRET` | none (required with `m360`) | Secrets: never logged. Synthetic values only (simulator) |
| `M360_DLR_LISTEN_ADDR` | `127.0.0.1:8091` | Listen address of the delivery-report webhook, run by the dispatcher |
| `M360_DLR_TOKEN` | none (required with `m360`) | Secret path token of the webhook (`/m360/dlr/<token>`): at least 32 characters, no `/ ? # %` or spaces |
| `M360_DLR_ALLOWED_SOURCES` | empty (any source) | Optional comma-separated IP addresses or CIDR ranges allowed to call the webhook (checked against the TCP peer) |
| `M360_REPORT_WINDOW` | `0` (disabled) | Reporting window after which a submitted message without a final report becomes `unknown`; M360 documents none |
| `SIMULATOR_RECEIPT_DELAY` | `1s` | Synthetic delay before the simulated receipt (`0` allowed) |
| `SIMULATOR_MAX_SEGMENTS` | `0` (unknown, not enforced) | 0–1000; a synthetic segment limit enforced at acceptance (`422 message-too-long`) |
| `SIMULATOR_REPORT_WINDOW` | `0` (disabled) | Synthetic reporting window: a submitted message without a final report after it becomes `unknown`. There is no universal default. |
| `DISPATCH_POLL_INTERVAL` | `500ms` | Pause between dispatch cycles |
| `DISPATCH_BATCH_SIZE` | `20` | 1–500 jobs, receipts or sweeps per tenant and cycle |
| `DISPATCH_CONCURRENCY` | `4` | 1–64 submissions in flight per dispatcher |
| `DISPATCH_SUBMIT_TIMEOUT` | `10s` | One provider hand-off |
| `DISPATCH_LEASE` | `1m` | Must exceed `DISPATCH_SUBMIT_TIMEOUT`. A claimed job's reservation; an attempt still in progress after it is abandoned and becomes `submission_uncertain` |
| `DISPATCH_MAX_ATTEMPTS` | `5` | 1–100 hand-off attempts after definite "not sent" outcomes (`retries_exhausted` after the last) |
| `DISPATCH_RETRY_BASE_DELAY`, `DISPATCH_RETRY_MAX_DELAY` | `2s`, `5m` | Exponential backoff with jitter between attempts |
| `DISPATCH_MAX_MESSAGE_AGE` | `24h` | A message not handed over this long after acceptance fails with `expired_before_submission` |
| `DISPATCH_MAX_RATE` | none: no limit with `simulator`; **required** with `m360` | Number > 0, at most 100000: the most **hand-offs to the provider per second, across all dispatchers** (Phase 4 Group 14, G14-2). Every submission attempt counts, retries included; segments do not. With `m360` the value must come from the M360 agreement (`TODO(telco-confirm)`); the `api` validates it too, because it reads the same provider settings. All dispatchers must use the same value; a change needs a restart. See "Fair sending" |
| `DISPATCH_RATE_BURST` | one second's worth (`DISPATCH_MAX_RATE` rounded up) | 1–100000; needs `DISPATCH_MAX_RATE`. How many hand-offs may happen at once after an idle period (the bucket's capacity) |

The dispatch values are engineering defaults for local development, not telco terms.

Status callbacks (Phase 4 Group 12; `api` reads the key and `WEBHOOK_ALLOW_PRIVATE_DESTINATIONS`, `dispatcher` reads all):

| Variable | Default | Rules |
| -------- | ------- | ----- |
| `WEBHOOK_SECRET_KEY` | none (callbacks off) | Base64 of exactly 32 random bytes (AES-256-GCM key that encrypts every endpoint's signing secret at rest). A secret: never logged, never in an error. Without it the portal lists, changes and deletes endpoints but answers `503 webhooks-unavailable` to create, rotate and test, and the dispatcher delivers no callbacks. Both processes need the same key. Losing it makes every stored secret unreadable (owners then replace each secret). |
| `WEBHOOK_CONCURRENCY` | `8` | 1–64 callbacks in flight per dispatcher |
| `WEBHOOK_TIMEOUT` | `10s` | Positive duration, at most `10s` (G12-3): one callback request, connection included |
| `WEBHOOK_ALLOW_PRIVATE_DESTINATIONS` | `false` | `true` allows `http` and private, loopback and link-local destinations, for local testing only. **Refused in production.** The dispatcher logs a warning at start when it is set. |

Security (Phase 4 Group 6; `api` only):

| Variable | Default | Rules |
| -------- | ------- | ----- |
| `TRUSTED_PROXIES` | **required in production**; elsewhere empty (none) | The actual IP addresses or CIDR prefixes of the reverse proxies or load balancers in front of the API (comma-separated, at most 64), or `none` when clients connect directly. Only a request whose direct peer is listed has its `X-Forwarded-For` read (see "Client IP addresses"). In production the API **refuses to start** when it is unset or blank. Refused: malformed entries, empty entries, host names, zones, IPv4-mapped forms, `/0`, entries broader than an IPv4 `/8` or an IPv6 `/32` (unless allowed below), and entries that together cover every address of a family (for example `0.0.0.0/1,128.0.0.0/1`), even when broad ranges are allowed. |
| `TRUSTED_PROXIES_ALLOW_BROAD_RANGES` | `false` | `true` accepts entries broader than an IPv4 `/8` or an IPv6 `/32`; the API then logs a `SECURITY WARNING` naming them at every start. |
| `SIGNIN_FAILURE_LIMIT_IPV4` | `100` | 1–1000000 failed sign-ins per IPv4 address and window |
| `SIGNIN_FAILURE_LIMIT_IPV6_64` | `100` | 1–1000000 failed sign-ins per IPv6 `/64` and window |
| `SIGNIN_FAILURE_LIMIT_IPV6_48` | `500` | 1–1000000 failed sign-ins per IPv6 `/48` and window; at least the `/64` limit |
| `SIGNIN_FAILURE_WINDOW` | `15m` | 1m–24h |
| `SIGNIN_REQUEST_RATE` | `10` | sign-in requests per second per IPv4 address or IPv6 `/64` (token bucket refill), > 0 and ≤ 10000 |
| `SIGNIN_REQUEST_BURST` | `100` | 1–1000000 (token bucket capacity) |
| `PASSWORD_HASH_CONCURRENCY` | `4` | 1–256 Argon2id computations at once (memory: 19 MiB each) |
| `PASSWORD_HASH_QUEUE` | `32` | 0–100000 callers that may wait for a slot; more are refused at once (`503`) |
| `PASSWORD_HASH_MAX_WAIT` | `1s` | longest wait for a slot (at most 1m), then `503` |

**Sign-in limit defaults (owner decision, decision log §23).** They are initial, configurable values, not
measurements of real traffic; review them once real traffic is observed. 100 **failed** attempts per IPv4 address
or IPv6 `/64` in 15 minutes (500 per IPv6 `/48`) bound password guessing from one source to about 400 guesses an
hour across all accounts, while successful sign-ins use none of the budget, so the users of one office or carrier
NAT are not blocked by each other's sign-ins. The all-attempt token bucket (10 per second, burst 100) bounds the
request rate, and so the password-hashing work, one source can cause.

**Password-hashing defaults (measured here, not in production).** On the 4-vCPU development container used for
this group, Argon2id with the stored parameters (19 MiB, 2 iterations) ran at about 31 hashes per second with one
at a time, 58 per second with 4 at once and 69 per second with 8 (no further gain at 16). The default (4 at once,
32 waiting, at most 1 s) keeps the hashing memory at 76 MiB and the worst queue wait near half a second. **These
limits MUST be measured again on the production hardware before launch** (a production gate).

The `/readyz` ping timeout is fixed at 2 seconds (`httpserver.DefaultReadinessTimeout`).

The processes log only an explicit, non-sensitive startup summary (environment, log settings, listener
addresses, database host, port, name, TLS mode, and pool size) — never the environment wholesale, the
password, or a connection string. The password is held in a `config.Secret`, which prints and logs as
`[REDACTED]`.

## Messaging (Phase 4 Group 2)

**Flow.** `POST /v1/messages` authenticates the API key (the tenant comes from the key only), validates the
request against the contract, and in **one transaction in the tenant's context** stores the message, its body,
its dispatch job (the transactional outbox), its first history entry and its idempotency record. A `202` means
*stored*, nothing more. The `dispatcher` claims due jobs per tenant (`FOR UPDATE SKIP LOCKED` with a lease),
records a submission attempt **before** calling the provider, calls it outside any transaction, and records the
classified outcome. Receipts are stored as received in the platform-owned `provider_receipts` inbox (a receipt
carries only the provider's reference) and are matched inside each tenant's context against that tenant's own
attempts, then applied by precedence. Nothing crosses tenants; no role bypasses row-level security.

**Reliability rules.** Dispatch is at-least-once inside the platform, never exactly-once delivery. A message is
handed over again only after a definite "not sent" outcome. An uncertain outcome (timeout, adapter failure, a
dispatcher crash during the hand-off) becomes `submission_uncertain` and is **never resubmitted or failed
automatically** (D-095 interim rule). Duplicate receipts change nothing; a different final report is recorded
as a conflict and the message is flagged (`has_conflicting_reports`; D-098 is open). `delivered` is reported
only after a provider receipt was processed.

**Provider boundary.** `internal/messaging/provider` is the provisional interface every adapter implements:
`Submit` (classified outcome: accepted with a provider reference, rejected, not sent (retryable or not),
uncertain), `Capabilities` (unknown is the zero value and is never treated as support), and `Run` (normalized
receipts to a durable sink). The engine never names an adapter; `internal/messaging/providers` builds the one
selected by `SMS_PROVIDER`. A future direct telco adapter adds a package and a case there, with its own settings.

**Simulator scenarios** (by destination, synthetic numbers `+6390000000xx`; any other number behaves like `01`):

| Last digits | Behaviour | Resulting status |
| ----------- | --------- | ---------------- |
| `00`–`09` | accepted, one delivered receipt | `delivered` |
| `10` | rejected by the provider | `rejected` (`provider_rejected`) |
| `20` | not sent, retryable, every attempt | `failed` (`retries_exhausted`) |
| `25` | not sent, permanent | `failed` (`permanent_submission_error`) |
| `30` | uncertain (simulated timeout) | `submission_uncertain`, never resent |
| `40` / `41` | accepted, undelivered / expired receipt | `undelivered` |
| `50` | accepted, the same receipt twice | `delivered` (the duplicate changes nothing) |
| `60` | accepted, no receipt | `provider_accepted`, then `unknown` after `SIMULATOR_REPORT_WINDOW` |

### M360 adapter (Phase 4 Group 9)

Built from M360's official documentation (*One API Technical Documentation*, M360-L3-AP-001 rev. 1.2.3; summary
in the [M360 integration note](../docs/integrations/m360/integration-note.md)); decisions G9-1 to G9-10 in the
[decision log §27](../docs/engineering/decision-log.md#27-phase-4-group-9--m360-adapter-and-m360-compatible-simulator-2026-12-09). It is used **only against the M360-compatible simulator** until M360 approves the
service application and the owner approves production use. Results are "verified against the M360-compatible
simulator", never against M360.

- **Submission:** `POST {M360_BASE_URL}/v4/sms/send`, one recipient per request, `request_id` = the attempt's UUID
  without hyphens, `dcs` 0 (GSM-7) or 8 (UCS-2). Outcomes: per-recipient `201` accepted; sender ID not provisioned
  or inactive, invalid number, content too long: rejected; insufficient credits, HTTP 401, 404, 410, 503 and other
  4xx: not sent, retried; undocumented 5xx, unreadable answers and timeouts after sending: **uncertain, never
  resent**.
- **Delivery reports:** the dispatcher serves `POST /m360/dlr/<token>` on `M360_DLR_LISTEN_ADDR`. SMS status
  **8 ("acknowledged by the telco") is shown as `delivered`** (owner decision G9-2; M360 does not report handset
  delivery), 16 as `undelivered`, 34 as `undelivered` (expired). JSON only, at most 64 KiB; a report that cannot be
  stored is answered `503` so that M360 retries; reports for other channels or unknown codes are acknowledged
  and counted, not stored.
- **Limit:** M360's documented 10 segments are declared as `MaxSegments`, so longer messages get
  `422 message-too-long` at acceptance (G9-3).
- **Simulator scenarios** (`m360sim`, by the last two digits of `+6390000000xx`; any other valid Philippine number
  is accepted with report 8): `10` invalid number (rejected), `15` insufficient credits (not sent, retried until
  `failed`), `20` service deactivated `503` (not sent), `30` no answer (uncertain), `35` `502` (uncertain), `40`
  report 16, `41` report 34, `50` report 8 twice, `60` no report, `70` report 16 then 8 (conflict).
- **Run it natively:** `go run ./cmd/m360sim` with `M360SIM_APP_KEY`, `M360SIM_APP_SECRET`, `M360SIM_SENDER_IDS`
  and `M360SIM_REPORT_URL=http://127.0.0.1:8091/m360/dlr/<token>`, then the API and dispatcher with
  `SMS_PROVIDER=m360` and the matching `M360_*` values (synthetic). With Compose: the `m360` profile
  ([`infra/local/README.md`](../infra/local/README.md)).

### SMS blasts (Phase 4 Group 10)

Decisions G10-1 to G10-13 in the [decision log §28](../docs/engineering/decision-log.md#28-phase-4-group-10--sms-blasts-2026-12-09).
Code: `internal/messaging/blast.go` (planning, acceptance, reads), `internal/messaging/blast_expansion.go`
(expansion), `internal/httpserver/blasts.go` and `portal_blasts.go`; tables in
`migrations/20261209120000_create_blasts.sql`.

- **Acceptance** (`AcceptBlast`, one transaction): the text, sender ID and every entry are checked with the
  single-message rules; any invalid entry refuses the whole blast (`400`, the first 100 entries listed); duplicates
  are removed (first entry kept). The blast, its text, its distinct recipients and its idempotency record
  (`create_blast`) are stored, then `usage.ReserveBlast` adds all of its messages and segments to the day and month
  counters and checks the quotas: a refusal rolls everything back (`429 quota-exceeded`, reason `quota_exhausted` or
  `blast_exceeds_quota`). Nothing is half-accepted. The portal also normalizes `09…` and `639…` numbers
  (`NormalizeRecipient`); the public API requires E.164.
- **Expansion** (`Dispatcher.expandBlasts`, every cycle, before dispatch, for every tenant): 1,000 recipients per
  chunk, at most 10 chunks per tenant per cycle. One statement per chunk creates the messages (with the blast's
  acceptance time), their texts, dispatch jobs, `queued` history entries and usage records (the counters were
  already reserved), and links each recipient to its message. The blast row is locked `FOR NO KEY UPDATE SKIP
  LOCKED`, so concurrent dispatchers expand different blasts and never a recipient twice. Expansion errors are
  logged and do not stop dispatch.
- **Status:** `processing` while a message is `accepted` (queued or being handed over) or not created yet,
  `completed` otherwise; counts per customer-visible status, with not-yet-created recipients counted as
  `accepted`.
- **Report:** `GET /portal/v1/blasts/{id}/reports` streams CSV in pages of 1,000 recipients; cells that a
  spreadsheet would read as a formula are prefixed with `'` (E.164 numbers excepted).
- **Opt-out lists** (Group 11): listed entries are skipped at acceptance (`opted_out_count`, stored after the other
  recipients with `opted_out = true` and no message); see the next section.
- **Not implemented:** status callbacks, scheduling, cancelling, credits, fair sending across organizations.

### Opt-out lists (Phase 4 Group 11)

Decisions G11-1 to G11-9 in the [decision log §29](../docs/engineering/decision-log.md#29-phase-4-group-11--opt-out-lists-2026-12-10).
Code: `internal/optout` (adding, listing, removing, both lists, audit), the checks in `internal/messaging/service.go`
(acceptance), `blast.go` (skipping) and `dispatcher.go` (hand-off), `internal/httpserver/optouts.go`; tables in
`migrations/20261210120000_create_opt_outs.sql`.

- **Lists.** `opt_outs` (one per organization, forced RLS) and `platform_opt_outs` (platform-wide, no tenant; never
  exposed to customers). One query (`IsOptedOut`) checks both.
- **Acceptance.** A message to a listed number is refused with `ErrRecipientOptedOut` (`422 recipient-opted-out`)
  before anything is stored. A blast skips listed entries (`opted_out_count`; they do not count against quotas) and is
  refused only when every entry is listed.
- **Hand-off.** `startAttempt` checks both lists after the age check and before recording an attempt: a listed number
  moves the message `queued → rejected` (`recipient_opted_out`, source `dispatcher`), completes its job and logs
  `recipient opted out; message not sent` with the tenant and message IDs only.
- **Changes.** Owners and senders add numbers in the portal, API keys with `messages:send` through `/v1/opt-outs`
  (at most 10,000 per request; any invalid entry refuses the request). Only owners remove numbers
  (`opt_outs:remove`). Each change writes `opt_out.add` or `opt_out.remove` to the organization's audit log in the
  same transaction (counts and a masked number, never a full number; actor the portal user or the API key).
- **Platform list** (development and test only, like all `smsctl` commands; each change is a platform security event
  `opt_out.platform_add` or `opt_out.platform_remove`, `via: smsctl`):

```bash
smsctl platform-opt-out add    --phone-number +639171234567[,09181234567...]
smsctl platform-opt-out remove --phone-number +639171234567
smsctl platform-opt-out list   [--after +639171234567] [--limit 100]
```

### Status callbacks (Phase 4 Group 12)

Decisions G12-1 to G12-12 in the [decision log §30](../docs/engineering/decision-log.md#30-phase-4-group-12--status-callbacks-webhooks-2026-12-10).
Code: `internal/webhook` (endpoints, secrets, URL and address checks, event recording), `internal/webhook/delivery`
(the delivery worker run by `cmd/dispatcher`), `internal/httpserver/portal_webhooks.go`; tables in
`migrations/20261210180000_create_webhooks.sql`. The callbacks are described in
[`contracts/openapi/status-callbacks-v1.yaml`](../contracts/openapi/status-callbacks-v1.yaml).

- **Endpoints.** At most 5 per organization (`webhook_endpoints`, forced RLS), managed by owners in the portal
  (`webhooks:manage`). Creating an endpoint and replacing its secret need the owner's current password; the secret
  (`whsec_` + Base64 of 32 bytes) is returned once and stored only encrypted (AES-256-GCM under
  `WEBHOOK_SECRET_KEY`, the tenant ID as associated data). Changes are audited (`webhook_endpoint.*`) with the URL's
  host only.
- **Events.** `messaging.transition` calls `webhook.RecordStatusChange` in the same transaction as every status
  change that changes the customer-visible status: one `webhook_events` row and one `webhook_deliveries` row per
  enabled endpoint, only when the organization has one (transactional outbox). The portal's test event is a
  `webhook.test` event for one endpoint.
- **Delivery.** The dispatcher claims due deliveries per tenant (`FOR UPDATE SKIP LOCKED`, a lease of the timeout
  plus 20 s), sends them with no transaction open, and records the outcome fenced by the attempt count. Any `2xx`
  within `WEBHOOK_TIMEOUT` is delivered; anything else is retried after about 30 s, doubling up to 1 h, with
  jitter, until 24 hours after the event, then `failed`. At least once and not ordered: a crash after sending and
  before recording sends the event again.
- **Signing.** Standard Webhooks headers `webhook-id` (the event ID), `webhook-timestamp` and `webhook-signature`
  (`v1,` + Base64 HMAC-SHA256 of `id.timestamp.body`). The payload never contains the message text.
- **SSRF.** URLs must be `https` with a public host (no credentials, fragments, `localhost`, single-label names or
  refused IP literals) when saved, and every connection is checked again after DNS resolution (a dialer control
  that refuses private, loopback, link-local, multicast and other special addresses). No proxy, no redirects, at
  most 4 KiB of the response is read.
- **Disabling and deleting.** Disabling an endpoint ends its pending deliveries as `failed` (`endpoint_disabled`);
  deleting it deletes its deliveries. Events and deliveries are not expired yet (retention open, G12-10).

### Prepaid credits (Phase 4 Group 13)

Decisions G13-1 to G13-11 in the [decision log §31](../docs/engineering/decision-log.md#31-phase-4-group-13--prepaid-credits-2026-12-10)
(pricing and billing rules owner-approved, pending partner approval). Code: `internal/billing` (amounts, rates, balance,
ledger, reservation and settlement), `cmd/smsctl/billing.go`, `internal/httpserver/portal_billing.go`; tables in
`migrations/20261210230000_create_billing.sql`.

- **Money.** Every amount is an `int64` number of ₱0.0001 (`billing.Amount`, `bigint` in PostgreSQL); a message's
  price is rate × segments and a blast's that price × its sending recipients, so nothing is rounded. APIs carry
  decimal strings with exactly 4 decimals (`"0.3500"`); `billing.ParseAmount` refuses more decimals, exponents and
  overflow.
- **Tables.** `billing_rates` (rate versions, never edited), `billing_balances` (one row per organization:
  `available` and `reserved`, both `>= 0`), `billing_ledger_entries` (append-only: `top_up`, `adjustment`,
  `reservation`, `charge`, `release`, each with the balance after it) and `message_charges` (each message's
  reservation: `reserved`, `charged` or `released`). All are tenant-owned with forced RLS; `sms_app` cannot update
  or delete entries or rates. Retention class: financial.
- **Acceptance.** In the acceptance transaction, after the quota checks, the balance row is locked and the
  message's (or the whole blast's) price is reserved: one `reservation` entry and one `message_charges` row (for a
  blast, one entry for the blast and a charge row per message when the blast is expanded). Without a rate the
  request is refused with `402 rate-not-configured`; without enough available credit with `402 insufficient-credit`.
  Nothing is stored and the idempotency key is not recorded, so the same request can be retried after a top-up.
- **Settlement.** `messaging.transition` settles in the same transaction as the status change: provider acceptance
  (`provider_accepted`, or `delivered`/`undelivered`/`unknown` reached without it) **charges**; `rejected` and
  `failed` before provider acceptance **release**; `submission_uncertain` stays reserved (D-096 open). The
  conditional update of `message_charges` and a unique entry per message and type make it happen at most once.
  Messages accepted before this group have no charge row and are never charged.
- **Portal.** `GET /portal/v1/billing` and `GET /portal/v1/billing/entries` (owners, `billing:read`); the message
  estimate and blast preview include `cost` (rate, estimated cost, available balance, whether it suffices).

**Local administration.** `smsctl` (development and test only; connects as `sms_app`, and as `sms_admin` for the
sender ID fixture) creates and activates tenants, approves sender IDs (a fixture, G8-67), issues API keys (printed once), revokes them, prints a message's internal
trace (history, attempts, receipts), sets request-rate limits and quotas (Phase 4 Group 7, below) and manages
prepaid credits (Group 13): `smsctl billing set-rate --tenant ID --rate 0.35`, `billing top-up --tenant ID --amount 500
--reference REF` (a reference is used once per organization), `billing adjust --tenant ID --amount -5 --reason TEXT` and
`billing show --tenant ID` (balance, rate, recent entries and a check that the ledger adds up to the balance); each
change is audited. A new organization has no rate and no credit, so it cannot send until both are set. With the Compose
stack: `docker compose -f infra/local/compose.yaml run --rm smsctl bootstrap --name "Demo Co" --sender-id EXAMPLECO`
([`infra/local/README.md`](../infra/local/README.md)).

### Fair sending (Phase 4 Group 14)

Decisions G14-1 to G14-8 in the [decision log §32](../docs/engineering/decision-log.md#32-phase-4-group-14--fair-sending-and-capacity-2026-12-10)
(fair sharing G14-3 owner-approved, pending partner ratification). Code: `internal/messaging/dispatcher.go` (the cycle),
`internal/messaging/throughput.go` (bucket and fair shares); migration `migrations/20261210235000_fair_sending.sql`.

- **Throughput limit.** `DISPATCH_MAX_RATE` hand-offs per second are shared by every dispatcher through one token
  bucket per provider in the platform-owned table `provider_rate_buckets` (no tenant data, so outside RLS, like
  `tenants`). Each cycle a dispatcher takes the tokens for its whole demand in one short transaction (row lock, database
  clock, `synchronous_commit` off, 2 s `lock_timeout`) and returns those it could not use. A token is spent before the
  provider call, so a crash can only under-use the rate. Without `DISPATCH_MAX_RATE` (simulator only) nothing is limited
  and the table is not used.
- **The cycle.** (1) per organization: recovery, blast expansion, count of due jobs (at most `DISPATCH_BATCH_SIZE`);
  (2) take tokens and divide them by max-min fairness (an organization needing less than an equal share gets what it
  needs; the rest goes to the others; a remainder smaller than the number of organizations rotates between cycles);
  (3) each organization claims its share, **single messages before blast messages** (`dispatch_jobs.is_blast`), then the
  oldest; (4) the claimed messages of all organizations are handed off interleaved through one pool of
  `DISPATCH_CONCURRENCY` workers; (5) receipts and overdue messages per organization.
- **Back-pressure.** A message the limit does not reach this cycle stays queued; nothing fails because of the limit
  (only the existing `DISPATCH_MAX_MESSAGE_AGE` applies). `DISPATCH_BATCH_SIZE` remains the most one organization can
  send per cycle, so one organization's ceiling is about `DISPATCH_BATCH_SIZE` ÷ cycle time; raise it with the rate.
- **Load tool.** `cmd/smsload` (development and test only; loopback addresses unless `-allow-remote`; synthetic
  simulator numbers; keys read from a file and never printed) submits messages at a fixed rate. The procedure and the
  measured results are in [`tests/load/README.md`](../tests/load/README.md).

## Public API limits, quotas and usage metering (Phase 4 Group 7, decision log §24)

Three separate controls; none replaces another.

**Request-rate limits** (`internal/ratelimit`). Every organization and every API key has a token bucket per
operation: *submit* (`POST /v1/messages`) and *read* (the `GET` operations). After a request's key is authenticated
and authorized, and before its body is read, one call of the database function `take_rate_tokens` locks the key's
bucket and then the organization's bucket, refills both from the elapsed time, and takes one token from each only if
both have one; a refusal changes nothing. So an organization's limit is shared by all of its keys (more keys do not
raise it), a misused key is limited on its own, and concurrent requests on any number of instances never take more
than a bucket holds. A portal submission takes a token from the organization's submit bucket only; portal reads use
no bucket. Refusal: `429 rate-limited` with `Retry-After`, the whole seconds until both buckets would allow the
request (with whole-number rates, always 1 second); the response does not say which bucket refused, and successful
responses carry no rate-limit headers. Invalid, revoked or wrongly scoped keys and suspended organizations are
refused before the buckets and take nothing; a lock wait over 1 s answers `503 service-unavailable` with
`Retry-After: 1`. The transaction runs with `synchronous_commit` off (a database crash can lose a fraction of a
second of token use, never a message or usage).

| Bucket | Submit | Read |
| ------ | ------ | ---- |
| Organization (shared by its keys; submit also by the portal) | 20 per second, capacity 100 | 20 per second, capacity 100 |
| API key | 10 per second, capacity 50 | 10 per second, capacity 50 |

These are the approved **development defaults** (G7-1), code constants used when an organization or key has no
override, so every instance applies the same policy. Overrides are stored in PostgreSQL and set with `smsctl` (below):
rates from 1 to 10,000 per second, capacities from 1 to 100,000; there is no unlimited value. Reviewing the defaults
against measured production traffic is gate S-15.

**Usage metering** (`internal/usage`). Every accepted message gets one record in `message_usage` (append-only:
insert-only privileges and triggers): organization, message, API key or portal user, channel, acceptance time and
its Asia/Manila date, encoding and segment count (the message's own, from the shared segmentation function), the
SHA-256 of the idempotency scope and key (never the key), and the request ID. It is written, with the day and month
counters of `usage_counters`, by one call of `record_message_usage` **inside the acceptance transaction**, last
before the commit: a replay (found first), a rejected request or a rolled-back transaction leaves nothing. A message
that later fails, expires, is rejected by the provider or has an uncertain outcome stays counted: this is
operational metering, not billing, and nothing is refunded or reversed.

**Quotas.** Optional per organization (none by default): accepted messages and/or accepted segments, per Asia/Manila
calendar day and/or month. The counters are kept whether or not a quota is set, so a quota introduced during a
period counts everything accepted since it began. The counter update locks the organization's day and month rows
until the commit; if a total exceeds a quota the whole acceptance is rolled back (no message, idempotency record,
usage record, dispatch job or counter change) and the API answers `429 quota-exceeded` with a `reason`:
`quota_exhausted` with `Retry-After` until every exceeded quota's period has reset, or `message_exceeds_quota` without
`Retry-After` when the message alone is larger than a quota (G7-20). The counter rows stay locked until the
transaction ends, so the Go quota decision is made while they are held. Concurrent acceptances never exceed a quota;
the cost is that one organization's acceptances are serialized on its two counter rows (and its bucket rows):
development measurements and their exact rate-limit configuration are in decision log G7-27; production capacity is
unverified (gate S-15). A counter lock wait over 2 s
answers `503 service-unavailable`.

**Storage and cleanup.** Buckets: one row per organization or key and operation in use; deleted every 5 minutes, per
organization, once full again under the policy they last used, and at once for revoked keys. Counters: day rows kept
92 days, month rows 13 months. Both in batches of 1,000 rows chosen with `FOR UPDATE SKIP LOCKED` (cleanup never
waits for a row a request or an acceptance holds, so it cannot deadlock with them), at most 50 batches per table and
organization per cycle; metrics `sms_api_limits_cleanup_*`. Usage records are never deleted until a retention period
is approved (S-4).

**Administration** (`smsctl`, development and test only; every change is recorded in the organization's audit log as
`rate_limit.update`, `rate_limit.reset` or `quota.update`, system actor, `via: smsctl`):

```bash
smsctl rate-limit show  --tenant TENANT_ID [--key-id KEY_ID]
smsctl rate-limit set   --tenant TENANT_ID [--key-id KEY_ID] --operation submit|read --rate 5 --capacity 25
smsctl rate-limit reset --tenant TENANT_ID [--key-id KEY_ID] --operation submit|read
smsctl quota show --tenant TENANT_ID
smsctl quota set  --tenant TENANT_ID --daily-messages 1000 --monthly-segments 25000   # "none" removes one
smsctl usage show --tenant TENANT_ID
```

**Metrics** (no tenant, key or user labels): `sms_api_limits_rate_limit_refusals_total{operation,channel,layer}`,
`sms_api_limits_quota_refusals_total{channel}`, and the cleanup metrics `sms_api_limits_cleanup_runs_total`,
`_incomplete_runs_total`, `_duration_seconds`, `_deleted_rows_total{table}` and `_last_success_timestamp_seconds`
(security baseline §9.1).

## Platform administration (Phase 4 Group 8, pull request 8.1)

The platform administration API is a **separate executable**, `admin` (`cmd/admin`), with its own listener, its own
database role (`sms_admin`) and its own contract, [`contracts/openapi/admin-api-v1.yaml`](../contracts/openapi/admin-api-v1.yaml)
(G8-18 to G8-22). It serves `/admin/v1`, `/healthz` and `/readyz` only; the API never serves `/admin`, and `admin`
never serves `/v1` or `/portal/v1`. Design: [platform administration design](../docs/architecture/platform-administration-design.md)
(DG-1 to DG-4, DG-8) and the [Batch 3 closure](../docs/architecture/platform-administration-batch3-closure.md) §7.
Pull request 8.1 is the identity and audit foundation; tenants, sender IDs, limits, security events and the admin
portal follow in pull requests 8.2 to 8.5 (G8-85).

**Production stays disabled (G8-24, G8-77).** With `APP_ENV=production` every `admin` command refuses to run: admin
functionality needs an audit-export attestation embedded at build by the protected release job and signed by a key
pinned in [`internal/auditattest`](internal/auditattest/auditattest.go), and no key is pinned (the export, its
write-once store and the attestation custodian do not exist yet). `ADMIN_AUDIT_EXPORT_*` variables are refused in
production; the attestation is never configurable at runtime (closure §7, which removed
`ADMIN_AUDIT_EXPORT_VERIFIED_REF`).

**Commands.**

| Command | Database role | What it does |
| ------- | ------------- | ------------ |
| `admin` / `admin serve` | `sms_admin` | Serves the admin API until SIGINT or SIGTERM; removes idle throttle rows every 5 minutes and refreshes the gauges every minute |
| `admin bootstrap --email EMAIL [--operator NAME] [--reference REF]` | `sms_admin_bootstrap` | Creates the first Super Admin (invited) and prints its single-use setup link (24 hours) on standard output, never in a log. Refused once any administrator exists; two concurrent runs give one success (G8-48). `--operator` and `--reference` are stored as declared, unverified values (G8-43); both are required in production. With `ADMIN_ORIGIN` set the link is printed as `ADMIN_ORIGIN/setup#…` (the format the admin application reads, `/setup#<token>`) (the token stays in the URL fragment, never sent to a server) |
| `admin mfa-rekey` | `sms_admin` | Re-encrypts every TOTP secret stored under an older key version with the current key (TD-8); run it after a rotation, then remove the old key |

Each command checks its role on every connection and refuses any other role by name (for example `admin` as `sms_app`,
or the bootstrap with the runtime `sms_admin` credentials).

**Configuration** (in addition to the API's `APP_ENV`, `LOG_*`, `DB_*`, `HTTP_*` timeouts, `SHUTDOWN_TIMEOUT`,
`TRUSTED_PROXIES` and `PASSWORD_HASH_*`, read from the admin process's own environment):

| Variable | Default | Meaning |
| -------- | ------- | ------- |
| `ADMIN_HTTP_ADDR` | `127.0.0.1:8081` | Admin API listener |
| `ADMIN_METRICS_ADDR` | `127.0.0.1:9091` | Metrics listener; loopback IP only, never the same listener |
| `ADMIN_ORIGIN` | none (required) | The admin application's origin (`scheme://host[:port]`); every state-changing request must carry exactly this `Origin` (G8-35). `https` outside development |
| `ADMIN_MFA_ENCRYPTION_KEY` | none (required secret) | AES-256-GCM key of the TOTP secrets: 64 lowercase hexadecimal characters (`openssl rand -hex 32`) |
| `ADMIN_MFA_ENCRYPTION_KEY_VERSION` | none (required) | The current key's version, 1 to 2,147,483,647; stored with each secret |
| `ADMIN_MFA_ENCRYPTION_PREVIOUS_KEYS` | empty | Older keys still accepted for decryption during a rotation: `version:hex,…` |

`TRUSTED_PROXIES` is required in production. Errors never contain key material.

**What is implemented.**

- **Administrators** (DG-2, DG-8, TD-7): invited by a Super Admin or created by the bootstrap; each completes a
  single-use 24-hour setup link (Argon2id password and TOTP enrolment), receiving ten recovery codes (26 Crockford
  base32 characters, shown once, SHA-256 stored). Emails are never reused; disabled records are kept.
- **Sign-in and sessions** (DG-3): password, then a TOTP or recovery code in a 5-minute pre-MFA session; full sessions
  in the `__Host-sms_admin_session` cookie (`Secure`, `HttpOnly`, `SameSite=Strict`, `Path=/`), 15 minutes idle and
  8 hours absolute, rotated at the second factor; a CSRF token on every state-changing request; uniform refusals for
  unknown, wrong-password, invited and disabled accounts. TOTP is RFC 6238 (SHA-1, 6 digits, 30 s, ±1 step) and a
  code is accepted once (replay protection by a conditional update).
- **Step-up** (G8-37): the actions marked `x-step-up-required` need a TOTP code in the last 5 minutes and a reason of
  10 to 500 characters.
- **Throttling** (G8-47): per source address, per account and source, and per account (the 30-second account-wide
  rule), stored in PostgreSQL, answered with `429` and `Retry-After`.
- **Permissions** (DG-1, G8-12 amended by G8-82): Super Admin, Operations and Finance, checked centrally from the
  operation's contract extension; the table is tested against the contract and every operation is tested for every
  role.
- **Two-Super-Admin mode** (G8-49): in production (`WithRestrictedMode`), until two active, MFA-enrolled Super Admins
  exist, only sign-in, enrolment, one's own account and administrator management are allowed.
- **Platform audit** (DG-4, G8-51 to G8-56): every change and its audit record commit in one transaction; refusals and
  reads are audited; records are append-only (triggers), source addresses are masked in the API (IPv4 /24, IPv6 /48;
  pull request 8.4 adds their reveal).

**Metrics** (admin process only; no email, address or account labels): `sms_admin_signin_throttled_total{layer}`,
`sms_admin_signin_failures_total{factor}`, `sms_admin_recovery_code_uses_total`, `sms_admin_signin_account_delay_active`,
`sms_admin_audit_write_failures_total`, `sms_admin_restricted_mode` and the throttle cleanup metrics
`sms_admin_signin_cleanup_*`. Alerts: [security baseline §9.1](../docs/security/security-baseline.md#91-operational-monitoring-of-the-security-controls).

**Pull request 8.2** adds the admin portal (`frontend/apps/admin-portal`, [frontend README](../frontend/README.md)) and one additive contract field: every `Session` reports the `environment` (`development`, `test` or `production`, from `APP_ENV`) so that the portal's header shows it (DG-9.3); `cmd/admin` refuses to build its router without a valid environment. The bootstrap's setup link is printed as `ADMIN_ORIGIN/setup#<token>`, the form the contract and the portal use (8.1 printed `#token=<token>`, which the portal does not read).

**Pull request 8.3** adds organizations, rate limits and quotas to the admin API (G8-6, G8-8, G7-5; DG-4.4, DG-4.6,
DG-6.2) and one migration, `20261212090000_admin_organizations_and_limits.sql`:

| Endpoint | Permission | Fresh MFA and reason |
| -------- | ---------- | -------------------- |
| `GET /admin/v1/organizations` (filter by `status`, name contains `q`; cursor pages) | `tenants:read` | No |
| `POST /admin/v1/organizations` (display name only; status `pending`) | `tenants:create` | No |
| `GET /admin/v1/organizations/{id}` | `tenants:read` | No |
| `POST …/{id}/activate` (`pending` → `active`), `…/suspend` (`active` → `suspended`), `…/reactivate` (`suspended` → `active`) | `tenants:change_status` | Yes |
| `GET …/{id}/rate-limits` (the organization's and each active API key's effective submit and read policies) | `rate_limits:read` | No |
| `PUT` and `POST …/reset` of `…/{id}/rate-limits/{operation}` and `…/{id}/api-keys/{key}/rate-limits/{operation}` | `rate_limits:manage` | Yes |
| `GET …/{id}/quotas` (the four quotas with today's and this month's counters, `Asia/Manila`) | `quotas:read` | No |
| `PUT …/{id}/quotas` (replaces all four; absent means no quota) | `quotas:manage` | Yes |

- **Audit.** Every change and its platform audit record commit in one transaction with the organization's own audit
  record (DG-4.4). The organization's record names the actor `platform_operator`, never the administrator, and never
  shows the reason (G8-55, G8-70). Reads of rate limits and quotas are audited as `tenant_data.read` with the data
  area (one record per administrator, organization and area every 5 minutes); listing and opening the registry is not
  audited. A change that changes nothing (the same values, or a reset of a default) records nothing. A refused status
  change (`409 invalid-state`) is audited as refused.
- **Access** (DG-6.2): `sms_admin` reads the registry, inserts a display name and changes the status; it reads and
  changes rate-limit policies, active API key metadata (never `secret_hash`), quotas and counters only inside the
  organization's transaction-local context (RLS applies); it may insert into, but never read, the organization's
  audit log (that insert uses a query without `ON CONFLICT`, which would need `SELECT`). It has no privilege on
  messages, message contents, usage records, portal users, sessions, billing, opt-outs or webhooks; the integration
  test `TestIntegrationAdminRoleTableAccess` proves it.
- Organizations created here have no users; the first owner is still provisioned with `smsctl`. As before, the
  API keys and portal users of a pending or suspended organization are refused, and its queued messages wait in the
  queue (they are not failed) until it is active again.

**Pull request 8.4** adds the platform security events and the reveal of full source addresses (G8-57, G8-76, DG-5,
TD-11 to TD-14; the platform audit's reveal by owner decision G8-86) and one migration,
`20261213090000_admin_security_events.sql` (the three new audit actions and two target types in the platform audit's
`CHECK` constraints, the two reveals among the actions that need fresh MFA and a reason, and `SELECT` on
`platform_security_events` for `sms_admin`):

| Endpoint | Permission | Fresh MFA and justification |
| -------- | ---------- | --------------------------- |
| `GET /admin/v1/security-events` (required `from` and `before`, at most 31 days; `action`, `outcome`, masked `source_prefix`; cursor pages of at most 100) | `security_events:read` (Super Admin, Operations) | No |
| `POST /admin/v1/security-events/{id}/source-ip` | `security_events:reveal_source_ip` (Super Admin, Operations) | Yes |
| `POST /admin/v1/platform-audit-events/{id}/source-ip` | `platform_audit:reveal_source_ip` (Super Admin) | Yes |

- **Masking** (G8-76): source addresses are returned as IPv4 /24 or IPv6 /48 prefixes (an IPv4-mapped IPv6 address
  as IPv4). The full address is never in a list, a log or a metric.
- **Filters** (TD-12): only a masked network can be searched: an IPv4 prefix of at most /24 or an IPv6 prefix of at
  most /48, with no host bits and no IPv4-mapped prefix; an exact address is refused with `400`.
- **User agents** (TD-13): shown as a display string in which the Unicode categories Cc, Cf, Zl, Zp and Co and
  invalid UTF-8 bytes are escaped visibly (`\uXXXX`, `\UXXXXXXXX`, `\xXX`; a backslash as `\\`), cut at 512
  characters with `user_agent_truncated`. The platform audit's list uses the same display string.
- **Audit.** Every list is recorded as `security_events.list` (one record per administrator and filter set every
  5 minutes) before the events are returned; if the record cannot be written, the list is refused (fail closed).
  Every reveal is recorded with the record's ID, the justification (the reason, 10 to 500 characters) and the
  fresh-MFA flag, is **never deduplicated**, and the address is returned only after that record commits; a refusal is
  recorded as `denied`. A recovery-code session never opens the fresh-MFA window (G8-31). A record without a source
  address answers `404`. Responses are `no-store`. There is no export (DG-5).
- **Access:** `sms_admin` gains only `SELECT` on `platform_security_events` (append-only; it still cannot change it).

### Sender IDs (Phase 4 Group 8, pull request 8.5a)

Decisions G8-25, G8-59 to G8-74, G8-78 and G8-82 to G8-88 ([decision log §25](../docs/engineering/decision-log.md#25-phase-4-group-8--platform-administration-foundation-2026-11-29));
specification: [closure specification](../docs/architecture/platform-administration-batch3-closure.md). Code:
`internal/senderid` (requests, decisions, comparison rule), `internal/admin/senderids.go` (review and decisions),
`internal/messaging/dispatcher_senderid.go` and `dispatcher.go` (the boundary); migrations
`20261214090000_sender_id_lifecycle.sql` (expand), `…090100_sender_id_backfill.sql`, `…090200_sender_id_indexes.sql`
(`CONCURRENTLY`) and `…090300_sender_id_validate.sql`.

- **Lifecycle.** An owner requests a sender ID in the client portal (1 to 11 characters, M360's documented limit, R7;
  a purpose of 10 to 500 characters; at most 10 pending requests per organization) and may withdraw a pending one.
  An administrator with `sender_ids:approve` approves (with M360's provisioning reference, R7), rejects, suspends,
  reinstates or revokes, each with fresh MFA and an internal reason; rejecting, suspending and revoking also need a
  reason for the customer (G8-70), shown in the client portal and the organization's audit log with the actor
  "platform operator", never the administrator. Every change is in the platform audit and the sender ID's history.
- **One organization per sender ID** (G8-69). Two sender IDs are the same when their comparison keys are equal:
  **rule v1** trims spaces (U+0020) and folds A to Z to lower case. It is provisional until the carrier rules are
  confirmed (G8-78, `TODO(telco-confirm)` in the [telco checklist §9](../docs/integrations/telco-discovery-checklist.md#9-sender-id-registration)).
  An approval while another organization holds the same key is refused (`409 sender-id-conflict`), unless both are
  members of an active sharing authorization (below).
- **Approval generations.** Each approval starts a new generation. A message records the generation it was accepted
  under; a revocation ends the generation, so its queued messages are rejected even if the sender ID is approved
  again later.
- **Acceptance.** Only an approved sender ID within its authorization is accepted; any other is refused exactly as
  an unknown one. The compose list (`GET /portal/v1/sender-ids`) offers only those.
- **Dispatcher boundary** ([messaging reliability §4.1](../docs/architecture/messaging-reliability.md#41-sender-id-authorization-at-submission-phase-4-group-8-implemented-in-pull-request-85a)):
  the attempt-start transaction locks the message, then the sender ID (`FOR SHARE`). A revoked or replaced generation
  makes the message `rejected` / `policy_violation`; a suspended one marks its dispatch job **held** (no status
  change, no callback, the reservation kept) until reinstatement or the message's maximum age; the tokens of claimed
  messages that were not handed off go back to the shared bucket. After a revocation, queued messages are finalized
  in bounded batches (`FOR UPDATE SKIP LOCKED`), recorded as `sender_id.finalize` in the organization's audit log.
- **Reviewer role.** The review queue is read with `sms_admin_review` (G8-59): read-only, column grants, two
  permissive `SELECT` policies allowlisted in the RLS guard (`rlsguard.ReviewerPolicies`, G8-60, G8-74). `cmd/admin`
  opens it as a second pool (`ADMIN_REVIEW_DB_PASSWORD`, optional `ADMIN_REVIEW_DB_USER`; 2 connections). A test
  (`internal/admin/reviewpool_test.go`) keeps every other admin query off that pool.
- **Development fixture** (G8-67). `smsctl sender-id approve` and `bootstrap` record a request with source `fixture`
  and approve it, outside the reviewed lifecycle. They connect as `sms_admin` with `DB_ADMIN_PASSWORD` (and
  `DB_ADMIN_USER` if it is not `sms_admin`).
- **Upgrading a local stack.** The roles are created only when the PostgreSQL volume is first initialized. An existing
  `sms-local` volume lacks `sms_admin_review`; create it as described in
  [`infra/local/README.md`](../infra/local/README.md), or recreate the volume.

### Sender ID sharing (Phase 4 Group 8, pull request 8.5b)

Decisions G8-69, G8-79, G8-88 and TD-3, TD-17 of the [closure specification](../docs/architecture/platform-administration-batch3-closure.md)
(§1.1; implementation notes in §11). Code: `internal/senderid/sharing.go` (the registry operations and their steps),
`internal/admin/sharing.go` (the service, the runner and the expiry sweep), `internal/httpserver/admin_sharing.go`;
migration `20261215090000_sender_id_sharing.sql`.

- **What it is.** One organization holds a sender ID unless a Super Admin records a **sharing authorization**
  (`sender_ids:authorize_sharing`, fresh MFA, an internal reason): the authorization document and the carrier or
  partner approval references (M360's included), 2 to 50 member organizations, a note shown to the customers, M360's
  provisioning reference and an optional expiry taken from the external authorization only. The admin portal's
  **Sender ID sharing** page lists authorizations (`sender_ids:read`, Super Admins and Operations) with their terms,
  members, holders and operations.
- **Operations.** Recording, renewing and ending run as a durable **registry operation** of ordered steps, each in one
  organization's transaction, so every commit keeps one exclusive holder or every holder under the same active
  authorization. The request runs the steps as far as it can; `cmd/admin` resumes the rest every 30 seconds.
  - **Record** (`POST /admin/v1/sender-id-sharing-authorizations`): the current holder is linked to the authorization, then each
    other member's pending request of the sender ID is approved under it. A member without a pending request can be
    approved later from the review queue.
  - **Renew** (`…/{id}/renew`): new terms that never end earlier, with every current holder among the members; holders
    the expiry sweep suspended are reinstated and new members' pending requests approved.
  - **End** (`…/{id}/end`): every holder but the one the administrator keeps (if any) is **revoked** (a reason for the
    customer is required; their queued messages are rejected as `policy_violation`); the kept holder becomes the
    exclusive holder. Revoking the last holder also ends the authorization.
  - **Abandon** (`…/{id}/abandon`): an operation in progress is abandoned; before the authorization is activated it is
    abandoned with it, afterwards nothing is undone. The system abandons an operation whose step can no longer succeed
    before activation (`abandoned: true` in the result).
- **Expiry.** At the expiry nothing is written: acceptance refuses the sender ID and the dispatcher holds its messages
  (the boundary of 8.5a, judged by the database clock). The sweep (actor `system`) then suspends each expired holder;
  a renewal reinstates them.
- **What customers see.** The client portal shows "Shared (authorized)" and the end date (`shared`,
  `authorized_until` in `GET /portal/v1/sender-id-statuses`), never the other organizations.
- **Audit.** The platform audit records `sender_id_sharing.record`, `.renew`, `.end`, `.abandon` (administrator, or
  actor `system`) and `.expire` (actor `system`), in the same transaction as the registry change. Each organization's
  log records `sender_id.share` and `sender_id.unshare`, and the approvals, revocations, suspensions and
  reinstatements of the steps.
- **Metrics** (`cmd/admin`): `sms_sender_id_sharing_steps_total{result}`, `sms_sender_id_sharing_operations_stalled`
  (in progress without progress for an hour), `sms_sender_id_sharing_authorizations_expiring_soon` (ending within 14
  days) and `sms_sender_id_sharing_system_abandoned_total`.
- **G8-H1 gate.** The held-backlog fairness gate was run against the simulator and **passed** (2026-12-16); see
  [`tests/load/README.md`](../tests/load/README.md#g8-h1-held-backlog-fairness-gate-phase-4-group-8-pull-request-85b).

**Not in pull requests 8.1 to 8.5b:** the audit
exporter, its store and the continuous head check (S-8, outside Group 8); the production warning while `sms_admin_bootstrap` can still log in (recommended in
DG-8.3; production cannot start yet).

## Client portal API (Phase 4 Group 3)

The `/portal/v1` endpoints follow [`contracts/openapi/portal-api-v1.yaml`](../contracts/openapi/portal-api-v1.yaml)
and serve only the platform's own client portal (decision log §20). They are separate from the public API: a
portal session never opens `/v1`, and an API key never opens `/portal/v1`.

- **Sign-in** (`internal/portal`): the normalized email is looked up in the platform-owned login directory
  (the one approved RLS guard exception, G3-1), which gives the tenant; everything else — the Argon2id hash, the
  role, the lockout state — is read inside that tenant's context. Unknown addresses, wrong passwords and locked
  accounts get the same `401` after the same hashing work. Five consecutive failures lock the account for 15
  minutes; an inactive tenant gets `403` and no session.
- **Sessions:** cookie `__Host-sms_session` (`HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/`), value
  `<tenant>.<session id>.<secret>`; only the SHA-256 hash of the secret is stored. A session ends after 30 minutes
  without a request, 12 hours after sign-in, at sign-out, or with `smsctl portal-user revoke-sessions`.
- **CSRF:** every `POST`/`DELETE` except sign-in needs the session's CSRF token in `X-CSRF-Token` (it is in the
  `GET /portal/v1/session` response and is derived from the cookie's secret, so it is never stored). Sign-in
  accepts only `application/json`.
- **Permissions:** Owner and Sender may read and send; Viewer may only read; only the Owner manages API keys
  (`api_keys:manage`, MVP-03), reads the audit log (`audit_log:read`, Group 6) and removes opt-out numbers
  (`opt_outs:remove`, Group 11). Checked by every handler; the tenant always comes from the session.
- **API keys** (Phase 4 Group 4, decision log §21): the portal calls the same `apikey.Service` as `smsctl` and the
  public API. Creating a key requires the owner's current password (`current_password`; `portal.Service.Reauthenticate`,
  owner decision G4-7): failures count toward the sign-in lockout and receive `403 reauthentication-failed`, and no
  key is created. Only the hash of a key's secret is stored; the full key is returned once (`Cache-Control: no-store`)
  and never logged, nor is the password. Revocation applies from the next public API request. Creation, failed
  confirmations and revocation are audited (below); the last use of each key is shown (below).
- **Messages:** submission calls the same `messaging.Service.Accept` as `POST /v1/messages` (same idempotency
  records, dispatcher, simulator and history). The detail view returns the customer-visible status history only.

### Security audit log (Phase 4 Group 6, decision log §23)

`internal/audit` records security events in a durable, append-only audit trail (owner decision G4-8). Ordinary
logs remain operational logging only.

| Event (`action`) | Outcomes recorded | Written by |
| ---------------- | ----------------- | ---------- |
| `portal.sign_in` | success (a session started), failure (wrong password, locked account), denied (organization not active) | `portal.Service.Login` |
| `portal.sign_out` | success | `portal.Service.Logout` |
| `portal.account_locked` | **enforced** (the platform applied a security control; actor `system`; details: `locked_until`). `enforced` is the outcome of this action only (a database check). | the failed sign-in or re-authentication that starts the lock |
| `api_key.create` | success (key name and scopes), failure (password confirmation failed), denied (role) | `apikey.Service.Create`, `portal.Service.Reauthenticate`, the portal handler |
| `api_key.revoke` | success, denied | `apikey.Service.Revoke`, the portal handler |
| `api_key.list`, `audit_log.list` | denied only | the portal handler |
| `portal_user.create`, `portal_user.unlock`, `portal_user.sessions_revoke` | success (actor `system`, details `via: smsctl`; creation also `role`) | `portal.Service.CreateUser`, `Unlock`, `RevokeUserSessions` (used by `smsctl`), in the same transaction as the change |
| `sender_id.approve` | success (actor `system`, details `sender_id` and `via: smsctl`; no target) — a new approval only; approving an already approved sender ID changes and records nothing | the `smsctl sender-id approve` and `bootstrap` fixture (G8-67), in the same transaction as the approval |
| `sender_id.request`, `sender_id.request_withdraw` | success (actor the owner; target the request; details `sender_id`), denied (role; no sender ID) | `senderid.Service`, the portal handler (Phase 4 Group 8, 8.5a) |
| `sender_id.approve`, `sender_id.reject`, `sender_id.suspend`, `sender_id.reinstate`, `sender_id.revoke` | success (actor `platform_operator`, never named; details `sender_id` and, where given, `customer_reason`) | the admin application's decisions, in the same transaction (8.5a) |
| `sender_id.finalize` | success (actor `system`; details `sender_id` and `finalized_messages`) | the dispatcher's revocation batches (8.5a) |
| `sender_id.share`, `sender_id.unshare` | success (actor `platform_operator`, never named; details `sender_id` and, for sharing, the authorization's note for the customers as `customer_reason`) | the sharing operations' steps (8.5b); the sweep's suspension at expiry and reinstatement after a renewal are `sender_id.suspend` and `sender_id.reinstate` with actor `system` |
| `opt_out.add`, `opt_out.remove` | success (actor the portal user or the API key (`api_key`); details `opt_out_count` and, for one number, `phone_number_masked`); removal also denied (role) | `optout.Service.Add`, `Remove`, the portal handler (Phase 4 Group 11) |

**System actor.** Administration through `smsctl` is recorded with the actor `system` and `via: smsctl`: the tool
has no operator identity (it runs with the API's database credentials), so these events do not say which person
acted. Attributing an action to an operator needs authenticated, MFA-protected internal administrators (D-021).
**Not audited yet:** the `smsctl` tenant registry commands (`tenant create`, the activation in `tenant create` and
`bootstrap`, `tenant suspend`, `tenant reactivate`). They change a platform-owned table and need a platform
administration audit design (security baseline S-14); no workaround writes them to a tenant's log.

- **Tables.** `security_audit_events` is tenant-owned (forced RLS, the approved policy). Events that belong to no
  organization — a sign-in for an address that is not registered (the address is **not** stored), malformed
  sign-in input, and the first rate-limited sign-in of each source and window — go to `platform_security_events`,
  which has no tenant column and which the application can insert into but **not read**: no portal user sees them;
  database administrators do, until an approved internal administration function exists.
- **Same transaction.** A key's creation or revocation, a session's creation, a sign-out, and a failed attempt's
  count are committed together with their event. If the event cannot be written, the change is rolled back and the
  request fails with `500` instead of succeeding unaudited. Refusals (`denied`) are refused whether or not their
  event could be written; a write failure is logged as an error.
- **Deduplication (B2 fix).** A refused request (`denied`) is recorded once per user, action and five-minute
  interval, and an attempt on a locked account once per account, action and lock (sign-in and password
  confirmation separately). These events carry a `dedup_key` built from server-side values only; a unique index on
  `(tenant_id, dedup_key)` makes a repeat an `INSERT … ON CONFLICT DO NOTHING` that writes nothing. No existing event
  is modified and no auxiliary table exists, so the mechanism itself cannot be used to create records: one user can
  cause at most one refusal event per audited action and five minutes, and the number of users is set by
  administrators. Failed sign-ins of an existing account remain one event each, bounded by the account lockout
  (five per lock); unknown-account sign-ins are bounded by the failed-attempt budgets (below).
- **Contents.** UTC time (assigned by PostgreSQL), tenant, actor type and ID, action, target type and ID, outcome, request ID, client IP
  address, user agent (control characters removed, at most 256 characters) and fixed, non-secret details
  (`audit.Details`). Never passwords, session tokens, CSRF tokens, API keys or their hashes, authorization headers
  or message text.
- **Identity and time.** PostgreSQL assigns each event's `id` (`uuidv7()`) and `occurred_at` (`clock_timestamp()`,
  stored in UTC): `sms_app` has no `INSERT` privilege on either column, so the application cannot back-date an event
  or choose an existing event's ID, and an upsert onto an existing event is refused (no `UPDATE`). The tenant is
  checked by row-level security (`WITH CHECK`); the actor comes from the authenticated session.
- **Append-only.** `sms_app` has `INSERT` (and `SELECT` on its tenant's events) only: no `UPDATE`, `DELETE` or
  `TRUNCATE`. Triggers also reject `UPDATE`, `DELETE` and `TRUNCATE` by any role, including the table owner
  `sms_migrator`. These controls stop ordinary application modification. They are **not tamper-proof** and do not
  protect against a database superuser, or the table owner after disabling the triggers, who can still change or
  remove rows; no evidence kept inside this database (including a hash chain) could prove otherwise. Evidence that
  holds against a superuser needs an **external immutable export** or **externally anchored integrity evidence** —
  a production requirement (security baseline S-8), not implemented here.
- **Reading.** `GET /portal/v1/audit-events` (owners only, `audit_log:read`; filters `action`, `outcome`,
  `occurred_from`, `occurred_before`; cursor pages). Sender and Viewer receive `403`, and the refusal is recorded.
- **Retention.** No audit row is deleted automatically: the retention period is an open decision (S-4, §10.8).

### Sign-in limits (Phase 4 Group 6, decision log §23)

`internal/signinlimit` applies two layers to every portal sign-in request, per **source**, **before** any
credential is looked at; a refusal is `429 too-many-sign-in-attempts` with `Retry-After` (seconds, rounded up),
reveals nothing about any account, and never counts toward, starts or extends an account lock. The account lockout
(five failures, 15 minutes, G3-3) is unchanged and independent.

1. **All-attempt token bucket** per IPv4 address or IPv6 `/64` (`SIGNIN_REQUEST_RATE`, `SIGNIN_REQUEST_BURST`):
   every request takes a token, including malformed ones; an empty bucket refuses (`Retry-After` until the next
   token).
2. **Failed-attempt budgets** within `SIGNIN_FAILURE_WINDOW` (a fixed window from the first reservation): per IPv4
   address, per IPv6 `/64` and per IPv6 `/48` aggregate. Before the password is checked the attempt **reserves**
   one slot in each budget of its source (the `/32`, or the `/48` and the `/64`), all or none. A successful sign-in,
   and an attempt whose password was never checked (malformed request, `503`), **refunds exactly its own slots**;
   every earlier failure stays counted, so a valid account of the attacker's own resets nothing. Failures include
   wrong passwords, unknown addresses, locked accounts and organizations that are not active. Rotating IPv6
   addresses or `/64`s inside one `/48` is stopped by the `/48` aggregate.
3. **Bounded password hashing** (`PASSWORD_HASH_*`): at most `CONCURRENCY` Argon2id computations at once and at most
   `QUEUE` callers waiting, each for at most `MAX_WAIT`; beyond that the API answers `503 service-busy` with
   `Retry-After: 2` without checking the password (sign-in and API key creation). A distributed attack can still
   make the service busy; it cannot exhaust memory or CPU, and a `503` uses no failure budget.

- **Shared, atomic, durable.** `portal_sign_in_request_buckets` and `portal_sign_in_failure_budgets` (platform-owned,
  no tenant data) live in PostgreSQL, so every API instance shares them and a restart resets nothing. A token is
  taken by one atomic upsert; the budgets of an attempt are reserved in one transaction, always in the same order
  (`/48` before `/64`), each by an atomic upsert that serializes concurrent attempts on its row, and the transaction
  is rolled back when any budget would exceed its limit. Clock differences between instances cannot add tokens.
- **Cleanup.** Every API process runs a cleanup cycle at start and then every minute
  (`signinlimit.Limiter.Run`). A cycle deletes budgets whose window has ended and buckets that are full again, in
  batches of at most 1,000 rows, each batch its own short transaction, and at most 50 batches per table: at most
  50,000 rows per table, cycle and process, so a high-cardinality attack cannot make one cycle monopolize the
  database. Each batch chooses its rows with `FOR UPDATE SKIP LOCKED`: cleanup never waits for a row that a sign-in
  (or another process's cleanup) holds. It skips the row, and a later cycle takes it. A sign-in therefore cannot
  deadlock with cleanup. The former single `DELETE` locked rows in table order and could deadlock with a sign-in
  that locks an IPv6 `/48` before its `/64` (final review of PR #23; reproduced, and fixed with a regression test).
  Several processes share the work instead of contending for it. A batch is chosen through the `window_start_at`
  or `refilled_at` index and deleted through the primary key, so it costs the same however many rows wait.
- **Empty budgets.** A budget whose slots were all refunded (successful sign-ins) is **not** deleted early: it stays
  until its window ends, like any other. An empty budget and an absent one behave the same. Deleting empty budgets
  early would need an index on the counter, which every reservation and refund changes, making each of those
  updates a non-HOT update.
- **Correctness does not depend on cleanup.** An ended window restarts on its next reservation and a bucket's tokens
  are computed from the time, so a failed or skipped cycle only leaves rows in place.
- **Storage is not bounded by a fixed number.** The tables hold one bucket row per source seen within a refill time
  (10 s by default, longer for a source refused within the last five minutes) and one budget row per source with
  a reservation in an open window, plus up to one cleanup interval. A row is created by any request from a new
  source, without authentication, so the tables grow with the **rate of new source addresses** (IPv6 sources are
  plentiful). If new sources arrive faster than cleanup's work bound removes them, the backlog grows; the cycle is
  then reported as incomplete. Edge rate limiting (S-12) and monitoring of the metrics below are what bound it in
  production.
- **Metrics** (on the metrics listener, labels without addresses, users or tenants):
  `sms_signin_limit_cleanup_runs_total{result="success"|"failure"}` (their sum is the number of attempts),
  `sms_signin_limit_cleanup_incomplete_runs_total` (stopped at the work bound or failed, rows possibly left),
  `sms_signin_limit_cleanup_duration_seconds` (histogram), `sms_signin_limit_cleanup_deleted_rows_total{table}`
  (`failure_budgets`, `request_buckets`), and `sms_signin_limit_cleanup_last_success_timestamp_seconds` (0 until a
  cycle succeeds; a failed cycle never moves it). A failed cycle is logged as an error, and an incomplete one as a
  warning. The alert conditions production monitoring must configure are in the security baseline (§9.1).
- **Audit.** One platform event per refused budget and window, and per refusing bucket and five minutes; a flood
  cannot multiply audit writes.
- **Known limits.**
  - **Many networks.** An attacker holding many `/48`s (or many IPv4 addresses) gets a budget for each.
  - **No token bucket per `/48`.** Every `/64` of a `/48` has its own token bucket; only the failure budget is
    aggregated per `/48`.
  - **Valid accounts.** A successful sign-in returns its failure slots, so sign-ins with **valid credentials** (an
    attacker's own account, or several) are limited only by the token bucket of each source (10 per second). They
    can keep the shared password-hashing queue full from a few addresses. The bounded hasher protects memory and CPU,
    but other users then receive `503`. Hashing admission is first-come-first-served, not fair per source.
  - **Shared addresses.** Failures from one NAT address can exhaust its budget for everyone behind it. The budget size
    bounds this but does not prevent it.
  - **Shared pool.** In a load test on the 4-vCPU development container, a sign-in flood on the same host raised `/v1/messages`
    latency (p50 about 4 ms → about 80 ms) whether or not cleanup ran: the flood and the messages API share CPU and
    the database pool.

  Edge rate limiting or a WAF in front of the API, capacity measurements on production hardware, and an evaluation of
  per-`/48` request limits and fair hashing admission are production gates (security baseline S-12); no new
  threshold is set here.

### Client IP addresses

`middleware.ClientIP` determines the address used by the rate limit and the audit log. By default it is the
**direct peer** of the connection; `X-Forwarded-For` and similar headers are ignored. When the peer is listed in
`TRUSTED_PROXIES`, `X-Forwarded-For` is read from right to left, skipping trusted proxies, and the first other
address is the client (an address a client prepends itself is never reached). A forwarded header from a peer that
is not a configured proxy is never read. Behind a load balancer the proxies **must** be configured, or every client
appears to come from the proxy and shares one sign-in limit; in production the API therefore refuses to start
until `TRUSTED_PROXIES` is set explicitly (`none` when there is no proxy). `Forwarded`
and `X-Real-IP` are not used. The access log still records no IP address.

### API key last use (owner decision G4-6)

After a key has authenticated **and** been authorized for a public API request, `apikey.Service.RecordUse` stores
the time in `api_keys.last_used_at` (UTC) — at most once per key per minute: a conditional update skips the write
while the stored time is less than a minute old, also across API instances. The portal therefore shows a time that
can be up to a minute older than the key's latest request, and "Never used" for `null`. Invalid, revoked and
wrongly scoped requests, and keys of an inactive organization, never update it. A failure to record it is logged
and does not fail the request (the time is informational).

Portal users are created locally with `smsctl` (there is no registration endpoint):

```bash
smsctl portal-user create --tenant TENANT_ID --email owner@example.invalid --role owner          # prints a generated password once
printf '%s\n' 'a long password' | smsctl portal-user create --tenant TENANT_ID --email viewer@example.invalid --role viewer --password-stdin
smsctl portal-user list --tenant TENANT_ID
smsctl portal-user unlock --tenant TENANT_ID --email owner@example.invalid
smsctl portal-user revoke-sessions --tenant TENANT_ID --email owner@example.invalid
```

## Migrations

Migrations use [goose](https://github.com/pressly/goose) v3 (ADR-0014) and live in
[`migrations/`](migrations/) as plain SQL files:

- **Naming:** `<UTC timestamp YYYYMMDDHHMMSS>_<snake_case_description>.sql` (timestamps avoid numbering
  collisions between parallel agents; AGENTS.md §10.1). Each file has `-- +goose Up` and, where
  possible, `-- +goose Down` sections. A unit test enforces the naming.
- **Embedded:** the files are compiled into the `migrate` binary (`go:embed`), so it works from any
  directory.
- **Transactions:** each migration runs in its own transaction; a failure rolls that migration back and
  stops. Statements that cannot run in a transaction (for example `CREATE INDEX CONCURRENTLY`) need
  `-- +goose NO TRANSACTION` in that file.
- **Locking:** `migrate` takes a PostgreSQL session-level advisory lock, so two `migrate` processes never
  apply migrations at the same time; the second waits (retrying every 5 seconds, up to 5 minutes).
- **Ordering:** a migration older than the latest applied one is rejected (no out-of-order apply).
- **Version table:** goose records applied versions in `goose_db_version`.
- **Role:** `migrate` runs only as the migration role `sms_migrator` (see "Database roles"); every command
  is refused for a superuser, so all tables are owned by `sms_migrator`.
- **Never automatic:** the API does not migrate on startup. Run `migrate` explicitly.
- **Rollback fails closed:** `migrate down` runs only when **both** hold, and is refused otherwise
  before any connection is made (there is no override flag):
  - `APP_ENV` is set **explicitly** to `development` or `test`. A missing `APP_ENV` is refused (the
    general configuration would otherwise default it to `development`), and `APP_ENV=production` is
    refused: production migrations are forward-only (AGENTS.md §10.1); fix a mistake with a new
    migration.
  - `DB_HOST` is a **loopback IP address** (`127.0.0.1`, anything in `127.0.0.0/8`, or `::1`). Host
    names, including `localhost`, and every non-loopback address are refused, so a rollback can only
    reach a local database.

  `up`, `status`, and `version` are not affected by these rules.

Migrations today:

| File | Content | Retention class |
| ---- | ------- | --------------- |
| `20261125041208_baseline.sql` | No SQL (goose needs at least one migration); creates only goose's version table | — |
| `20261126175603_create_tenants.sql` | The platform-owned tenant registry `tenants` (UUIDv7 `id` from PostgreSQL 18's `uuidv7()`, `display_name`, `status`, timestamps) and the `sms_app` grants | *account* (period undefined, subject to legal review) |
| `20261127150000_create_messaging.sql` | API keys, approved sender IDs, messages and their bodies, idempotency records, dispatch jobs, submission attempts, status history, the platform-owned receipt inbox and correlated receipts; forced RLS with the approved policy on every tenant table; column-level `sms_app` grants (no `DELETE` or `TRUNCATE`) | Per table, in the migration header (account, message metadata, message content, operational); periods undefined |
| `20261127200000_create_portal_accounts.sql` | Portal users (Argon2id hash, role, lockout state), server-side sessions (secret hash only) and the platform-owned login directory (email → tenant and user; the approved RLS guard exception G3-1); forced RLS on the tenant tables; column-level `sms_app` grants (no `DELETE` or `TRUNCATE`) | account (users, directory), operational (sessions); periods undefined |

`tenants` has no `tenant_id` and no RLS policy: it is the global list of tenants, not data belonging to one.
The application role may read it, insert only `display_name`, and update only `status` and `updated_at`.
Its `Down` section drops the table (local development and tests only; production is forward-only).

Commands (run from `backend/` with the `DB_*` variables set; see "Running locally"):

| Command | Effect |
| ------- | ------ |
| `go run ./cmd/migrate up` | Apply all pending migrations, print each result and the new version. |
| `go run ./cmd/migrate status` | List every migration with `applied`/`pending` and its time. |
| `go run ./cmd/migrate version` | Print the current version (`0` if none applied). |
| `go run ./cmd/migrate down` | **Rollback:** undo the most recent migration. Requires an explicit `APP_ENV=development` or `test` and a loopback-IP `DB_HOST` (see above). Run it repeatedly to go further back. |

Exit codes: `0` success, `1` failure (message on stderr), `2` usage error.

## sqlc

[`sqlc.yaml`](sqlc.yaml) compiles SQL in [`queries/`](queries/) against the schema in `migrations/` into
the dedicated package `internal/database/sqlcgen` (pgx/v5 driver; no ORM). Conventions: no JSON tags on
database models, no generated interfaces, nullable columns as Go pointers, `timestamptz` as `time.Time`,
empty slices instead of nil.

The sqlc version (v1.31.1) is locked in [`tools/go.mod`](tools/go.mod), next to oapi-codegen. Regenerate from
`backend/` after changing a query, a migration or `sqlc.yaml`, and commit the result:

```powershell
go generate ./internal/database/...
```

The command is the same in PowerShell and in a Linux or macOS shell. sqlc v1.31.1 builds **without cgo** (it
parses SQL with a WebAssembly build of the PostgreSQL parser), so no C compiler is needed. The first run
compiles sqlc, which takes about half a minute.

**Never edit `internal/database/sqlcgen` by hand.** CI deletes the package, regenerates it, and fails on any
difference, extra or missing file, or non-deterministic output; the Windows job runs the same command.

## OpenAPI code generation (public API v1)

The public API contract [`contracts/openapi/public-api-v1.yaml`](../contracts/openapi/public-api-v1.yaml)
is the source of truth (ADR-0015). Go types and Chi routes are **generated** from it by
[oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) into the package
[`internal/publicapi`](internal/publicapi/) (owner decisions D1–D7, Phase 3 Group 4;
[decision log §9](../docs/engineering/decision-log.md#9-owner-decisions--go-contract-integration-phase-3-group-4-2026-11-25)).

| File | Role |
| ---- | ---- |
| `internal/publicapi/publicapi.gen.go` | **Generated. Never edit by hand.** Models, Chi routes with parameter binding, and the typed ("strict") request/response interface |
| `internal/publicapi/oapi-codegen.yaml` | Generator configuration (`models`, `chi-server`, `strict-server`) |
| `internal/publicapi/generate.go` | The `go:generate` directive |
| `internal/publicapi/publicapi_test.go` | Hand-written tests of the generated types |
| `tools/go.mod`, `tools/go.sum` | A separate module that locks oapi-codegen **v2.8.2** and all its dependencies by checksum, so they never enter the API module or the `api` binary |

The generated code needs one library at run time: `github.com/oapi-codegen/runtime` **v1.9.0** (in `go.mod`).

**Regenerate** after any change to the specification or the configuration, from `backend/`. The same
command works in Linux and macOS shells and in Windows PowerShell or `cmd` (it uses only the Go tool and
forward-slash relative paths):

```bash
go generate ./internal/publicapi/...
```

Then run `go test ./...` and commit the regenerated file together with the change that caused it. Never
fix generated code by editing it: change the specification (through its own review) or the configuration.
CI regenerates the code twice and fails if the result differs from the committed file or between runs
(step "Check generated code is up to date" in the **Go test and build** job; also run on Windows in the
**Go generate check (Windows)** job).

**What is generated, and what is not.** The generated layer routes requests, **binds** path, query and
header parameters to their declared Go types (a value that cannot be parsed, such as `limit=ten`, gives a
`400 validation-error`), reports a missing `Idempotency-Key` (`400 idempotency-key-missing`), and decodes
JSON bodies (invalid JSON gives `400 malformed-request`). It does **not** perform full OpenAPI request
validation — patterns, lengths, ranges, enum membership, required body fields, `additionalProperties:
false`, rejecting `null` where the contract does not allow it, `Content-Type` — and it does **not**
authenticate or authorize. Both are deferred to the first endpoint implementation (owner decision D6).
`TestPublicAPIBindingIsNotValidation` documents exactly which invalid requests still reach a handler.

**Absent, null, and value.** Response fields that the contract makes required and nullable
(`Message.client_reference`, `Message.status_reason`, `MessageList.next_cursor`) are Go pointers without
`omitempty`: they are always present, `null` when nil. Optional fields (`MessageCreateRequest.client_reference`,
optional `Problem` members, query parameters) are pointers with `omitempty`: absent is `nil`, never a zero
value. Go's JSON decoder also turns an explicit `null` into `nil`; rejecting `null` where the contract
forbids it is part of the deferred validation.

**Not mounted in production.** `httpserver.NewRouter` does not register any `/v1` route, so `/v1/*` still
returns the existing `404` problem (owner decision D4). `httpserver.mountPublicAPI` is the integration
point for the first endpoint implementation; today only tests call it. It always replaces the generator's
default error handlers, which would otherwise return raw Go error text as `text/plain`.

**Dependency updates.** Change the generator version only with owner approval, in `tools/`:
`go get -tool github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@<version>`, then `go mod tidy`,
regenerate, and review the diff. `tools/go.mod` also raises `github.com/getkin/kin-openapi` (the
generator's spec parser) to v0.149.0, the first release fixing GO-2026-6789, GO-2026-6795, GO-2026-6800 and
GO-2026-6785 (owner decision, PR #8 review); generated output is byte-identical. Remove that line when the
generator itself requires a fixed version.

## Running locally

There are two ways to run the backend locally:

| | Docker Compose stack (Group 6) | Native (`go run`) |
| - | ------------------------------ | ----------------- |
| Start | `docker compose -f infra/local/compose.yaml up -d --build --wait` (from the repository root) | Start only PostgreSQL in Compose, then `go run ./cmd/migrate up` and `go run ./cmd/api` |
| Needs | Docker with Compose v2.7.0 or later | Go, plus Docker for PostgreSQL |
| Migrations | Automatic: the one-off `migrate` service runs `up` before the API starts | Explicit `go run ./cmd/migrate up` |
| Rollback (`migrate down`) | Not available (refused: `DB_HOST` is not a loopback IP) | Yes |
| Metrics (`:9090`) | Not reachable (inside the container only) | `http://127.0.0.1:9090/metrics` |
| Best for | Running the whole stack, the client portal, reviews | Changing and debugging Go code, rollback, metrics, integration tests |

The Compose stack is documented in [`infra/local/README.md`](../infra/local/README.md): one-command start,
health checks, migration lifecycle, reset, cleanup and troubleshooting. The image is built from
[`infra/docker/backend.Dockerfile`](../infra/docker/backend.Dockerfile):
- **Build:** a Go 1.27.5 builder; static binaries (`CGO_ENABLED=0`, `-trimpath`).
- **Runtime:** a distroless base, user 65532. No shell; both base images pinned by tag and digest.
- **Contents:** `api` (the entrypoint), `migrate`, and `healthcheck`.

`cmd/healthcheck` exists because the runtime image has no `curl`. It uses only the standard library and
accepts only `http` URLs whose host is a loopback IP. It follows no redirects and gives up after 3 s.
Its exit code:
- `0` when `/readyz` answers 200;
- `1` when the API is not ready or unreachable;
- `2` on a usage error.

The rest of this section describes the native way.

### Toolchain

The module pins Go **1.27.5** (`toolchain go1.27.5` in `go.mod`). Install any Go release ≥ 1.21; with the
default `GOTOOLCHAIN=auto`, the `go` command downloads and verifies Go 1.27.5 automatically the first time
you run it in `backend/`. To install 1.27.5 directly instead, use the installer from
<https://go.dev/dl/>. You also need Docker Desktop for the local database.

### Windows (PowerShell) without Docker

Needs PostgreSQL 18 installed on Windows (listening on `127.0.0.1:5432`; add `C:\Program Files\PostgreSQL\18\bin` to
`PATH` for `psql`), Go, and for the portals Node.js and pnpm ([`frontend/README.md`](../frontend/README.md)).

**1. Settings file** (once, from `backend/`): copy the example and replace every `local-dev-only-change-me...` value
with your own local password, `ADMIN_MFA_ENCRYPTION_KEY` with 64 hexadecimal characters, and keep `ADMIN_ORIGIN`:

```powershell
Copy-Item .env.example .env
notepad .env
```

A key for `ADMIN_MFA_ENCRYPTION_KEY` in PowerShell (Windows has no `openssl`):

```powershell
$b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); -join ($b | ForEach-Object { $_.ToString('x2') })
```

**2. Database and roles** (once, from the repository root, as your PostgreSQL superuser `postgres`). Create the
database as that superuser (the role script refuses a database owned by an application role), run the role script, then
set the five role passwords from the file (read by `psql` from the environment, never shown or typed on a command line):

```powershell
psql -h 127.0.0.1 -U postgres -c "CREATE DATABASE sms"
psql -h 127.0.0.1 -U postgres -d sms -v ON_ERROR_STOP=1 -f backend/internal/database/dbroles/provision.sql
```

```powershell
Get-Content backend/.env | Where-Object { $_ -match '^\s*DB_[A-Z_]*PASSWORD=' } | ForEach-Object { $n, $v = $_ -split '=', 2; Set-Item "Env:$($n.Trim())" $v.Trim() }
@'
\getenv p1 DB_MIGRATOR_PASSWORD
\getenv p2 DB_APP_PASSWORD
\getenv p3 DB_ADMIN_PASSWORD
\getenv p4 DB_ADMIN_BOOTSTRAP_PASSWORD
\getenv p5 DB_ADMIN_REVIEW_PASSWORD
ALTER ROLE sms_migrator PASSWORD :'p1';
ALTER ROLE sms_app PASSWORD :'p2';
ALTER ROLE sms_admin PASSWORD :'p3';
ALTER ROLE sms_admin_bootstrap PASSWORD :'p4';
ALTER ROLE sms_admin_review PASSWORD :'p5';
\echo all five role passwords set
'@ | psql -h 127.0.0.1 -U postgres -d sms -v ON_ERROR_STOP=1
```

Run the two `psql` steps again after pulling a change that adds a role (both are idempotent and keep your data), and
the password step after changing a password in `.env`. Close that window afterwards: the commands below must not
inherit its variables (the environment wins over the file).

**3. Run** (from `backend/`, each long-running process in its own window; nothing to set first):

```powershell
go run ./cmd/migrate up
go run ./cmd/api
go run ./cmd/dispatcher
go run ./cmd/admin serve
go run ./cmd/smsctl bootstrap --name "Demo Co" --sender-id EXAMPLECO
go run ./cmd/admin bootstrap --email you@example.invalid
```

`admin bootstrap` prints a single-use setup link; treat it as a password. The portals start from `frontend/` with
`pnpm dev` (http://localhost:5173) and `pnpm dev:admin` (http://127.0.0.1:5174, exactly).

### Windows (PowerShell) with Docker for PostgreSQL, step by step

Run from the **repository root** unless a step says otherwise.

**1. Start PostgreSQL** (first time: create `infra/local/.env` — see
[`infra/local/README.md`](../infra/local/README.md)):

```powershell
Copy-Item infra/local/.env.example infra/local/.env   # first time only; then edit DB_PASSWORD
docker compose -f infra/local/compose.yaml up -d --wait
```

**2. Check that PostgreSQL is healthy** (`STATUS` must show `(healthy)`):

```powershell
docker compose -f infra/local/compose.yaml ps
```

**3. Configure the Go application** for this PowerShell session by loading the same `.env` file (this also
sets `DB_MIGRATOR_PASSWORD` and `DB_APP_PASSWORD`):

```powershell
Get-Content infra/local/.env | Where-Object { $_ -match '^\s*[A-Z_][A-Z0-9_]*=' } | ForEach-Object {
    $name, $value = $_ -split '=', 2
    Set-Item -Path "Env:$($name.Trim())" -Value $value
}
$env:DB_HOST = "127.0.0.1"
$env:APP_ENV = "development"
```

The variables last until you close the window. Setting `APP_ENV` explicitly matters: `migrate down`
(step 9) is refused without it. Use the IP address `127.0.0.1`, not `localhost`: rollback and the
integration tests accept only a loopback IP. Other settings (`DB_SSLMODE`, pool sizes, …) use their
defaults; see "Configuration".

**4. Run migrations** as the migration role (`migrate` refuses the bootstrap superuser):

```powershell
cd backend
$env:DB_USER = "sms_migrator"; $env:DB_PASSWORD = $env:DB_MIGRATOR_PASSWORD
go run ./cmd/migrate up
go run ./cmd/migrate status
```

**5. Start the API** as the application role (Ctrl+C stops it gracefully; the API refuses any other role):

```powershell
$env:DB_USER = "sms_app"; $env:DB_PASSWORD = $env:DB_APP_PASSWORD
go run ./cmd/api
```

**6. Test readiness** in a second PowerShell window:

```powershell
Invoke-RestMethod http://127.0.0.1:8080/healthz      # status: ok
Invoke-RestMethod http://127.0.0.1:8080/readyz       # status: ready
```

With PostgreSQL stopped (step 8), `/readyz` returns `503`:

```powershell
try { Invoke-RestMethod http://127.0.0.1:8080/readyz } catch { $_.Exception.Response.StatusCode.value__ }
```

**7. Run the integration tests** (needs steps 1–3 in this window; from `backend/`). They require
`APP_ENV=test` and refuse to run otherwise. They connect as the **bootstrap superuser** (`DB_USER` and
`DB_PASSWORD` from `.env`, to create throwaway databases) and as the two roles (`DB_MIGRATOR_PASSWORD`,
`DB_APP_PASSWORD`), so repeat step 3 first if you changed `DB_USER` in steps 4–5:

```powershell
$env:APP_ENV = "test"
go test -tags integration ./...
$env:APP_ENV = "development"    # back to development for running the API and migrate down
```

**8. Stop PostgreSQL** (keeps your data; from the repository root):

```powershell
docker compose -f infra/local/compose.yaml stop
```

**9. Reset the local database.** To re-run migrations without deleting the database (needs
`APP_ENV=development` and `DB_HOST=127.0.0.1` from step 3; otherwise `down` is refused):

```powershell
$env:DB_USER = "sms_migrator"; $env:DB_PASSWORD = $env:DB_MIGRATOR_PASSWORD
go run ./cmd/migrate down       # repeat until "database version: 0"
go run ./cmd/migrate up
```

> **WARNING — the next command permanently deletes ALL data in your local database** (it removes the
> Docker volume `sms-local_postgres-data`). It affects only this local Compose project. Use it only when
> you want a completely empty database.

```powershell
docker compose -f infra/local/compose.yaml down -v
docker compose -f infra/local/compose.yaml up -d --wait
```

### macOS / Linux

```bash
cp infra/local/.env.example infra/local/.env      # first time only; then edit the three passwords
docker compose -f infra/local/compose.yaml up -d --wait
set -a; . infra/local/.env; set +a                # export DB_* into this shell
cd backend
DB_USER=sms_migrator DB_PASSWORD="$DB_MIGRATOR_PASSWORD" go run ./cmd/migrate up
DB_USER=sms_app DB_PASSWORD="$DB_APP_PASSWORD" go run ./cmd/api
```

```bash
curl -s http://127.0.0.1:8080/readyz
```

```bash
curl -s http://127.0.0.1:9090/metrics | grep sms_http
```

## Testing

| Kind | Command (from `backend/`) | Needs PostgreSQL? |
| ---- | ------------------------- | ----------------- |
| Unit tests | `go test ./...` | No |
| Unit + integration tests | `APP_ENV=test go test -tags integration ./...` | Yes (`APP_ENV=test`, loopback `DB_HOST`, `DB_*` set: `DB_USER`/`DB_PASSWORD` of the bootstrap superuser, plus `DB_MIGRATOR_PASSWORD` and `DB_APP_PASSWORD`) |

- **Unit tests** use fakes and in-memory listeners only; they never read the process environment or need
  Docker.
- **Integration tests** are the files ending in `_integration_test.go`, compiled only with the
  `integration` build tag. They connect with the `DB_*` variables, but **never use or modify `DB_NAME`
  itself**: every test creates its own empty database `sms_test_<random>` and drops it in cleanup, even
  when the test fails. Your local `sms` database and its data are never touched.
- **Safeguards (fail closed).** Because the tests create and drop databases, `internal/database/dbtest`
  refuses to start unless **all** of these hold, and fails the test with a setup message (never
  containing the password):
  - `APP_ENV=test` is set explicitly — missing, `development`, `production`, or any other value is refused;
  - the `DB_*` configuration is valid (for example, `DB_PASSWORD` is set);
  - `DB_HOST` is a **loopback IP address** (`127.0.0.1` or `::1`) — host names, including `localhost`,
    and non-loopback addresses are refused.

  Only generated `sms_test_<16 hex>` names are ever created or dropped, and never the configured
  `DB_NAME`, even if it starts with `sms_test_`. The tests are not silently skipped when the setup is wrong.
- **Roles in tests.** Every test database is provisioned with the same script as the local stack
  (`dbroles.ProvisionSQL`). If `sms_migrator` or `sms_app` does not exist on the server yet, it is created
  without a password. Tests that log in as a role read its password from `DB_MIGRATOR_PASSWORD` or
  `DB_APP_PASSWORD` and fail with setup instructions if it is missing. **Tests never change a role's
  password or attributes**, because the server may be your local Compose stack: the passwords are set by
  the provisioning script (`infra/local/postgres-init/10-sms-roles.sh`; in CI, the "Provision database
  roles" step). Use the values from `infra/local/.env`.
- Integration tests cover: connecting and pinging (PostgreSQL 18 verified), wrong password and missing
  database errors (without leaking the password), pool limits and closing, transaction commit and
  rollback, migrations (up, status, down, idempotency, failure rollback, the advisory lock, the exact
  list of tables and their owner), `/readyz` with the database available and unavailable, and the
  `migrate` command end to end (as `sms_migrator`; refused as the superuser).
- **Phase 4 Group 1** adds: the roles' attributes, memberships, ownership and exact privileges; everything
  `sms_app` must not do (create tables, views, functions, schemas or temporary tables; truncate; delete;
  choose a tenant's ID or status; read goose's table; `SET ROLE`); the API's and `migrate`'s role checks,
  including privileges granted later; provisioning on a fresh database, run again (idempotent), on a
  database created before role separation (upgrade without data loss), and refusing unsafe states; the
  tenant-context helper (invalid IDs rejected before SQL; the setting cleared after commit, rollback,
  statement error and panic; no leak across reused or concurrent connections; Row-Level Security enforced
  on a test-only table); UUIDv7 generation by PostgreSQL 18 (version 7, time-ordered); the tenant
  repository (lifecycle, invalid transitions, concurrency, pagination, validation); and the RLS catalog
  guard (passes on the migrated schema; detects deliberately unprotected tables).
- CI runs both, against a PostgreSQL 18.7 service container provisioned with the role script, plus
  smoke tests of the built binaries: `migrate` as `sms_migrator` (and refused as the superuser), the API as
  `sms_app` (and refused as the superuser and as `sms_migrator`).
- **RLS evaluation tests** (`internal/database/rlseval/`, Phase 3 Group 7) are the evidence for the
  owner's Row-Level Security decision ([RLS evaluation](../docs/architecture/rls-evaluation.md); ADR-0010
  accepted 2026-11-26); they are not product code. They create server-wide NOLOGIN roles, so they need the build tags
  `integration,rlseval`, `RLS_EVAL_DISPOSABLE_SERVER=1` and a never-migrated maintenance database, and they
  are **never** run against the Compose stack's database. Run them with `bash scripts/rls-evaluation.sh`
  from the repository root: it starts and removes its own disposable PostgreSQL container. CI runs them
  against its ephemeral service container. `RUN_BENCHMARKS=1` adds the manual, indicative benchmark.

## Checks (same commands as CI)

Run from `backend/`. CI uses the pinned versions below (see `.github/workflows/backend-ci.yml`).

```bash
gofmt -l .                                   # must print nothing
go vet ./... && go vet -tags integration ./... && go vet -tags integration,rlseval ./...
go test ./...
go test -race ./...                          # needs a C compiler (cgo); on Windows, run in CI or WSL
APP_ENV=test go test -tags integration -race ./...   # needs local PostgreSQL and the DB_* variables
bash ../scripts/rls-evaluation.sh                     # RLS evaluation tests; needs Docker (own disposable server)
go build -o bin/api ./cmd/api && go build -o bin/migrate ./cmd/migrate
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
```

`govulncheck` analyses the standard library of the `go` found on your `PATH`, so run it with Go 1.27.5
itself on `PATH` (as CI does). If your `PATH` points to an older Go that only delegates to 1.27.5,
govulncheck reports type errors in the standard library rather than results.

## Known follow-ups

- **Windows:**
  - **Docker Desktop checklist** ([`infra/local/README.md`](../infra/local/README.md)): validated by the owner
    on 2026-11-26 with Docker Desktop 4.100.1, Engine 29.9.3 and Compose 5.7.1.
  - **Native PowerShell steps above** (running the Go tools without Docker): not separately reported as
    validated; still open for the owner.
- **Readiness logging:** review the access-log severity of `/readyz` 503 responses (currently `ERROR`,
  per the Group 1 rule for status ≥ 500).
- **Security, later groups:** audit tamper evidence (S-8), an audit retention period and expiry (S-4), an internal
  view of platform security events (needs the admin portal with MFA, D-021), auditing of the `smsctl` tenant
  registry commands (S-14), rate limiting of unauthenticated public API requests (edge, S-12), and the production
  monitoring and alerting of security baseline §9.1 (only the metrics marked implemented there exist) are not
  implemented. The public API limit defaults and quota capacity are development values (S-15).
- **Messaging, later groups:** outbound per-provider throughput limits (D-101), credit reservation and billing, sender ID and API
  key management endpoints, expiry of status callback events and deliveries (G12-10), real provider adapters (after official specifications and approval), and
  retention expiry of message bodies are not implemented.
- **Database roles, later groups:** a reporting role (cross-tenant reads, its own pool and credentials) and a
  break-glass role are not part of Phase 4 Group 1; neither is provisioning outside local development, CI
  and tests. `created_by` / `updated_by` columns are deferred until authenticated actors exist.

## Rules

Follow [`AGENTS.md`](../AGENTS.md) §7 (Go standards), §10 (database standards), and
[`docs/standards/coding-standards.md`](../docs/standards/coding-standards.md). Create packages and
migrations only within an approved task; a merged migration is never edited.
