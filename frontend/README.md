# frontend/

The web applications, built with **React + TypeScript (strict) + Vite + Tailwind CSS v4** in a pnpm
workspace (ADR-0013). Phase 3 Group 5 added the foundation (application shell, the shared UI package with design
tokens, `Button` and `Card`, tooling and CI;
[decision log §10](../docs/engineering/decision-log.md#10-owner-decisions--frontend-foundation-phase-3-group-5-2026-11-25)).
Phase 4 Group 3 added the first working **client portal**
([decision log §20](../docs/engineering/decision-log.md#20-owner-decisions--first-working-client-portal-phase-4-group-3-2026-11-27)):

- **Sign in** with email and password (server-side session cookie; nothing stored in the browser);
- **Messages**: the organization's messages with recipient, sender ID, message ID, submission time and status;
- **Message details** with the customer-visible status history, updated automatically while in progress;
- **Send SMS**: one recipient, an approved sender ID, a character count and the platform's segment estimate, a
  review step, and one idempotency key per intended send (a repeated click or a retry cannot duplicate it).

Phase 4 Group 4 redesigned the portal and added **API keys** for organization owners
([decision log §21](../docs/engineering/decision-log.md#21-phase-4-group-4--enterprise-client-portal-and-api-key-management-2026-11-27)):
a sidebar (menu button below 1024 px), one page header and status badge style, responsive tables, and an API keys
page to list, create (name, permissions and the owner's current password) and revoke keys. A new key is shown **once**, held in memory only, with a
copy button and a `curl` example that uses a placeholder, never the key.

Phase 4 Group 5 refined the portal into an enterprise console without changing its features or API use
([decision log §22](../docs/engineering/decision-log.md#22-phase-4-group-5--enterprise-client-portal-ui-2026-11-28)):
a dark sidebar (a modal menu panel below 1024 px), breadcrumbs, a toolbar and footer inside the messages table
(table from 768 px, the whole row opens the message), a status panel, label–value list, copyable message ID and
status timeline on message details, a step indicator and message preview in the compose review, and refined tokens
with contrast tests.

Phase 4 Group 6 ([decision log §23](../docs/engineering/decision-log.md#23-phase-4-group-6--security-auditability-and-operational-controls-2026-11-28))
adds the **audit log** page (`/audit-log`, owners only, "Security" in the navigation): the organization's security
events newest first, filters by event, outcome and Philippine-time date range, "Load more", and a read-only details
dialog (request ID, IP address, browser). The API keys page shows when each key was **last used** ("Never used"
when it never was; recorded at most once a minute). A sign-in refused by the per-source limits (`429`), or a busy service
(`503`, also on API key creation), explains how long to wait, from `Retry-After`. Each event's outcome badge shows the
stored outcome exactly (an account lock is stored as **Enforced**; no badge relabels another value). Sender and
Viewer see no audit log link; the server refuses them in any case. A sender ID approval by the administration tool
appears as "Sender ID approved" with the sender ID (decision log §23.2).

Phase 4 Group 10 ([decision log §28](../docs/engineering/decision-log.md#28-phase-4-group-10--sms-blasts-2026-12-09))
adds **SMS blasts** ("Blasts" under Messaging, every role): the blast list (`/blasts`); a new blast (`/blasts/new`,
owners and senders) with recipients pasted or read from a CSV or text file (first column; a header row is skipped),
a server-side review (recipients, duplicates removed, invalid entries listed with their position, segments, "Estimated
cost: not available") and a confirmation sent with one idempotency key; and the blast details (`/blasts/{id}`) with
progress, counts per status (refreshed while processing), the recipients with a status filter linking to each message,
and the CSV report download.

Phase 4 Group 11 ([decision log §29](../docs/engineering/decision-log.md#29-phase-4-group-11--opt-out-lists-2026-12-10))
adds the **opt-out list** ("Opt-outs" under Messaging, every role, `/opt-outs`): the organization's opted-out numbers,
newest first, with who added each and a search by number; owners and senders add numbers (typed, pasted or from a CSV
or text file, up to 10,000 at once); owners remove a number after a confirmation that says the removal is audited. The
blast review and details show how many numbers were skipped because they opted out; sending a single SMS to an
opted-out number shows "The recipient has opted out"; the audit log shows additions and removals with masked numbers.

Phase 4 Group 12 ([decision log §30](../docs/engineering/decision-log.md#30-phase-4-group-12--status-callbacks-webhooks-2026-12-10))
adds **status callbacks** ("Status callbacks" under Developers, owners only, `/webhooks`): the organization's callback
endpoints (at most 5) with add (URL, optional description and the current password; the signing secret is shown once,
in memory only), enable or disable, edit description, replace secret (password; new secret shown once), send a test event,
delete after confirmation, and each endpoint's delivery log (event, message link, state, attempts, last error, next
attempt), 25 at a time. The audit log shows endpoint changes with the host only.

Phase 4 Group 8, pull request 8.2 ([decision log §25.10](../docs/engineering/decision-log.md#2510-batch-3-closure-batch-4-and-the-implementation-plan-2026-12-10), G8-85; design DG-9 in the
[platform administration design](../docs/architecture/platform-administration-design.md)) adds the **admin portal**
(`apps/admin-portal`) for internal administrators, against `cmd/admin`'s `/admin/v1`
([`contracts/openapi/admin-api-v1.yaml`](../contracts/openapi/admin-api-v1.yaml)), and moves the client portal's generic
code into `@sms/ui` so that both applications share it (DG-9.2):

- **Sign-in** with email and password, then an authenticator (TOTP) code or one recovery code; a new authenticator's
  enrolment when a Super Admin reset it (key shown once, with a QR code; ten recovery codes shown once);
- **Account setup** through a setup link (`/setup#<token>`; the token is read from the URL fragment and removed from
  the address at once): password, authenticator key with QR code, ten recovery codes shown once;
- **Your account** (every role): profile, recovery codes left and their replacement, password change, own sessions
  with sign-out of any other session;
- **Administrators** (Super Admins only, `admin_users:read` and `admin_users:manage`): the list, invitation (setup link
  shown once), role change, credential reset (new setup link shown once), authenticator reset, sign-out everywhere,
  invitation revocation, disable and enable; nobody acts on their own row;
- every sensitive action asks for an internal **reason** (10 to 500 characters) and, when the server answers
  `403 step-up-required`, for a **current authenticator code** (fresh MFA), then sends the action once more;
- the header shows "Platform administration" and the **environment** reported by the server (a production session
  is never mistaken for a test one); violet admin tokens (`data-app="admin"`) set it apart from the client portal;
  restricted mode (production with fewer than two Super Admins) and a low recovery-code count are shown on every page.

Pull request 8.3 adds **Organizations** (under "Customers", `tenants:read`; the start page of the roles that have it):

- the organization list with a status filter, a name search and "Show more" (cursor pages), and **New organization**
  (`tenants:create`; display name only, created as pending, then opened);
- each organization's page: details, and **Activate**, **Suspend** or **Reactivate** (`tenants:change_status`) with a
  reason and fresh MFA; if another administrator changed the status meanwhile, the page says so and reloads;
- **Rate limits** (`rate_limits:read`), loaded only on request because reading them is audited: the organization's
  and each active API key's submit and read limits, default or override, with **Change** and **Reset to default**
  (`rate_limits:manage`, reason and fresh MFA);
- **Quotas** (`quotas:read`), also loaded on request: the four quotas with today's and this month's usage, and
  **Change quotas** (`quotas:manage`, reason and fresh MFA), which replaces all four (an empty field means no quota).

The client portal's audit log shows these changes with the actor "Platform administrator", never a name or reason.

Pull request 8.4 adds, under "Platform":

- **Security events** (`security_events:read`, Super Admins and Operations): sign-ins to both portals, their rate
  limits and the platform opt-out list, newest first, for the last hour, 24 hours, 7 days or 31 days, filtered by
  event, outcome and a masked source network (for example `203.0.113.0/24`; an exact address is refused); each search
  is recorded in the platform audit;
- **Platform audit** (`platform_audit:read`, Super Admins; owner decision G8-86): every administrative action,
  sign-in and audited read, with the administrator, the reason, fresh MFA and the target, filtered by action, outcome
  and period;
- both show masked source addresses (IPv4 /24, IPv6 /48). **Reveal** (`security_events:reveal_source_ip`, or
  `platform_audit:reveal_source_ip` for the audit) asks for a justification (10 to 500 characters) and fresh MFA, and
  shows the full address in a dialog only; closing it forgets the address, which is never put in the list, the URL or
  browser storage. User agents and details are rendered as text, never as markup (TD-13).

Pull request 8.5a (G8-88) adds sender IDs:

- **Sender ID requests** (under "Customers", `sender_ids:read`, Super Admins and Operations): pending requests of
  every organization, oldest first, with the purpose and reference (customer text, shown as text), the organization's
  current status of the same sender ID and the **conflict indicator** (other organizations holding or requesting the
  same sender ID under the comparison rule); reading it is recorded in the platform audit. **Approve** asks for M360's
  provisioning reference, **Reject** for a reason for the customer; both need `sender_ids:approve`, a reason and fresh
  MFA;
- each organization's page gains **Sender IDs**, loaded on request (an audited read): held sender IDs with
  **Suspend**, **Reinstate** and **Revoke**, the latest requests with **Approve** and **Reject**, and the history,
  which names no administrator. Suspending and revoking need a reason for the customer.

The client portal gains **Sender IDs** (under Account, every role, `/sender-ids`): the organization's sender IDs with
their status and the platform's reason, and its requests, newest first; owners request a sender ID (1 to 11
characters, a purpose, an optional reference) and withdraw pending requests. Only approved sender IDs are offered when
sending; the audit log shows requests, withdrawals and the platform's decisions.

Pull request 8.5b (G8-88) adds sender ID sharing:

- **Sender ID sharing** (under "Customers", `sender_ids:read`): the sharing authorizations, newest first, with their
  terms (document and carrier or partner references, the note for customers, the expiry), members, current holders and
  operations. Super Admins (`sender_ids:authorize_sharing`) **record** an authorization (2 to 50 member organizations
  found by name, M360's provisioning reference), **renew** its terms (never ending earlier), **end** it (choosing the
  organization that keeps the sender ID; the others are revoked with a reason for the customer) and **abandon** an
  operation in progress; each needs a reason and fresh MFA. An organization's **Sender IDs** section shows "Shared
  until …" for a shared sender ID.

The client portal's **Sender IDs** page shows a shared sender ID as "Shared (authorized)", with the end of the
authorization when there is one; it never names the other organizations.

Not here yet, each needing separate owner approval: billing administration; router, data-fetching, form or
headless UI libraries.

## Structure

```
frontend/
├── package.json            Workspace scripts, shared tools, exact Node.js and pnpm versions ("engines")
├── pnpm-workspace.yaml     Workspace packages, 7-day package age policy, exact dependency versions (catalog)
├── pnpm-lock.yaml          The only lockfile for the frontend (separate from contracts/)
├── .npmrc                  engine-strict, save-exact
├── eslint.config.js        ESLint (type-aware typescript-eslint, React hooks, project rules)
├── .prettierrc.json        Prettier, with Tailwind class sorting
├── tsconfig.base.json      Shared strict compiler options
├── apps/
│   ├── admin-portal/       The admin portal (Group 8, DG-9): same layout as the client portal; port 5174
│   │   └── src/features/   auth (sign-in, second factor, enrolment), setup, account, administrators,
│   │                       mfa (QR code, key, code field, recovery codes), step-up (reason dialog, fresh MFA)
│   └── client-portal/      The client portal
│       ├── index.html
│       ├── vite.config.ts  Vite, React, Tailwind, Vitest; production Content Security Policy; dev proxy
│       ├── config/         Build configuration code (Content Security Policy, development proxy) and its tests
│       ├── scripts/        verify-build.mjs: checks the production build
│       └── src/
│           ├── main.tsx
│           ├── app/                App (routes), error boundary
│           ├── components/         App shell (sidebar, menu panel) and brand mark
│           ├── features/auth/      Session context (sign-in, sign-out, central 401 handling), sign-in page
│           ├── features/messages/  Messages list, message details, compose, status presentation
│           ├── features/api-keys/  API keys page, create and revoke dialogs, one-time key display (owners)
│           ├── features/audit-log/ Security audit log page, filters and event details dialog (owners)
│           ├── features/blasts/    SMS blasts: list, new blast (paste or file, review, send), details and report
│           ├── features/opt-outs/  The organization's opt-out list: search, add (paste or file), remove (owners)
│           ├── features/webhooks/  Status callback endpoints, one-time secret display, delivery log (owners)
│           ├── lib/api/            The typed portal API client; schema.gen.ts GENERATED from the contract
│           ├── styles/index.css    Tailwind entry point; imports the shared theme
│           └── test/               Test setup (network guard), fake API transport, render helper
└── packages/
    └── ui/                 @sms/ui: shared design tokens and primitives (owner decision F8)
        └── src/
            ├── theme.css   Design tokens (Tailwind @theme); default colour palette switched off; admin tokens
            ├── Badge, Button, Card, Dialog, Icon (+ tests)
            ├── feedback/, form/, data/, actions/, layout/, navigation/
            │               Alert, EmptyState, Skeleton, form fields, DescriptionList, CopyButton, PageHeader,
            │               SkipLink, ButtonLink (moved from the client portal in Group 8, DG-9.2)
            ├── router/     @sms/ui/router: minimal History-API router (no router library, G3-6)
            ├── http/       @sms/ui/http: the one fetch wrapper (CSRF header, RFC 9457 problems, central 401)
            ├── tokens.test.ts      WCAG AA contrast checks for the tokens
            └── testing/            Test support: contrast, network guard, styling rules
```

Shared tokens and primitives live in `packages/ui`. Components that only one application uses stay in that
application (`src/components/`). `@sms/ui` is consumed as TypeScript source; it has no build step.

**API types are generated** with `openapi-typescript` (types only), never edited by hand:
[`contracts/openapi/portal-api-v1.yaml`](../contracts/openapi/portal-api-v1.yaml) into
`apps/client-portal/src/lib/api/schema.gen.ts`, and [`contracts/openapi/admin-api-v1.yaml`](../contracts/openapi/admin-api-v1.yaml)
into `apps/admin-portal/src/lib/api/schema.gen.ts`. After a contract change run
`pnpm --filter @sms/client-portal generate:api` or `pnpm --filter @sms/admin-portal generate:api`; `pnpm check:api` (and
CI) fails if a committed file is stale. The browser never uses the public `/v1` API or API keys, and each application
calls only its own API.

## Prerequisites

- **Node.js 26.13.1** and **pnpm 10.34.9**, exactly. `engine-strict` refuses other versions.
- Install pnpm with `npm install --global pnpm@10.34.9`.

## Commands

Run from `frontend/`:

| Command                             | What it does                                                                            |
| ----------------------------------- | --------------------------------------------------------------------------------------- |
| `pnpm install --frozen-lockfile`    | Install exactly what the lockfile records (what CI does)                                |
| `pnpm dev`                          | Development server for the client portal at http://localhost:5173                       |
| `pnpm dev:admin`                    | Development server for the admin portal at http://127.0.0.1:5174                        |
| `pnpm build`                        | Production builds into `apps/*/dist/`, then build verification of each                  |
| `pnpm preview`                      | Serve the client portal's production build at http://localhost:4173                     |
| `pnpm preview:admin`                | Serve the admin portal's production build at http://127.0.0.1:4174                      |
| `pnpm test`                         | Unit and component tests (Vitest, jsdom, Testing Library) in every package              |
| `pnpm typecheck`                    | TypeScript type check of every package                                                  |
| `pnpm lint`                         | ESLint, failing on any warning                                                          |
| `pnpm format` / `pnpm format:check` | Format with Prettier / check formatting                                                 |
| `pnpm audit`                        | Dependency vulnerability audit; fails on moderate or higher                             |
| `pnpm check:api`                    | Fails if either application's generated API types differ from its contract              |
| `pnpm check`                        | API types, formatting, lint, type check, tests, build: everything CI runs but the audit |

The commands work the same on Linux, macOS and Windows. CI runs them on Linux; Windows compatibility is
validated by the owner's local Windows testing (owner decision, 2026-11-27).

## Dependencies and the package age policy

- Exact versions are defined once, in the `catalog:` section of `pnpm-workspace.yaml`. Each `package.json`
  refers to them as `"catalog:"`.
- Adding a dependency needs owner approval (`AGENTS.md` §2 rule 5).
- **Minimum release age: 7 days** (`minimumReleaseAge: 10080` in `pnpm-workspace.yaml`). It applies to
  direct and transitive packages. Behaviour verified for pnpm 10.34.9 in Group 5:
  - when pnpm resolves versions, it refuses any version published less than 7 days ago
    (`ERR_PNPM_NO_MATURE_MATCHING_VERSION`), and never falls back to a newer one;
  - when the registry metadata has no publication time, it fails (`ERR_PNPM_MISSING_TIME`).
- `minimumReleaseAgeStrict` and `minimumReleaseAgeIgnoreMissingTime` are also set, as the owner requested.
  They are pnpm 11 settings that pnpm 10.34.9 does not read; its behaviour already matches them.
- **Limitation:** pnpm 10 applies the age check when it _resolves_ versions: adding, updating, or creating
  the lockfile. Installing from an existing lockfile (`--frozen-lockfile`, as CI does) does not re-check
  the versions already recorded there. The lockfile must therefore always be produced by pnpm with this
  configuration, and every lockfile change is reviewed. In Group 5:
  - every one of the 275 package versions in the committed lockfile was checked against the registry and
    found to be at least 7 days old;
  - a from-scratch resolution reproduced the lockfile byte for byte.

## Design tokens and components

- Colours are **semantic tokens** only: `bg-surface`, `text-text-muted`, `border-border-strong`,
  `bg-primary`, `text-danger`, and so on. Tailwind's default palette is switched off, so classes like
  `bg-blue-500` produce nothing.
- A test rejects default palette colour names and arbitrary values (`bg-[#…]`) in source files.
- ESLint rejects inline `style` attributes, unless a disable comment on that line gives the reason.
- `tokens.test.ts` checks WCAG 2.2 AA contrast:
  - 4.5:1 for every text and background pair the components use;
  - 3:1 for the focus indicator and component boundaries.
- Every focusable element gets the same visible focus outline: 2 px in the `focus` colour, offset onto the
  background.
- Light theme only. The colours and the "Client Portal" label are neutral placeholders until branding is
  decided. Fonts are the operating system's own.
- The admin portal sets `data-app="admin"` on `<html>`, which replaces the primary, focus and navigation tokens with
  violet ones (`theme.css`; the same contrast checks run for both sets), so the two applications are never confused.
- Responsive layout is mobile-first and checked at 360, 768 and 1280 px.

## Frontend security rules

**Network calls only through the typed portal API client, to the page's own origin; no browser persistence.**
The session is an `HttpOnly` cookie managed by the server; the CSRF token is kept in memory only and sent in
`X-CSRF-Token` on every state-changing request. Three layers enforce the rules:

1. **ESLint** rejects:
   - `fetch` everywhere except `packages/ui/src/http/http.ts`, the one wrapper both applications' typed clients use
     (owner decision G3-6; DG-9.2);
   - `XMLHttpRequest`, `WebSocket`, `EventSource` and `navigator.sendBeacon`;
   - `localStorage`, `sessionStorage`, `indexedDB`, `caches`, `navigator.serviceWorker` and `document.cookie`;
   - `dangerouslySetInnerHTML`.
2. **Tests** replace the browser network APIs with functions that throw, so any test that reaches the real
   network fails (`@sms/ui/testing`, `installNetworkGuard`). Pages are tested through an injected fake
   transport (`src/test/fake-api.ts`).
3. **The production build** contains a Content Security Policy in a `<meta>` element:
   - `connect-src 'self'` lets the page call only its own origin (the portal API, or the admin API for the admin
     portal); every other host is refused;
   - only same-origin scripts and styles are allowed, with nothing inline.

   `scripts/verify-build.mjs` fails the build if the policy is missing or misplaced, if `index.html` has
   inline code, or if source maps are produced.

   The development server is not covered by this policy, because hot reload needs a WebSocket and inline
   scripts. When hosting is decided, the policy (plus `frame-ancestors`) should also be sent as an HTTP
   header.

The build reads no environment variables. Anything exposed to the Vite client bundle (`VITE_*`) is public,
so secrets never go there (`AGENTS.md` §8.10).

## Error boundary scope

`AppErrorBoundary` shows a "Something went wrong" screen with a reload button when a component below it
fails while rendering, in a lifecycle method or in a constructor. It does **not** catch errors in event
handlers or asynchronous code (promises, timers). It also does not catch errors in the boundary itself or
in the application shell outside it. Error details are never shown to the user.

## Running with the local API (development proxy)

Start the backend stack from the repository root with
`docker compose -f infra/local/compose.yaml up -d --build --wait` ([`infra/local/README.md`](../infra/local/README.md)),
then run `pnpm dev` here and open http://localhost:5173.

To sign in you need a portal user: create one with `smsctl portal-user create`
([`infra/local/README.md` §4](../infra/local/README.md#4-use-the-client-portal-in-the-browser-phase-4-group-3)).
Open the portal as **http://localhost:5173** (the session cookie is `Secure`; browsers accept that over plain
HTTP for `localhost` only).

The Vite development server forwards **`/healthz`, `/readyz` and `/portal`** to the API at
`http://127.0.0.1:8080` (`apps/client-portal/config/dev-proxy.ts`; owner decisions L5 and G3-6):

- **One origin:** the portal and the API share one origin in development, so the session cookie is
  first-party and the API needs no CORS.
- **The public API is not proxied:** no `/v1` path. Any other path is answered by Vite itself.
- **The proxy applies to `pnpm dev` only**, not to `pnpm preview`.
- **The target is fixed at port 8080**, the default `API_PORT`. Making it configurable would need Node.js
  type definitions, which are not added.

The "Local stack check" CI job starts the stack and `pnpm dev`, then checks:

- `/readyz` and `/healthz` answer through the proxy;
- `/v1/messages` is not proxied.

## Running the admin portal with the local admin API

Start `cmd/admin` with the `admin` profile and create the first Super Admin with the bootstrap tool
([`infra/local/README.md`](../infra/local/README.md), "Platform administration"); it prints a setup link
`http://127.0.0.1:5174/setup#<token>` once. Then run `pnpm dev:admin` here and open that link.

- **The address is http://127.0.0.1:5174**, the default `ADMIN_ORIGIN`: `cmd/admin` accepts state-changing requests only
  from that exact origin, so the development server listens on 127.0.0.1 (not "localhost", which may resolve to `::1`).
  The `__Host-` session cookie is `Secure`; Chromium accepts it over plain HTTP on 127.0.0.1 and localhost.
- **The proxy** forwards `/healthz`, `/readyz` and `/admin/v1/` to `cmd/admin` at `http://127.0.0.1:8081`
  (`apps/admin-portal/config/dev-proxy.ts`). The API key ends with a slash: Vite matches keys as path prefixes, and
  "/admin" would also send the application's own `/administrators` page to `cmd/admin` on a full page load.
- **Nothing else is proxied:** neither the client portal API nor the public API; `cmd/admin` serves neither.
- Sensitive values (setup links, TOTP keys, recovery codes) are shown once, marked `data-sensitive`, and leave the page
  when their panel or dialog closes; the tests check that none remains in the DOM.

## uqr source review

The admin portal draws QR codes with **`uqr@0.1.3`** (approved by the owner subject to a source review, G8-50; MIT
licence; no dependencies; no install scripts). It is pinned exactly in the catalog. Only `encode()` is used: the
module returns a matrix of booleans, and `src/features/mfa/QrCode.tsx` turns each row's dark runs into one SVG path of
numbers (`M x y h n v1 h-n z`). The encoded value never enters the markup, nothing is inserted as HTML, and the Content
Security Policy is unchanged. A test feeds hostile text (`<script>`, `onerror`) and checks the SVG contains only `rect`
and `path` elements.

Review recorded for pull request 8.2 (2026-12-10):

- **Integrity:** the registry tarball's `sha512` (also recorded in `pnpm-lock.yaml`) and `sha1` match the registry
  metadata. The package holds `dist/index.{mjs,cjs,d.ts,d.mts,d.cts}`, `README.md`, `LICENSE` and `package.json`.
- **Published code:** `dist/index.mjs` was read in full. It is a pure QR encoder (a port of Project Nayuki's QR Code
  generator): no network, file system, `eval`, `Function`, dynamic import, globals or DOM access. Its `renderSVG` and
  other renderers build strings; they are not used.
- **Source match:** the source of tag `v0.1.3` of `github.com/unjs/uqr` (commit `23ac4e3`, 2026-04-03) was compiled
  (types stripped) and compared with `dist/index.mjs`. The only differences are build artefacts: enum lowering, field
  order, removed assertions, tree-shaken unused helpers, renamed locals and literal forms. The published
  `package.json` differs from the tag's only by fields stripped at publication (`packageManager`, `prepublishOnly`).
- **Changes since 0.1.2:** comments, regular expressions and style; no behavioural or security-relevant change.
- **Age:** published 2026-04-03, well past the 7-day minimum release age; the lockfile resolved only this one new
  package.

## Routing

No router library (owner decision G3-6): `@sms/ui/router` (about 50 lines on the History API) provides the
current path, navigation and links to both applications. Client portal routes: `/messages` (also `/`),
`/messages/new`, `/messages/{id}` and the other pages in its navigation. Admin portal routes: `/setup` (no session),
`/administrators`, `/account`, and `/` (the first page the administrator may use). Without a session every other path
shows the sign-in page. Hosting must serve `index.html` for every client-side path (Vite's
development server already does).

Follow [`AGENTS.md`](../AGENTS.md) §8 (Frontend standards).
