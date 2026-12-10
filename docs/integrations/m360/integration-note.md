# M360 SMS Integration Note

| Status | Owner | Last updated |
| ------ | ----- | ------------ |
| Draft — reference summary of M360's SMS API documentation. **Owner decision 2026-12-09 ([decision log §26](../../engineering/decision-log.md#26-owner-decisions--m360-upstream-provider-sms-blasts-and-the-m360-compatible-simulator-2026-12-09)):** M360 is the upstream aggregator (pending partner ratification); until M360 approves the service application, the simulator mimics M360's documented API (§10). **Phase 4 Group 9 ([decision log §27](../../engineering/decision-log.md#27-phase-4-group-9--m360-adapter-and-m360-compatible-simulator-2026-12-09)) implements the adapter and the M360-compatible simulator** (§10); the adapter never connects to M360. Every open item in §8 is unanswered | Project owner | 2026-12-10 |

## 1. Source document (reference only)

| Field | Value |
| ----- | ----- |
| Title | One API Technical Documentation |
| Document reference | M360-L3-AP-001 |
| Revision | 1.2.3, effective 2024-12-20 |
| Classification | **CONFIDENTIAL** (M360) |
| Received | From the project owner, 2026-12-09 |
| Storage | **Outside Git**, in the owner's records. `TODO(owner): record the storage location` |

Rules for this note:

- The facts in §3 come from that document; each cites its section. They cover the **SMS channel only**.
- Anything the document does not state is marked `TODO(telco-confirm)` and listed in §8. It must not be filled in
  from general knowledge (`AGENTS.md` §2 rule 4).
- The document itself is never committed to this repository.

## 2. Status of this integration

- **Operating model.** On 2026-12-09 the owner decided to use M360 as the upstream aggregator (decision M360-1),
  reversing D-160 and D-118 (direct aggregation only). It is owner-approved, **pending partner ratification** (decision
  log §17). The service application with M360 is in progress.
- **Development.** Simulator-only development continues; the simulator is extended to mimic M360's documented API
  (decision M360-2, §10 below). Building the M360 adapter extends ADR-0012's limited scope and starts only in an
  authorized implementation group.
- **Related.** D-164 (per-message status and a 95 % "sent rate" requested for the Chinese partners' clients).

## 3. Facts from the documentation (SMS)

### 3.1 Requirements (§2.1, §2.2)

- An active M360 account and a client application. The application provides an **app key** and **app secret**.
- The SMS HTTP service enabled on the account ("Unauthorized to use Platform." otherwise).
- A **provisioned SMS sender ID** on the M360 account.
- The **DLR webhook is optional**, configured by the client in the M360 Client Dashboard.
- Sending to non-Philippine numbers needs the international service enabled. Out of scope (D-043).

### 3.2 Sending (§4.1 a, §4.2)

- `POST https://api.m360.com.ph/v4/sms/send`, `Content-Type: application/json`.
- **Authentication:** `app_key` and `app_secret` are fields of the JSON request body.
- **Request fields:**
  - `from`: the sender ID, at most **11** characters, provisioned on the account;
  - `to`: an **array** of mobile numbers, so several recipients per request are possible;
  - `dcs`: the data coding scheme (default 0);
  - `request_id`: the client's identifier, echoed in delivery reports (at most 100 characters, §4.4);
    "special characters are not allowed";
  - `content.text`: the message text;
  - `is_intl`: true for non-Philippine numbers.
- **Response:** HTTP status plus a `data` array with **one result per recipient**:
  - success: `code` 201 "Created", a `transid` unique per recipient, `to`, `telco_id`, and `message_count`;
  - failure for one recipient: for example `code` 400 with `message` "Insufficient Credits.";
  - a single request can therefore partly succeed.

### 3.3 HTTP status codes and errors (Appendix A)

| HTTP | Meaning (M360) |
| ---- | -------------- |
| 201 | Processed by the M360 platform |
| 400 | Payload error; the description is in `message` |
| 401 | The account is not authorized |
| 404 | The `app_key` or `app_secret` may be wrong |
| 410 | The account's test credits are used up |
| 503 | The service is deactivated |

SMS error **messages are free text, not codes**. They include:
- invalid credentials;
- a missing `to` or an invalid number format;
- the sender ID not provisioned, or inactive;
- an invalid `dcs`;
- content longer than 1,530 or 670 characters;
- special characters in `request_id`;
- "Insufficient Credits."

### 3.4 Numbers, encodings and networks (Appendices B to D)

- **Philippine numbers** are accepted as `+639…`, `639…`, `09…` or `9…`. Our E.164 form (`+639…`) is accepted.
- **Data coding schemes:**

  | `dcs` | Encoding | Maximum content |
  | ----- | -------- | --------------- |
  | 0 | SMSC default alphabet | 1,530 characters |
  | 1 | ASCII | 1,530 characters |
  | 3 | Latin-1 | 670 characters |
  | 8 | UCS-2 | 670 characters |

- **`telco_id`:** 0 undefined, 1 Globe, 2 Smart, 3 Sun, 4 DITO.

### 3.5 Delivery reports (§4.4)

- M360 sends an HTTP `POST` with JSON to the client's DLR webhook. The webhook must answer **2xx within
  10 seconds**; M360 retries **up to 3 times**.
- **Fields:**
  - `transid` and `request_id`, which correlate the report to the message;
  - `channel`, `from`, `to`;
  - `status_code`, plus `error_code` and `error_message` when the message failed;
  - `datetime`, formatted `yyyyMMddHHmmss`, with no time zone stated;
  - `message_count`, `telco_id`.
- **SMS status codes:**

  | Code | M360 name | M360 description |
  | ---- | --------- | ---------------- |
  | 8 | Acknowledge / Successful | Successfully acknowledged by the telco provider |
  | 16 | Rejected | Rejected by the telco provider |
  | 34 | Expired | The transaction has expired |

  **No SMS status means "delivered to the handset".**
- **The document states no authentication for the webhook:** no signature, token, or source IP list.

### 3.6 Not used

- **Other channels and features:** Viber, WhatsApp, email and RCS (RBM), failover between channels, and
  templates. New messaging channels are prohibited (`AGENTS.md` §1).
- **Incoming messages (MO webhook, access codes).** These relate to keyword opt-out (MVP-15, Post-MVP).

## 4. Fit with the platform

| Our platform | M360 | Assessment |
| ------------ | ---- | ---------- |
| Provider interface (ADR-0012), simulator only | REST and JSON over HTTPS | One new adapter behind the existing interface. Business logic is unchanged |
| One message per recipient | `to` is an array; each recipient gets its own result and `transid` | **Proposed:** send **one recipient per request**. Each of our messages then has exactly one M360 result, with no partial outcomes to untangle. To revisit if throughput requires batching |
| Internal message ID | `request_id`, echoed in reports; special characters not allowed | **Proposed:** our message UUID without hyphens (32 hexadecimal characters). `TODO(telco-confirm): the allowed characters and maximum length of request_id` |
| Provider message reference | `transid` | Stored as the provider reference for correlating reports |
| Encoding `gsm7` | `dcs` 0 | Our shared segmentation function chooses the encoding |
| Encoding `ucs2` | `dcs` 8 | Same |
| Maximum length 1,600 characters (D-144) | 1,530 (GSM) or 670 (UCS-2) characters, which is 10 segments | **Mismatch.** We would accept messages that M360 refuses. **Proposed:** set the provider maximum at 10 segments, refused at our API before acceptance (D-144 deferred the segment maximum to provider policy) |
| Segment count | `message_count` per recipient | Compare the two for reconciliation; record any difference |
| Sender ID 1–32 characters | `from` at most 11 characters, provisioned on the M360 account | **Mismatch.** Sender ID approval (Group 8, G8-25) must also confirm that M360 has provisioned it. This settles part of TD-9; the rest is in §8 |
| Philippine numbers in E.164 | Accepted | No change |

**Languages.** The owner expects the partners' clients to send **English or Tagalog**.
- These fit the GSM default alphabet, including ñ and Ñ, so messages normally use `dcs` 0: 1,530 characters,
  153 per segment in multi-part messages.
- Curly quotes, emojis or other characters outside that alphabet switch a message to UCS-2 automatically: 670
  characters, 67 per segment. Such characters often come from word processors and phone keyboards.

## 5. Status mapping (proposal; owner decision)

Our implemented transitions allow `submitted → delivered | undelivered | unknown`
(`internal/messaging/status.go`).

| M360 event | Proposed internal state | Customer status and reason |
| ---------- | ----------------------- | -------------------------- |
| Per-recipient 201 | `SUBMITTED` | `provider_accepted` |
| DLR 8, acknowledged by the telco | `DELIVERED` (**owner decision G9-2: option A**) | `delivered`, meaning "acknowledged by the mobile network" for M360 |
| DLR 16, rejected by the telco | `UNDELIVERED` | `undelivered`, `provider_reported_undelivered` |
| DLR 34, expired | `UNDELIVERED` | `undelivered`, `provider_reported_expired` |
| No report within the reporting window | `UNKNOWN` | `unknown`, `no_final_report_received` |
| Timeout or no response on send | `SUBMIT_UNCERTAIN` | `submission_uncertain`. **Never resent automatically:** M360 documents no duplicate protection for `request_id` |

**Options for DLR 8:**

| Option | Consequence |
| ------ | ----------- |
| A. Map to `delivered`, documenting that for M360 it means "accepted by the mobile network", not handset delivery | No contract change. The status name says more than M360 reports |
| B. Add a customer status, for example `network_accepted` (final) | Precise. An additive change to the public API contract, which allows new status values within `/v1` |
| C. Leave the message `provider_accepted` until the window ends | **Not viable:** every message would end `unknown` |

Under D-164's proposed definition, every outcome from `provider_accepted` on counts as "sent", so A or B
works for the 95 % target.

**Send errors (proposed classes; to be confirmed with M360):**
- **Permanent, so the message ends `rejected`:**
  - the sender ID is not provisioned or is inactive;
  - the number format is invalid.
- **Not sent, retryable, with an operator alert:**
  - "Insufficient Credits.";
  - HTTP 410 (test credits used up);
  - HTTP 401 or 404 (credentials);
  - HTTP 503 (service deactivated).

  These are account problems rather than problems with the message. Retries stop at the maximum message age.
- **Ambiguous:** a timeout, a lost connection or an unparseable response.

## 6. Security requirements

- **Credentials.** The app key and app secret are secrets: loaded from the environment or a secret manager, never
  stored in the repository, and never logged. They travel in the request body, so **request bodies sent to M360
  are never logged**. Message text must not be logged in any case.
- **The DLR webhook must be authenticated before going live.** The documentation defines no mechanism, so a forged
  report could change message statuses.
  - `TODO(telco-confirm): the webhook's authentication method and source IP addresses.`
  - Until M360 answers, the webhook stays unexposed.
  - Acceptable mechanisms, in order of preference:
    1. a signature defined by M360;
    2. a secret path token in the configured URL **together with** an allowlist of M360's source IPs;
    3. mutual TLS, if M360 offers it.
- **Untrusted input.** Reports are validated strictly. The raw report is stored first and processed afterwards,
  with an answer inside 10 seconds. Processing is idempotent and tolerates duplicated, late or missing reports
  (messaging reliability §5).
- **Personal data.** Recipient numbers and message text go to M360, a third-party processor. A data-processing
  agreement and M360's retention terms are needed (RA 10173).

## 7. Operational notes

- **M360 credits.** Our M360 account is **prepaid** ("Insufficient Credits.", HTTP 410). Its balance needs
  monitoring and alerts.
- **Lost reports.** Reports are lost after 3 failed retries. Our webhook's availability directly affects how many
  messages end `unknown`.
- **Throughput.** Outbound throughput limits come from the M360 agreement (`AGENTS.md` §11.4) and are unknown.
  Phase 4 Group 14 enforces one shared limit, `DISPATCH_MAX_RATE` (hand-offs per second across all dispatchers),
  which is **required** with `SMS_PROVIDER=m360` and has no default; it is shared fairly between organizations
  ([decision log §32](../../engineering/decision-log.md#32-phase-4-group-14--fair-sending-and-capacity-2026-12-10)).

## 8. Open questions for M360 (`TODO(telco-confirm)`)

1. **DLR webhook security.** Is there a signature or token? From which source IP addresses are reports sent? Is
   mutual TLS available?
2. **Duplicates.** Is a repeated `request_id` rejected, ignored, or sent again?
3. **`request_id`.** Which characters are allowed, and what is the maximum length?
4. **Limits.**
   - Throughput per account and per sender ID.
   - **How throughput is measured** (Phase 4 Group 14): per request, per recipient, or per SMS segment; per second
     or over another window; and what happens when it is exceeded (HTTP status, queueing or rejection). Our
     `DISPATCH_MAX_RATE` counts hand-offs (one recipient per request) per second, shared by every dispatcher
     ([decision log §32](../../engineering/decision-log.md#32-phase-4-group-14--fair-sending-and-capacity-2026-12-10), G14-2);
     if M360 counts segments, the setting must be derived from the contracted value and the average segment count.
   - Concurrent connections.
   - Maximum recipients per request.
   - Recommended client timeout.
5. **Errors.** Are stable, machine-readable SMS error codes available for send responses and for DLR
   `error_code`?
6. **Delivery reports.**
   - The time zone of `datetime`.
   - Whether status 8 can ever mean handset delivery.
   - Whether more than one report can arrive per message.
   - How long before a message expires (status 34).
7. **Sender IDs.**
   - The allowed characters, and whether they are case-sensitive.
   - The provisioning process and turnaround.
   - Per-network registration.
   - Whether M360 can share a sender ID between our customers (G8-69).
8. **Numbers.** Appendix B gives numbers starting with 8 as 10 digits after the country code, except one example
   (`827240057`) with 9. How long are they? (The simulator accepts 10 digits.)
9. **Encoding.**
   - How characters from the GSM extension table (for example `€`, `[`, `]`) are counted.
   - What `message_count` counts.
   - Whether `dcs` 0 behaves as GSM 03.38.
10. **Test environment.** Is there a sandbox or test credits, and how are they used without real recipients?
11. **Commercial.**
    - Prices.
    - Acceptance and uptime commitments, needed for D-164.
    - Support hours and escalation.
12. **Data protection.**
    - A data-processing agreement.
    - Where data is stored.
    - Retention of message text and numbers at M360.
13. **Opt-out.** Does M360 maintain or enforce recipient blocklists for SMS? Opt-out appears in the document only
    for failover.

## 9. Decisions still needed

1. **Partner ratification** of the operating model (M360-1) and of the blast scope (M360-6).
2. **Production use** of the adapter: M360's approval, real credentials in a secret manager, the webhook
   authentication of §8 item 1, and owner approval (gates PG-1, PG-9).
3. **The 95 % commitment.** Measurement and commitment (D-164; owner and business partner).

Decided on 2026-12-09 (decision log §27): Group 9 authorized and ADR-0012 extended (G9-1, G9-6); DLR 8 shown as
`delivered` (G9-2); the 10-segment limit enforced at acceptance (G9-3); the webhook protected by a secret path
token and an optional source allowlist until M360 documents its own mechanism (G9-4).

## 10. M360-compatible simulator (decision M360-2; implemented in Phase 4 Group 9)

Implemented as `backend/internal/messaging/provider/m360/m360sim` and the executable `backend/cmd/m360sim` (optional
`m360` profile of the local Compose stack). The adapter is `backend/internal/messaging/provider/m360`. How to run
both, and the scenario list, are in `backend/README.md` ("M360 adapter").

Until M360 approves the service application, the simulator reproduces M360's **documented** SMS behaviour, so the
M360 adapter can be built and tested without M360:

- **Send API:** `POST /v4/sms/send` on a local base URL, with M360's request fields, the per-recipient `data` array
  (`code` 201 with `transid`, `telco_id` and `message_count`, or a per-recipient 400 with its `message`), and the
  documented HTTP errors (400, 401, 404, 410, 503) with their documented messages.
- **Delivery reports:** `POST` to the platform's delivery-report endpoint with the documented payload and SMS status
  codes 8, 16 and 34, including the webhook's timing rule (answer within 10 seconds, at most 3 retries).
- **Scenarios** (S3 and S4 still apply): acceptance; refusal (sender ID not provisioned, invalid number,
  insufficient credits); timeouts and lost responses; delayed, duplicated, out-of-order and missing reports; reports
  for unknown `transid`; throttling.
- **Only documented behaviour is reproduced.** Every undocumented point in §8 is a simulator setting labelled
  *unknown*, with a conservative default (for example: no duplicate protection for `request_id`, no guaranteed
  report).
- **No route to M360 (S6):** the simulator runs locally, the adapter's base URL points at it, and no M360
  credentials exist in any environment. Switching to M360 needs M360's approval, credentials in a secret manager,
  the open questions of §8 answered (at least webhook authentication), and owner approval (gates PG-1, PG-9).
- **Honest reporting (S7):** results are "verified against the M360-compatible simulator (documentation rev.
  1.2.3)", never "verified against M360".
