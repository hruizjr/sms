// Code generated from contracts/openapi/portal-api-v1.yaml by openapi-typescript. DO NOT EDIT.
// Regenerate with: pnpm --filter @sms/client-portal generate:api
/* eslint-disable */
export interface paths {
    "/portal/v1/api-keys": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List API keys
         * @description The organization's API keys, active and revoked, oldest first. A key's secret and its stored
         *     hash are never returned. Requires `api_keys:manage`.
         */
        get: operations["listApiKeys"];
        put?: never;
        /**
         * Create an API key
         * @description Creates an API key of the organization with a name and the public API permissions (scopes) it
         *     grants. The owner must re-enter their current password (`current_password`, owner decision G4-7):
         *     a wrong password, or an account that is temporarily locked, receives `403`
         *     (`reauthentication-failed`) and no key is created. Failed attempts count toward the same account
         *     lockout as failed sign-ins. The password is never stored or logged. `503` (`service-busy`) means
         *     the password could not be checked now and no key was created. The response contains the full key
         *     (`key`) **once**: the platform stores only a hash of its secret and can never return it again.
         *     Requires `api_keys:manage`.
         */
        post: operations["createApiKey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/api-keys/{api_key_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Revoke an API key
         * @description Revokes an API key of the organization. The key is refused by the public API from the next
         *     request on (`401`). The key stays listed as `revoked`; revocation cannot be undone. Revoking a
         *     key that is already revoked returns it unchanged. A key of another organization is reported as
         *     `404`, exactly like a key that does not exist. Requires `api_keys:manage`.
         */
        delete: operations["revokeApiKey"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/audit-events": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List security audit events
         * @description The organization's security audit events, newest first, optionally filtered by action, outcome
         *     and time range. Read-only: this API has no way to change or delete an event, and the application
         *     cannot change or delete them in the database either (a database superuser still can; see the
         *     Security audit log section). Requires `audit_log:read`
         *     (owners); other roles receive `403` and the refusal is itself recorded.
         */
        get: operations["listAuditEvents"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/billing": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read the organization's balance and rate
         * @description The organization's prepaid balance (available, and reserved for accepted messages not yet charged or
         *     released) and its current rate per segment, or `null` when no rate is configured (the organization cannot
         *     send). Only the caller's organization is ever returned. Requires `billing:read` (owners only). Reading it
         *     is not audited.
         */
        get: operations["getBilling"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/billing/entries": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List the organization's ledger entries
         * @description The organization's prepaid credit ledger, newest first: top-ups, adjustments, and the reservation, charge
         *     or release of each message or blast, each with the balance after it. Entries are never changed or
         *     removed; corrections are new entries. Requires `billing:read` (owners only).
         */
        get: operations["listBillingEntries"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/blast-previews": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Check a blast before sending it (the review step)
         * @description Validates a blast without storing or sending anything (owner decision M360-6: a review and
         *     confirmation step before a blast is sent). Recipients are normalized first: spaces, dashes, dots and
         *     parentheses are removed, and the local forms `09XXXXXXXXX` and `639XXXXXXXXX` become `+639XXXXXXXXX`.
         *     The answer counts the distinct valid recipients and the repeated ones, lists the first 100 invalid
         *     entries, counts the recipients on an opt-out list now (they would be skipped), and gives the segments of
         *     the message and whether the sender ID is approved, and the estimated cost of the blast (`cost`: rate ×
         *     `total_segments`, opted-out recipients excluded) with the available balance. It does not check usage quotas
         *     and reserves nothing (the submission does both). Requires `messages:send`. Not rate-limited as a
         *     submission.
         */
        post: operations["previewBlast"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/blasts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List blasts
         * @description The organization's blasts, newest first, with their progress. Requires `messages:read`.
         */
        get: operations["listBlasts"];
        put?: never;
        /**
         * Send a blast (one message to many recipients)
         * @description Accepts a blast through the same messaging engine and rules as `POST /v1/blasts` (decision log §28):
         *     up to 100,000 recipient entries, normalized as in the review step; every entry must be valid or the
         *     whole request is refused (`400`, the first 100 invalid entries in `errors` as `/recipients/<index>`);
         *     repeated numbers receive the message once; the whole blast must fit in the organization's usage
         *     quotas or nothing is stored (`429 quota-exceeded`, reason `quota_exhausted` or
         *     `blast_exceeds_quota`). The portal generates one `Idempotency-Key` per intended blast and reuses it
         *     on retries. One request of the organization's submit rate limit. Recipients on the platform-wide or the
         *     organization's opt-out list are skipped (`opted_out_count`; listed after the other recipients as
         *     `rejected` with `recipient_opted_out`); if every recipient is, the blast is refused with
         *     `422 recipient-opted-out`. The price of every message is reserved at once from the prepaid balance; a
         *     blast the balance cannot cover is refused whole (`402`, see Billing). Requires `messages:send`.
         */
        post: operations["createBlast"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/blasts/{blast_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read a blast and its counts per status
         * @description One blast of the organization with the number of its messages in each status (adding up to the
         *     number of recipients). A blast of another organization is reported as `404`. Requires
         *     `messages:read`.
         */
        get: operations["getBlast"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/blasts/{blast_id}/recipients": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List a blast's recipients and their statuses
         * @description The blast's distinct recipients in request order, each with its message's current status (a
         *     recipient whose message is not created yet shows `accepted` and no message). The recipients skipped
         *     because they were on an opt-out list follow the others, as `rejected` with `recipient_opted_out` and no
         *     message. Optional filter by status. Requires `messages:read`.
         */
        get: operations["listBlastRecipients"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/blasts/{blast_id}/reports": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Download a blast's per-recipient report (CSV)
         * @description Every distinct recipient of the blast with its message's current status (the recipients skipped because
         *     they were on an opt-out list last, as `rejected` with `recipient_opted_out`), as a CSV file (UTF-8,
         *     header row, comma-separated, RFC 4180 quoting) with the columns `position`, `to`, `message_id`,
         *     `status`, `status_category`, `status_reason`, `status_updated_at`. The rows are read page by page, so
         *     a status can change while the file is produced. The message text is not included. Cells that a
         *     spreadsheet could read as a formula (starting with `=`, `+`, `-`, `@`, a tab or a carriage return)
         *     are prefixed with `'`, except E.164 phone numbers (`+` and digits only), which cannot carry a
         *     formula. Requires `messages:read`.
         */
        get: operations["getBlastReport"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/message-estimates": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Estimate encoding and segments
         * @description Returns the encoding and segment count the platform would calculate for a message text, using
         *     the platform's one shared segmentation function, and the estimated cost of sending it to one recipient at
         *     the organization's current rate, with the available balance (`cost`). Nothing is stored, reserved or
         *     sent; the price is fixed when the message is accepted. Requires `messages:send`.
         */
        post: operations["estimateMessage"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/messages": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List messages
         * @description The organization's messages, newest first. Requires `messages:read`.
         */
        get: operations["listMessages"];
        put?: never;
        /**
         * Submit one SMS
         * @description Accepts one SMS to one recipient (D-089: one recipient per portal send) through the same
         *     messaging engine as `POST /v1/messages`, with the same idempotency rules (ADR-0018): the portal
         *     generates one `Idempotency-Key` per intended send and reuses it on retries, so a repeated click
         *     or a network retry cannot create a second message. Requires `messages:send`. Counts against the
         *     organization's submit request-rate limit and usage quotas (see Messages), and reserves the message's
         *     price from the prepaid balance (`402`, see Billing).
         */
        post: operations["createMessage"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/messages/{message_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read a message and its status history
         * @description One message of the organization with its customer-visible status history. A message of another
         *     organization is reported as `404`, exactly like a message that does not exist. Requires
         *     `messages:read`.
         */
        get: operations["getMessage"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/opt-outs": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List the organization's opt-out list
         * @description The numbers on the organization's own opt-out list, most recently added first, with cursor pagination
         *     and an optional exact-number filter. The platform-wide list is never listed. Requires `messages:read`.
         */
        get: operations["listOptOuts"];
        put?: never;
        /**
         * Add numbers to the organization's opt-out list
         * @description Adds up to 10,000 numbers (typed, pasted or from a file), normalized as for blasts. Every entry must be
         *     a Philippine mobile number or the whole request is refused (`400`, the first 100 invalid entries in
         *     `errors` as `/phone_numbers/<index>`). Numbers already on the list are unchanged. From then on, no
         *     message of the organization is sent to them: new messages are refused, blasts skip them, and accepted
         *     messages not yet handed to the provider end in `rejected` with `recipient_opted_out`. Recorded in the
         *     audit log. Requires `messages:send` (owners and senders).
         */
        post: operations["addOptOuts"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/opt-outs/{opt_out_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Remove a number from the organization's opt-out list
         * @description Removes one number from the organization's list (owner decision G11-4: owners only), for example one
         *     added by mistake. Messages to the number are sent again from then on, unless it is on the platform-wide
         *     list. Recorded in the audit log with who removed it. An entry of another organization is reported as
         *     `404`, exactly like one that does not exist. Requires `opt_outs:remove`.
         */
        delete: operations["removeOptOut"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/sender-id-requests": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List the organization's sender ID requests
         * @description The organization's requests, newest first, with cursor pagination: pending, approved, rejected (with the
         *     operator's reason for the customer) or withdrawn. Requires `sender_ids:read` (every role).
         */
        get: operations["listSenderIdRequests"];
        put?: never;
        /**
         * Request a sender ID
         * @description Asks the platform to approve a sender ID for the organization: 1 to 11 characters without control
         *     characters, a purpose of 10 to 500 characters and an optional reference of up to 64. No documents are
         *     uploaded. A platform operator approves or rejects it; nothing can be sent with it until then. Refused with
         *     `409` when the organization already holds the sender ID (`sender-id-already-held`), already has a pending
         *     request for it (`sender-id-request-pending`) or has 10 pending requests (`sender-id-request-limit`).
         *     Sender IDs are compared without surrounding spaces and without regard to case (`Brand` and `BRAND` are
         *     the same sender ID). Recorded in the audit log. Requires `sender_ids:request` (owners only).
         */
        post: operations["createSenderIdRequest"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/sender-id-requests/{request_id}/withdrawals": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Withdraw a pending sender ID request
         * @description Withdraws a pending request of the organization; it is no longer reviewed. A request that is no longer
         *     pending is refused with `409` (`request-not-pending`). Recorded in the audit log. Requires
         *     `sender_ids:request` (owners only).
         */
        post: operations["withdrawSenderIdRequest"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/sender-id-statuses": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List the organization's sender IDs and their status
         * @description Every sender ID of the organization, in order, with its status (`approved`, `suspended` or `revoked`),
         *     whether new messages can use it now (`dispatchable`) and, when a platform operator gave one, the reason
         *     for the customer of its latest status change. Only dispatchable sender IDs are offered when composing.
         *     Requires `sender_ids:read` (every role).
         */
        get: operations["listSenderIdStatuses"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/sender-ids": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List the sender IDs new messages can use
         * @description The organization's sender IDs that new messages can use now (approved and within their authorization), in
         *     order: the compose and blast forms offer only these. Suspended and revoked sender IDs are listed by
         *     `GET /portal/v1/sender-id-statuses`. Requires `messages:read`.
         */
        get: operations["listSenderIds"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/session": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read the current session
         * @description Returns the signed-in user, the organization, the user's permissions and the CSRF token.
         *     `401` means there is no valid session (never signed in, expired, signed out or revoked).
         */
        get: operations["getSession"];
        put?: never;
        /**
         * Sign in
         * @description Verifies an email address and password and starts a session (sets the session cookie). Unknown
         *     addresses, wrong passwords and temporarily locked accounts all receive the same `401`
         *     (`invalid-credentials`). A correct password for an organization that is not active receives
         *     `403` (`account-not-active`) and no session. Too many requests or failed attempts from the
         *     caller's source receive `429` (`too-many-sign-in-attempts`) with `Retry-After`; nothing is
         *     checked. `503` (`service-busy`) means the password could not be checked now; retry after
         *     `Retry-After`.
         */
        post: operations["signIn"];
        /**
         * Sign out
         * @description Revokes the current session on the server and clears the session cookie.
         */
        delete: operations["signOut"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/usage": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read the organization's usage
         * @description Accepted messages and accepted SMS segments of the organization for today, this month, the last
         *     31 days and the last 12 months (`Asia/Manila` calendar days and months, oldest first, the current
         *     one last; a period without accepted messages has zero totals), and the organization's configured
         *     quotas with the usage counted against each in its current period. Only the caller's organization
         *     is ever returned. Usage counts messages at acceptance: a message that later fails is still
         *     counted, and nothing here is a delivery statistic or a charge. Requires `usage:read` (all roles).
         */
        get: operations["getUsage"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/webhook-endpoints": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List callback endpoints
         * @description The organization's status callback endpoints, oldest first (at most 5). A signing secret is never
         *     returned here. `callbacks_available` is `false` when the platform cannot create endpoints or deliver
         *     callbacks yet (its encryption key is not configured). Requires `webhooks:manage`.
         */
        get: operations["listWebhookEndpoints"];
        put?: never;
        /**
         * Add a callback endpoint
         * @description Adds an endpoint that will receive a signed `POST` for every change of a message's customer-visible
         *     status (and test events), for every message of the organization (decision log §30, G12-1 to G12-5).
         *     The URL must use `https` and its host must be public: private, loopback, link-local and similar
         *     addresses are refused (`400`), and are refused again at every connection. The owner must re-enter their
         *     current password, as for API keys (`403 reauthentication-failed` otherwise). At most 5 endpoints
         *     (`409 endpoint-limit-reached`). The response contains the signing secret (`secret`) **once**.
         *     `503 webhooks-unavailable`: callbacks are not configured on the platform. Recorded in the audit log
         *     with the URL's host only. Requires `webhooks:manage`.
         */
        post: operations["createWebhookEndpoint"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/webhook-endpoints/{webhook_endpoint_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Delete a callback endpoint
         * @description Deletes the endpoint, its pending deliveries and its delivery log. An endpoint of another organization
         *     is reported as `404`. Recorded in the audit log. Requires `webhooks:manage`.
         */
        delete: operations["deleteWebhookEndpoint"];
        options?: never;
        head?: never;
        /**
         * Enable, disable or describe a callback endpoint
         * @description Changes `enabled` and/or `description` (`null` or an empty string removes it). Disabling an endpoint
         *     stops its callbacks: its pending deliveries end as `failed` (`endpoint_disabled`) and new events are no
         *     longer sent to it. Recorded in the audit log when something changed. Requires `webhooks:manage`.
         */
        patch: operations["updateWebhookEndpoint"];
        trace?: never;
    };
    "/portal/v1/webhook-endpoints/{webhook_endpoint_id}/deliveries": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read a callback endpoint's delivery log
         * @description The endpoint's deliveries, most recent first, with cursor pagination: which event, its state
         *     (`pending`, `delivered`, `failed`), the number of attempts, the last response status or failure, and
         *     when the next attempt is due. A failed delivery is not resent; the message's status can always be read
         *     with the messages endpoints. Requires `webhooks:manage`.
         */
        get: operations["listWebhookDeliveries"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/webhook-endpoints/{webhook_endpoint_id}/secret-rotations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Replace a callback endpoint's signing secret
         * @description Generates a new signing secret and returns it **once**. The old secret stops working immediately: callbacks
         *     sent from then on (retries included) are signed with the new one. The owner must re-enter their current
         *     password. Recorded in the audit log. Requires `webhooks:manage`.
         */
        post: operations["rotateWebhookEndpointSecret"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/portal/v1/webhook-endpoints/{webhook_endpoint_id}/test-events": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Send a test event
         * @description Queues a `webhook.test` event for this endpoint; it is delivered within seconds like any other event and
         *     appears in the delivery log. The endpoint must be enabled (`409 endpoint-disabled`). Not recorded in the
         *     audit log. Requires `webhooks:manage`.
         */
        post: operations["sendWebhookTestEvent"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        /** @description An API key's metadata. Never contains the key's secret or its stored hash. */
        ApiKey: {
            /** Format: date-time */
            created_at: string;
            id: components["schemas"]["ApiKeyId"];
            /**
             * @description When the key last authenticated a public API request it was authorized for, recorded at most
             *     once a minute (so up to a minute older than its most recent request); `null` if never used.
             */
            last_used_at: string | null;
            /**
             * @description The name given at creation, to recognize the key.
             * @example Order notifications
             */
            name: string;
            /**
             * @description The key's visible, non-secret beginning (everything before the secret), to match a key in
             *     an application's configuration.
             */
            prefix: string;
            revoked_at: string | null;
            scopes: components["schemas"]["ApiKeyScope"][];
            /** @enum {string} */
            status: "active" | "revoked";
        };
        ApiKeyCreated: {
            api_key: components["schemas"]["ApiKey"];
            /**
             * @description The full API key, for the `Authorization: Bearer` header of the public API. Returned only
             *     in this response; it cannot be retrieved later.
             */
            key: string;
        };
        ApiKeyCreateRequest: {
            /**
             * Format: password
             * @description The signed-in owner's current password, to confirm the action (re-authentication). Never
             *     stored or logged.
             */
            current_password: string;
            /**
             * @description A name to recognize the key (leading and trailing spaces are removed; no control characters).
             * @example Order notifications
             */
            name: string;
            scopes: components["schemas"]["ApiKeyScope"][];
        };
        /**
         * @description Opaque API key identifier (the key ID part of the key).
         * @example 06h1wh346hsf13tppjr44p43pw
         */
        ApiKeyId: string;
        ApiKeyList: {
            data: components["schemas"]["ApiKey"][];
        };
        /**
         * @description A public API permission granted by the key (D-143).
         * @enum {string}
         */
        ApiKeyScope: "messages:send" | "messages:read";
        /**
         * @description What happened: `portal.sign_in` (a sign-in, successful or not), `portal.sign_out`,
         *     `portal.account_locked` (repeated failed attempts locked the account), `api_key.create`,
         *     `api_key.revoke`, `api_key.list` (recorded only when refused), `audit_log.list` (recorded only
         *     when refused), and, performed by the platform's administration tool, `portal_user.create`,
         *     `portal_user.unlock` (the account lockout was cleared), `portal_user.sessions_revoke` (the
         *     user's sessions were ended), `sender_id.approve` (a sender ID was approved for the
         *     organization; `details.sender_id` names it), `rate_limit.update` and `rate_limit.reset` (the
         *     organization's or an API key's request-rate policy was set, or returned to the default; the
         *     target is the API key for a key's policy) and `quota.update` (the organization's usage quotas
         *     changed); `opt_out.add` (a portal user or an API key added numbers to the opt-out list;
         *     `details.opt_out_count` says how many) and `opt_out.remove` (an owner removed a number);
         *     `webhook_endpoint.create`, `webhook_endpoint.update`, `webhook_endpoint.delete` and
         *     `webhook_endpoint.rotate_secret` (an owner changed a status callback endpoint; the target is the
         *     endpoint and `details.webhook_host` its host); and, performed by the platform's administration
         *     tool, `billing.rate_set` (a new rate; `details.billing_rate` and `details.previous_billing_rate`),
         *     `billing.top_up` (`details.billing_amount` and `details.billing_reference`) and `billing.adjust`
         *     (`details.billing_amount`, which may be negative, and `details.billing_reason`); and, performed by
         *     a platform administrator (actor `platform_operator`), `tenant.create`, `tenant.activate`,
         *     `tenant.suspend` and `tenant.reactivate` (the organization was created, activated, suspended or
         *     reactivated; no details, and the administrator's reason is not shown). A platform
         *     administrator can also change the request-rate policies and quotas (`rate_limit.*`,
         *     `quota.update`, actor `platform_operator`). Sender IDs (Phase 4 Group 8, pull request 8.5a; every
         *     event names its sender ID in `details.sender_id`): `sender_id.request` and
         *     `sender_id.request_withdraw` (an owner requested a sender ID or withdrew a request; the target is the
         *     request), and, performed by a platform administrator (actor `platform_operator`), `sender_id.approve`,
         *     `sender_id.reject`, `sender_id.suspend`, `sender_id.reinstate` and `sender_id.revoke`, with the
         *     administrator's reason for the customer in `details.customer_reason` when one was given (always for a
         *     rejection, a suspension and a revocation); and `sender_id.finalize` (actor `system`: messages of a
         *     revoked sender ID that were not yet sent were rejected; `details.finalized_messages` says how many). The
         *     `smsctl` development tool's approvals are `sender_id.approve` with actor `system` and `details.via`.
         *     Sender ID sharing (pull request 8.5b): `sender_id.share` (actor `platform_operator`: the organization's
         *     sender ID is now used under a documented sharing authorization; `details.customer_reason` is the
         *     authorization's note for customers) and `sender_id.unshare` (the sharing ended and the organization
         *     keeps the sender ID alone). Other organizations are never named. When a sharing authorization expires,
         *     the sender ID is suspended (`sender_id.suspend`, actor `system`) and reinstated after a renewal
         *     (`sender_id.reinstate`, actor `system`).
         * @enum {string}
         */
        AuditAction: "portal.sign_in" | "portal.sign_out" | "portal.account_locked" | "api_key.create" | "api_key.revoke" | "api_key.list" | "audit_log.list" | "portal_user.create" | "portal_user.unlock" | "portal_user.sessions_revoke" | "sender_id.approve" | "rate_limit.update" | "rate_limit.reset" | "quota.update" | "opt_out.add" | "opt_out.remove" | "webhook_endpoint.create" | "webhook_endpoint.update" | "webhook_endpoint.delete" | "webhook_endpoint.rotate_secret" | "billing.rate_set" | "billing.top_up" | "billing.adjust" | "tenant.create" | "tenant.activate" | "tenant.suspend" | "tenant.reactivate" | "sender_id.request" | "sender_id.request_withdraw" | "sender_id.reject" | "sender_id.suspend" | "sender_id.reinstate" | "sender_id.revoke" | "sender_id.finalize" | "sender_id.share" | "sender_id.unshare";
        /** @description Structured, non-secret details. Only the fields that apply are present. */
        AuditDetails: {
            /** @description The name of the API key that was created or revoked. */
            api_key_name?: string;
            api_key_scopes?: components["schemas"]["ApiKeyScope"][];
            billing_amount?: components["schemas"]["MoneyAmount"];
            billing_rate?: components["schemas"]["MoneyAmount"];
            /** @description Why the balance was adjusted (`billing.adjust` only). */
            billing_reason?: string;
            /** @description The top-up's reference (`billing.top_up` only). */
            billing_reference?: string;
            /**
             * @description A platform administrator's reason for the customer (`sender_id.*` decisions). The administrator and
             *     their internal reason are never shown. Render as text.
             */
            customer_reason?: string;
            /**
             * @description Set on a refused request: further refusals of the same user and action within the same
             *     interval of this many seconds are not recorded again.
             */
            dedup_interval_seconds?: number;
            /** @description How many messages not yet sent were rejected (`sender_id.finalize` only). */
            finalized_messages?: number;
            /**
             * Format: date-time
             * @description When the account lock ends.
             */
            locked_until?: string;
            /** @description How many numbers were added or removed (`opt_out.*` only). */
            opt_out_count?: number;
            /** @description The number added or removed, masked (for example `+63917****567`), when it was one number. */
            phone_number_masked?: string;
            previous_billing_rate?: components["schemas"]["MoneyAmount"];
            previous_quota?: components["schemas"]["AuditQuota"];
            previous_rate_limit?: components["schemas"]["AuditRatePolicy"];
            quota?: components["schemas"]["AuditQuota"];
            rate_limit?: components["schemas"]["AuditRatePolicy"];
            /**
             * @description The operation of the changed policy (`rate_limit.*` only).
             * @enum {string}
             */
            rate_limit_operation?: "submit" | "read";
            /**
             * @description Whose request-rate policy changed (`rate_limit.*` only).
             * @enum {string}
             */
            rate_limit_scope?: "organization" | "api_key";
            /**
             * @description Why the action failed, was refused or locked the account: `invalid_password`,
             *     `account_locked`, `organization_not_active`, `insufficient_role` or `too_many_attempts`.
             */
            reason?: string;
            required_permission?: components["schemas"]["Permission"];
            /** @description The role of a refused user, or the role given to a created user. */
            role?: components["schemas"]["Role"];
            /** @description The sender ID of a `sender_id.*` event. */
            sender_id?: string;
            /** @description The administration tool that performed a system action (`smsctl`). */
            via?: string;
            /** @description Whether the endpoint is enabled after the change (`webhook_endpoint.*` except `delete`). */
            webhook_enabled?: boolean;
            /** @description The callback endpoint's host (`webhook_endpoint.*` only); its path and query are never recorded. */
            webhook_host?: string;
        };
        /**
         * @description One security event of the organization. Never contains passwords, session tokens, API keys or
         *     their hashes, authorization headers or message text.
         */
        AuditEvent: {
            action: components["schemas"]["AuditAction"];
            actor: components["schemas"]["AuditParty"];
            details: components["schemas"]["AuditDetails"];
            /** Format: uuid */
            id: string;
            /** Format: date-time */
            occurred_at: string;
            outcome: components["schemas"]["AuditOutcome"];
            /** @description The request identifier (`X-Request-ID`), or `null` for actions outside a request. */
            request_id: string | null;
            /**
             * @description The client IP address: the direct peer, or the address reported by a configured trusted
             *     proxy. `null` for actions outside a request.
             */
            source_ip: string | null;
            target: components["schemas"]["AuditParty"] | null;
            /** @description The client's `User-Agent` (control characters removed, at most 256 characters), or `null`. */
            user_agent: string | null;
        };
        AuditEventList: {
            data: components["schemas"]["AuditEvent"][];
            /** @description Cursor for the next page, or `null` when there are no more items. */
            next_cursor: string | null;
        };
        /**
         * @description `success`; `failure` (the credentials or the confirmed password were not accepted); `denied`
         *     (refused by policy, for example a role without the permission or an organization that is not
         *     active); `enforced` (the platform applied a security control: the outcome of
         *     `portal.account_locked`, and of no other action).
         * @enum {string}
         */
        AuditOutcome: "success" | "failure" | "denied" | "enforced";
        /** @description The actor or target of an event. */
        AuditParty: {
            /** @description The portal user's email address (portal users only), or `null`. */
            email: string | null;
            /** @description The resource identifier (an API key's `id`; a UUID otherwise), or `null`. */
            id: string | null;
            /**
             * @description Actor: `portal_user`, `api_key` (an API key of the organization), `anonymous` (not signed in),
             *     `system` (the platform, or its local administration tool) or `platform_operator` (a platform
             *     administrator; never identified, so `id` and `email` are `null`). Target: `portal_user`,
             *     `portal_session`, `api_key`, `webhook_endpoint` or `sender_id_request`.
             * @enum {string}
             */
            type: "portal_user" | "anonymous" | "system" | "platform_operator" | "portal_session" | "api_key" | "webhook_endpoint" | "sender_id_request";
        };
        /** @description The organization's usage quotas (after or before a `quota.update`); `null` is no quota. */
        AuditQuota: {
            daily_messages: components["schemas"]["QuotaValue"];
            daily_segments: components["schemas"]["QuotaValue"];
            monthly_messages: components["schemas"]["QuotaValue"];
            monthly_segments: components["schemas"]["QuotaValue"];
        };
        /** @description A request-rate policy (after or before a `rate_limit.*` change). */
        AuditRatePolicy: {
            /** @description The bucket's capacity (the requests a full bucket allows at once). */
            capacity: number;
            /** @description True for the platform's default policy, false for a policy set for this organization or key. */
            default: boolean;
            requests_per_second: number;
        };
        BillingEntry: {
            /** @description The entry's amount; only an `adjustment` can be negative. */
            amount: components["schemas"]["MoneyAmount"];
            available_after: components["schemas"]["MoneyAmount"];
            /** @description The blast whose price was reserved at once, or `null`. */
            blast_id: components["schemas"]["BlastId"] | null;
            /** Format: date-time */
            created_at: string;
            /** Format: uuid */
            id: string;
            /** @description The message reserved, charged or released, or `null`. */
            message_id: components["schemas"]["MessageId"] | null;
            /** @description An adjustment's reason, or `null`. */
            reason: string | null;
            /** @description A top-up's reference, or `null`. */
            reference: string | null;
            reserved_after: components["schemas"]["MoneyAmount"];
            type: components["schemas"]["BillingEntryType"];
        };
        BillingEntryList: {
            data: components["schemas"]["BillingEntry"][];
            /** @description Cursor for the next page, or `null` when there are no more items. */
            next_cursor: string | null;
        };
        /**
         * @description `top_up` (credit added; `reference`), `adjustment` (a correction by the platform, positive or negative;
         *     `reason`), `reservation` (a message's or blast's price set aside at acceptance), `charge` (a message paid
         *     for when the provider accepted it) and `release` (a reservation returned because the message ended
         *     before provider acceptance).
         * @enum {string}
         */
        BillingEntryType: "top_up" | "adjustment" | "reservation" | "charge" | "release";
        BillingRate: {
            per_segment: components["schemas"]["MoneyAmount"];
            /**
             * Format: date-time
             * @description When this rate took effect (for messages accepted from then on).
             */
            since: string;
        };
        BillingSummary: {
            available_balance: components["schemas"]["MoneyAmount"];
            /** @enum {string} */
            currency: "PHP";
            /** @description The current rate, or `null` when none is configured (the organization cannot send). */
            rate: components["schemas"]["BillingRate"] | null;
            /** @description Reserved for accepted messages that are not yet charged or released. */
            reserved_balance: components["schemas"]["MoneyAmount"];
        };
        /** @description A blast with its counts per status (one item per status, adding up to `recipient_count`). */
        Blast: components["schemas"]["BlastSummary"] & {
            status_counts: components["schemas"]["BlastStatusCount"][];
        };
        BlastCreateRequest: {
            body: string;
            /**
             * @description 1 to 100,000 entries as entered (for example from an uploaded file). Each is normalized (spaces,
             *     dashes, dots and parentheses removed; `09XXXXXXXXX` and `639XXXXXXXXX` become `+639XXXXXXXXX`)
             *     and must then be a Philippine mobile number in E.164 form.
             */
            recipients: string[];
            sender_id: components["schemas"]["SenderId"];
        };
        /** @description Opaque blast identifier assigned at acceptance. */
        BlastId: string;
        BlastList: {
            data: components["schemas"]["BlastSummary"][];
            next_cursor: string | null;
        };
        BlastPreview: {
            characters: number;
            cost: components["schemas"]["CostEstimate"];
            /** @description Valid entries that repeat an earlier recipient (sent once). */
            duplicate_count: number;
            encoding: components["schemas"]["Encoding"];
            /** @description Invalid entries. A blast with any invalid entry is refused whole. */
            invalid_count: number;
            /** @description The first 100 invalid entries. */
            invalid_recipients: components["schemas"]["InvalidRecipient"][];
            max_characters: number;
            /** @description Distinct valid recipients on an opt-out list now. They would be skipped. */
            opted_out_count: number;
            /** @description Distinct valid recipients not on an opt-out list, so the messages the blast would create. */
            recipient_count: number;
            /** @description Segments of each message (the one shared segmentation function). */
            segment_count: number;
            sender_id_approved: boolean;
            /** @description `recipient_count` × `segment_count`: the segments the blast would add to the usage counters (skipped recipients excluded). */
            total_segments: number;
        };
        BlastRecipient: {
            /** @description The recipient's message, or `null` until it is created. */
            message_id: string | null;
            position: number;
            status: components["schemas"]["MessageStatus"];
            status_category: components["schemas"]["StatusCategory"];
            status_reason: components["schemas"]["StatusReason"] | null;
            /** Format: date-time */
            status_updated_at: string | null;
            to: components["schemas"]["PhoneNumber"];
        };
        BlastRecipientList: {
            data: components["schemas"]["BlastRecipient"][];
            next_cursor: string | null;
        };
        /**
         * @description `processing` while some messages wait to be handed to the provider (or are not created yet); `completed` when none does.
         * @enum {string}
         */
        BlastStatus: "processing" | "completed";
        BlastStatusCount: {
            count: number;
            status: components["schemas"]["MessageStatus"];
        };
        /** @description A blast without its counts per status. The message text is never returned. */
        BlastSummary: {
            /** Format: date-time */
            accepted_at: string;
            /**
             * @description Submitted through the public API or the portal.
             * @enum {string}
             */
            channel: "api" | "portal";
            duplicate_count: number;
            encoding: components["schemas"]["Encoding"];
            id: components["schemas"]["BlastId"];
            messages_created: number;
            /** @description Distinct recipients skipped at acceptance because they were on an opt-out list (no message; not in the counts per status). */
            opted_out_count: number;
            recipient_count: number;
            segment_count: number;
            sender_id: components["schemas"]["SenderId"];
            status: components["schemas"]["BlastStatus"];
        };
        /**
         * @description What sending would cost now, computed by the server with the current rate and the shared segmentation
         *     function. Nothing is reserved: the price is fixed at acceptance, and the balance can change meanwhile.
         */
        CostEstimate: {
            available_balance: components["schemas"]["MoneyAmount"];
            /** @enum {string} */
            currency: "PHP";
            /** @description Rate × segments (× recipients for a blast), or `null` without a rate. */
            estimated_cost: components["schemas"]["MoneyAmount"] | null;
            /** @description False when the organization has no rate; sending would be refused (`402 rate-not-configured`). */
            rate_configured: boolean;
            /** @description The current rate per segment, or `null` without a rate. */
            rate_per_segment: components["schemas"]["MoneyAmount"] | null;
            /** @description True when a rate is configured and the available balance covers the estimated cost now. */
            sufficient: boolean;
        };
        /**
         * @description Encoding chosen by the platform from the message text.
         * @enum {string}
         */
        Encoding: "gsm7" | "ucs2";
        FieldError: {
            /** @description Machine-readable error code. */
            code: string;
            /** @description Human-readable explanation. */
            detail: string;
            /** @description Name of the invalid query, path or header parameter. */
            parameter?: string;
            /** @description JSON Pointer to the invalid body field, for example `/to`. */
            pointer?: string;
        };
        InvalidRecipient: {
            /** @enum {string} */
            code: "invalid_phone_number" | "destination_not_supported";
            /** @description Position of the entry in `recipients`, from 0. */
            index: number;
            /** @description The entry as sent. */
            value: string;
        };
        /** @description A message of the organization. The message text is never returned (data minimization). */
        Message: {
            /** Format: date-time */
            accepted_at: string;
            encoding: components["schemas"]["Encoding"];
            id: components["schemas"]["MessageId"];
            segment_count: number;
            sender_id: components["schemas"]["SenderId"];
            status: components["schemas"]["MessageStatus"];
            status_category: components["schemas"]["StatusCategory"];
            status_reason: components["schemas"]["StatusReason"] | null;
            /** Format: date-time */
            status_updated_at: string;
            to: components["schemas"]["PhoneNumber"];
        };
        MessageCreateRequest: {
            /** @description The message text (1 to 1,600 characters). */
            body: string;
            sender_id: components["schemas"]["SenderId"];
            to: components["schemas"]["PhoneNumber"];
        };
        /** @description A message with its customer-visible status history. */
        MessageDetail: components["schemas"]["Message"] & {
            status_history: components["schemas"]["StatusChange"][];
        };
        MessageEstimate: {
            /** @description Number of characters (Unicode code points) in the text. */
            characters: number;
            cost: components["schemas"]["CostEstimate"];
            encoding: components["schemas"]["Encoding"];
            /**
             * @description The maximum message length in characters (D-144).
             * @example 1600
             */
            max_characters: number;
            /** @description Segments the platform calculates for this text (0 for an empty text). */
            segment_count: number;
        };
        MessageEstimateRequest: {
            /** @description The message text to estimate (may be empty). */
            body: string;
        };
        /**
         * @description Opaque message identifier.
         * @example msg_01jd8x7k3p2m9q4r5s6t7v8w9y
         */
        MessageId: string;
        MessageList: {
            data: components["schemas"]["Message"][];
            /** @description Cursor for the next page, or `null` when there are no more items. */
            next_cursor: string | null;
        };
        /**
         * @description Customer-visible status; the same values and meanings as the public API `MessageStatus`.
         * @enum {string}
         */
        MessageStatus: "accepted" | "provider_accepted" | "submission_uncertain" | "delivered" | "undelivered" | "unknown" | "rejected" | "failed";
        /**
         * @description An amount of Philippine pesos (PHP) with exactly 4 decimals, as a string (ADR-0019 option B): never a JSON
         *     number. Display it as received; do not calculate with it.
         * @example 12.3550
         * @example 0.3500
         * @example -5.0000
         */
        MoneyAmount: string;
        OptOut: {
            /** @description The portal user's email address, or the API key's `id`. */
            added_by: string;
            /** @enum {string} */
            added_via: "portal" | "api";
            /** Format: date-time */
            created_at: string;
            id: string;
            phone_number: components["schemas"]["PhoneNumber"];
        };
        OptOutAddRequest: {
            /** @description 1 to 10,000 entries as entered, normalized as for blasts. Repeated numbers are added once. */
            phone_numbers: string[];
        };
        OptOutAddResult: {
            added_count: number;
            already_listed_count: number;
            duplicate_count: number;
        };
        OptOutList: {
            data: components["schemas"]["OptOut"][];
            next_cursor: string | null;
        };
        /**
         * @description A permission of the signed-in user. Operations state the one they require (`x-required-permission`).
         * @enum {string}
         */
        Permission: "messages:read" | "messages:send" | "api_keys:manage" | "audit_log:read" | "usage:read" | "opt_outs:remove" | "webhooks:manage" | "billing:read" | "sender_ids:read" | "sender_ids:request";
        /**
         * @description E.164 phone number. Only Philippine mobile numbers (`+639…`) are served.
         * @example +639000000001
         */
        PhoneNumber: string;
        /** @description RFC 9457 problem details; `detail` never contains internal error text. */
        Problem: {
            /** @description Human-readable explanation of this occurrence. */
            detail?: string;
            /** @description Field-level validation errors (`validation-error` only). */
            errors?: components["schemas"]["FieldError"][];
            /**
             * @description Machine-readable reason (`quota-exceeded` only; ignore unknown values):
             *
             *     - `quota_exhausted` — the usage already counted in the current period leaves no room for this
             *       message; `Retry-After` gives the seconds until every exceeded quota's period has reset.
             *     - `message_exceeds_quota` — the message alone is larger than a quota (for example more
             *       segments than a daily segment quota), so it can never be accepted under the current quotas;
             *       there is no `Retry-After`.
             *     - `blast_exceeds_quota` — the blast alone is larger than a quota; there is no `Retry-After`.
             */
            reason?: string;
            /** @description The request identifier. */
            request_id?: string;
            /** @description HTTP status code. */
            status: number;
            /** @description Short summary of the problem type. */
            title: string;
            /**
             * Format: uri
             * @description Problem type URI. Compare it, not `title` or `detail`.
             */
            type: string;
        };
        /** @description A quota, or `null` for no quota. */
        QuotaValue: number | null;
        /**
         * @description Client portal role (MVP-03). `owner` and `sender` may read and send messages; `viewer` may only
         *     read (G3-3). Only `owner` manages API keys (MVP-03) and reads the security audit log and the billing
         *     page (`billing:read`). User
         *     management is not part of this version.
         * @enum {string}
         */
        Role: "owner" | "sender" | "viewer";
        /**
         * @description An approved sender ID of the organization.
         * @example EXAMPLE
         */
        SenderId: string;
        SenderIdList: {
            data: components["schemas"]["SenderId"][];
        };
        SenderIdRequest: {
            /** Format: date-time */
            created_at: string;
            /** @description The platform operator's reason for the customer (always given for a rejection). Render as text. */
            customer_reason?: string;
            customer_reference?: string;
            /**
             * Format: date-time
             * @description When it was approved, rejected or withdrawn.
             */
            decided_at?: string;
            /** Format: uuid */
            id: string;
            purpose: string;
            sender_id: string;
            /**
             * @description Later pull requests may add values, so clients must accept unknown ones.
             * @enum {string}
             */
            status: "pending" | "approved" | "rejected" | "withdrawn";
        };
        SenderIdRequestCreate: {
            /** @description An optional reference of the organization's own. */
            customer_reference?: string;
            /** @description What the sender ID will be used for. */
            purpose: string;
            /** @description The sender ID to request, 1 to 11 characters, no control characters (`TODO(telco-confirm)`). */
            sender_id: string;
        };
        SenderIdRequestList: {
            data: components["schemas"]["SenderIdRequest"][];
            /** @description Pass as `cursor` for the next page; absent on the last page. */
            next_cursor?: string;
        };
        SenderIdStatus: {
            /**
             * Format: date-time
             * @description When a shared sender ID's authorization ends, if it has an end. New messages are refused after it.
             */
            authorized_until?: string;
            /** @description The platform operator's reason for the latest status change, when one was given. Render as text. */
            customer_reason?: string;
            /** @description Whether new messages can use it now. */
            dispatchable: boolean;
            /** @description The sender ID exactly as approved (sender IDs approved before the 11-character rule may be longer). */
            sender_id: string;
            /**
             * @description Shared under a sharing authorization (TD-17): another organization may also use this sender ID under a
             *     documented authorization. The other organizations are never named.
             */
            shared: boolean;
            status: components["schemas"]["SenderIdStatusValue"];
            /** Format: date-time */
            status_changed_at: string;
        };
        SenderIdStatusList: {
            data: components["schemas"]["SenderIdStatus"][];
        };
        /**
         * @description `approved`: new messages can use it while it is within its authorization. `suspended`: messages already
         *     accepted wait until it is reinstated (or expire); new messages are refused. `revoked`: final; messages not
         *     yet sent are rejected. Later pull requests may add values, so clients must accept unknown ones.
         * @enum {string}
         */
        SenderIdStatusValue: "approved" | "suspended" | "revoked";
        Session: {
            /** @description Send this value in the `X-CSRF-Token` header of every state-changing request. */
            csrf_token: string;
            /**
             * Format: date-time
             * @description When the session ends at the latest (absolute lifetime).
             */
            expires_at: string;
            /**
             * Format: date-time
             * @description When the session ends if no further request is made.
             */
            idle_expires_at: string;
            organization: {
                /** @description The organization's display name. */
                name: string;
            };
            permissions: components["schemas"]["Permission"][];
            user: {
                email: string;
                role: components["schemas"]["Role"];
            };
        };
        SignInRequest: {
            /**
             * @description The user's email address (case-insensitive).
             * @example owner@example.invalid
             */
            email: string;
            /** @description The user's password. */
            password: string;
        };
        /**
         * @description Coarse grouping of `status`; the same values and meanings as the public API.
         * @enum {string}
         */
        StatusCategory: "in_progress" | "uncertain" | "final";
        /** @description One change of the customer-visible status, oldest first. */
        StatusChange: {
            /** Format: date-time */
            occurred_at: string;
            status: components["schemas"]["MessageStatus"];
            status_category: components["schemas"]["StatusCategory"];
            status_reason: components["schemas"]["StatusReason"] | null;
        };
        StatusReason: {
            /** @description Machine-readable reason (public API reason codes). */
            code: string;
            /** @description Human-readable explanation in English. */
            description: string;
        };
        /** @description Accepted messages and segments of one Asia/Manila calendar day or month. */
        UsagePeriod: {
            /** Format: int64 */
            accepted_messages: number;
            /** Format: int64 */
            accepted_segments: number;
            /**
             * Format: date
             * @description The day, or the first day of the month (Asia/Manila calendar).
             */
            period_start: string;
        };
        /** @description One configured quota and the usage counted against it in its current period. */
        UsageQuota: {
            /** Format: int64 */
            limit: number;
            /** @enum {string} */
            metric: "messages" | "segments";
            /** @enum {string} */
            period: "day" | "month";
            /**
             * Format: int64
             * @description Accepted in the current period; can exceed `limit` if the quota was lowered during the period.
             */
            used: number;
        };
        UsageSummary: {
            /** @description The last 31 days, oldest first. */
            days: components["schemas"]["UsagePeriod"][];
            /** @description The last 12 months, oldest first. */
            months: components["schemas"]["UsagePeriod"][];
            /** @description The configured quotas; empty when the organization has none (the default). */
            quotas: components["schemas"]["UsageQuota"][];
            this_month: components["schemas"]["UsagePeriod"];
            /**
             * @description The time zone of the calendar days and months (`Asia/Manila`).
             * @enum {string}
             */
            time_zone: "Asia/Manila";
            today: components["schemas"]["UsagePeriod"];
        };
        WebhookDelivery: {
            attempt_count: number;
            completed_at: string | null;
            /** Format: date-time */
            created_at: string;
            /** @description The event's ID, sent as `webhook-id`. */
            event_id: string;
            /** @enum {string} */
            event_type: "message.status_changed" | "webhook.test";
            id: string;
            last_attempt_at: string | null;
            /**
             * @description Why the last attempt failed: `timeout`, `connection_error`, `tls_error`, `blocked_destination` (the
             *     host resolved to a private or otherwise refused address), `redirect` (redirects are not followed),
             *     `http_status` (a non-`2xx` response), `endpoint_disabled` or `internal_error`; `null` after a success
             *     or before the first attempt.
             */
            last_error: string | null;
            /** @description The HTTP status of the last response, or `null` when none arrived. */
            last_response_status: number | null;
            /** @description The message whose status changed, or `null` for a test event. */
            message_id: components["schemas"]["MessageId"] | null;
            /** @description When the next attempt is due (`pending` only), or `null`. */
            next_attempt_at: string | null;
            state: components["schemas"]["WebhookDeliveryState"];
            /** @description The status the event announced, or `null` for a test event. */
            status: components["schemas"]["MessageStatus"] | null;
        };
        WebhookDeliveryList: {
            data: components["schemas"]["WebhookDelivery"][];
            next_cursor: string | null;
        };
        /**
         * @description `pending` (waiting for its first attempt or a retry), `delivered` (a `2xx` response) or `failed` (retries
         *     ended 24 hours after the event, or the endpoint was disabled).
         * @enum {string}
         */
        WebhookDeliveryState: "pending" | "delivered" | "failed";
        WebhookEndpoint: {
            /** Format: date-time */
            created_at: string;
            description: string | null;
            enabled: boolean;
            id: components["schemas"]["WebhookEndpointId"];
            /** @description When the signing secret was last replaced, or `null`. */
            secret_rotated_at: string | null;
            /** Format: date-time */
            updated_at: string;
            /** @description The URL callbacks are posted to. */
            url: string;
        };
        WebhookEndpointCreateRequest: {
            /**
             * Format: password
             * @description The signed-in owner's current password (re-authentication). Never stored or logged.
             */
            current_password: string;
            /** @description A note to recognize the endpoint (leading and trailing spaces are removed; no control characters). */
            description?: string | null;
            /**
             * @description An `https` URL whose host is a public address; no user name, password or fragment.
             * @example https://hooks.example.com/sms-status
             */
            url: string;
        };
        /**
         * @description Opaque endpoint identifier.
         * @example whep_068FQ0JZ8X1Q2T7N5M4K3J2H1G
         */
        WebhookEndpointId: string;
        WebhookEndpointList: {
            /** @description `false` when the platform cannot create endpoints or deliver callbacks yet. */
            callbacks_available: boolean;
            data: components["schemas"]["WebhookEndpoint"][];
        };
        WebhookEndpointUpdateRequest: {
            /** @description The new description; `null` or `""` removes it. */
            description?: string | null;
            enabled?: boolean;
        };
        WebhookEndpointWithSecret: {
            /**
             * @description The signing secret (`whsec_` followed by Base64). Callbacks carry `webhook-signature`: `v1,` and the
             *     Base64 HMAC-SHA256 of `{webhook-id}.{webhook-timestamp}.{body}` under the Base64-decoded part of this
             *     secret (the Standard Webhooks convention). Returned only in this response.
             */
            secret: string;
            webhook_endpoint: components["schemas"]["WebhookEndpoint"];
        };
        WebhookSecretRotateRequest: {
            /**
             * Format: password
             * @description The signed-in owner's current password (re-authentication). Never stored or logged.
             */
            current_password: string;
        };
        WebhookTestEventQueued: {
            /** @description The test event's ID (its `webhook-id`). */
            event_id: string;
        };
    };
    responses: {
        /**
         * @description The request is malformed or invalid (`malformed-request`, `validation-error` with field
         *     `errors`, `idempotency-key-missing`, `idempotency-key-invalid`).
         */
        BadRequest: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/validation-error",
                 *       "title": "The request is invalid",
                 *       "status": 400,
                 *       "detail": "One or more fields are invalid.",
                 *       "request_id": "9b2f4c1e7d3a5b60",
                 *       "errors": [
                 *         {
                 *           "pointer": "/to",
                 *           "code": "invalid_phone_number",
                 *           "detail": "Must be an E.164 phone number, for example +639000000001."
                 *         }
                 *       ]
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description The blast was not accepted, and nothing was stored. Problem types:
         *
         *     - `rate-limited` — the organization's submission rate limit (shared with its API keys) was
         *       exceeded. `Retry-After` (always present).
         *     - `quota-exceeded` — the whole blast does not fit in one of the organization's usage quotas:
         *       `quota_exhausted` (`Retry-After` present) or `blast_exceeds_quota` (the blast alone is larger than
         *       a quota; `Retry-After` is **absent**, because waiting cannot help). A blast is never accepted in
         *       part.
         */
        BlastCreateTooManyRequests: {
            headers: {
                "Retry-After": components["headers"]["RetryAfter"];
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description Refused: the CSRF token is missing or wrong (`csrf-token-invalid`), the user's role lacks the
         *     permission (`forbidden`), the organization is not active (`account-not-active`), or the current
         *     password given to confirm the action is wrong or the account is temporarily locked
         *     (`reauthentication-failed`).
         */
        Forbidden: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/forbidden",
                 *       "title": "Permission denied",
                 *       "status": 403,
                 *       "detail": "Your role does not allow sending messages.",
                 *       "request_id": "9b2f4c1e7d3a5b63"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description A request with the same `Idempotency-Key` and body is still being processed. */
        IdempotencyRequestInProgress: {
            headers: {
                "Retry-After": components["headers"]["RetryAfter"];
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/idempotency-request-in-progress",
                 *       "title": "A request with this Idempotency-Key is in progress",
                 *       "status": 409,
                 *       "detail": "Retry after the indicated delay with the same key and body.",
                 *       "request_id": "9b2f4c1e7d3a5b65"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description Not accepted because of the organization's prepaid credit, and nothing was stored; the `Idempotency-Key`
         *     is not recorded, so the same request can be sent again once the problem is solved. Problem types:
         *     `insufficient-credit` (the price of the message, or of the whole blast, is more than the available
         *     balance) and `rate-not-configured` (the organization has no rate, so it cannot send).
         */
        InsufficientCredit: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description Unexpected server error. The outcome of a submission is unknown; retry with the same `Idempotency-Key`. */
        InternalError: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "about:blank",
                 *       "title": "Internal Server Error",
                 *       "status": 500,
                 *       "detail": "An unexpected error occurred.",
                 *       "request_id": "9b2f4c1e7d3a5b69"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description The email address or password is wrong, or the account is temporarily locked
         *     (`invalid-credentials`). The cause is not distinguished.
         */
        InvalidCredentials: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/invalid-credentials",
                 *       "title": "Sign-in failed",
                 *       "status": 401,
                 *       "detail": "The email address or password is incorrect, or the account is temporarily locked.",
                 *       "request_id": "9b2f4c1e7d3a5b61"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description The message was not accepted, and nothing was stored. Problem types:
         *
         *     - `rate-limited` — the organization's submission rate limit (shared with its API keys) was
         *       exceeded. `Retry-After` (always present) is the whole seconds until it would accept the request.
         *     - `quota-exceeded` — accepting the message would exceed one of the organization's usage quotas.
         *       The `reason` member says why: `quota_exhausted` (the usage already counted leaves no room;
         *       `Retry-After` is the whole seconds until every exceeded quota's period has reset) or
         *       `message_exceeds_quota` (the message alone is larger than a quota; `Retry-After` is **absent**,
         *       because waiting cannot help).
         *
         *     The `Idempotency-Key` is not recorded: a later retry with the same key and body is processed anew.
         */
        MessageCreateTooManyRequests: {
            headers: {
                "Retry-After": components["headers"]["RetryAfter"];
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description No such message or API key in this organization. */
        NotFound: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "about:blank",
                 *       "title": "Not Found",
                 *       "status": 404,
                 *       "detail": "The requested resource does not exist.",
                 *       "request_id": "9b2f4c1e7d3a5b64"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description The request body is too large (`payload-too-large`). */
        PayloadTooLarge: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/payload-too-large",
                 *       "title": "Request body too large",
                 *       "status": 413,
                 *       "detail": "The request body exceeds the allowed size.",
                 *       "request_id": "9b2f4c1e7d3a5b66"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description `sender-id-already-held`: the organization already holds this sender ID (approved or suspended).
         *     `sender-id-request-pending`: a request for it is already pending. `sender-id-request-limit`: the
         *     organization has 10 pending requests. `request-not-pending`: the request was already decided or
         *     withdrawn.
         */
        SenderIdRequestConflict: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/sender-id-request-pending",
                 *       "title": "Request already pending",
                 *       "status": 409,
                 *       "detail": "A request for this sender ID is already pending.",
                 *       "request_id": "9b2f4c1e7d3a5b70"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description The server's password-checking capacity is exhausted (`service-busy`). The password was not
         *     checked, nothing was changed and no failed attempt was counted. Retry after the indicated delay.
         */
        ServiceBusy: {
            headers: {
                "Retry-After": components["headers"]["RetryAfter"];
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/service-busy",
                 *       "title": "Service busy",
                 *       "status": 503,
                 *       "detail": "The service is busy. Try again in a moment.",
                 *       "request_id": "9b2f4c1e7d3a5b6b"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description The organization's rate-limit or usage state is under heavy concurrent use (`service-unavailable`).
         *     Nothing was stored. Retry after `Retry-After` seconds with the same `Idempotency-Key` and body.
         */
        ServiceUnavailable: {
            headers: {
                "Retry-After": components["headers"]["RetryAfter"];
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/service-unavailable",
                 *       "title": "Service unavailable",
                 *       "status": 503,
                 *       "detail": "The service is temporarily unavailable. Retry after the indicated delay.",
                 *       "request_id": "9b2f4c1e7d3a5b6e"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description Too many sign-in requests, or too many failed sign-in attempts, from the caller's source
         *     (`too-many-sign-in-attempts`). No credential was checked and no account was affected. Retry
         *     after the indicated delay.
         */
        TooManySignInAttempts: {
            headers: {
                "Retry-After": components["headers"]["RetryAfter"];
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/too-many-sign-in-attempts",
                 *       "title": "Too many sign-in attempts",
                 *       "status": 429,
                 *       "detail": "Too many sign-in attempts from your network. Wait before trying again.",
                 *       "request_id": "9b2f4c1e7d3a5b6a"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description No valid session (`unauthenticated`): never signed in, expired, signed out or revoked. */
        Unauthenticated: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/unauthenticated",
                 *       "title": "Authentication required",
                 *       "status": 401,
                 *       "detail": "Sign in to continue.",
                 *       "request_id": "9b2f4c1e7d3a5b62"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description Valid but not acceptable: `sender-id-not-approved`, `destination-not-supported`,
         *     `message-too-long`, `idempotency-key-reused`, or `recipient-opted-out` (the recipient is on the
         *     platform-wide or the organization's opt-out list; for a blast, every recipient is). Nothing was sent.
         */
        UnprocessableMessage: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/sender-id-not-approved",
                 *       "title": "Sender ID not approved",
                 *       "status": 422,
                 *       "detail": "The sender_id is not an approved sender ID for this account.",
                 *       "request_id": "9b2f4c1e7d3a5b68"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description The request body is not `application/json` (`unsupported-media-type`). */
        UnsupportedMediaType: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/unsupported-media-type",
                 *       "title": "Unsupported media type",
                 *       "status": 415,
                 *       "detail": "Send the request body as application/json.",
                 *       "request_id": "9b2f4c1e7d3a5b67"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description `endpoint-limit-reached`: the organization already has 5 endpoints. `endpoint-disabled`: a test event
         *     needs an enabled endpoint.
         */
        WebhookConflict: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/endpoint-limit-reached",
                 *       "title": "Endpoint limit reached",
                 *       "status": 409,
                 *       "detail": "The organization already has 5 callback endpoints. Delete one first.",
                 *       "request_id": "9b2f4c1e7d3a5b70"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description Status callbacks are not configured on the platform (`webhooks-unavailable`): endpoints cannot be
         *     added, secrets rotated or test events sent. Nothing was changed.
         */
        WebhooksUnavailable: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "type": "https://api.example.invalid/problems/webhooks-unavailable",
                 *       "title": "Status callbacks unavailable",
                 *       "status": 503,
                 *       "detail": "Status callbacks are not available yet.",
                 *       "request_id": "9b2f4c1e7d3a5b71"
                 *     }
                 */
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
    };
    parameters: {
        /** @description The blast `id` returned at acceptance. */
        BlastIdPath: components["schemas"]["BlastId"];
        /**
         * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
         *     (`csrf-token-invalid`) and nothing is processed.
         */
        CsrfToken: string;
        /** @description Opaque cursor from a previous page's `next_cursor`, used with the same filters. */
        Cursor: string;
        /**
         * @description A unique value per intended send (the portal uses a random UUID), reused unchanged on retries.
         *     Same rules as the public API (ADR-0018): scope is the organization + this operation; a different
         *     body with the same key receives `422` (`idempotency-key-reused`); an identical body is replayed
         *     with `Idempotent-Replayed: true`; keys are kept for seven days.
         * @example 0c9d4bf1-3b52-4f6e-9a57-3f0b6f2f9b1e
         */
        IdempotencyKey: string;
        /** @description Maximum number of items to return. */
        Limit: number;
        /** @description Optional correlation identifier, handled exactly as in the public API. */
        RequestId: string;
        /** @description The sender ID request's `id`. */
        SenderIdRequestIdPath: string;
        /** @description The endpoint's `id`. */
        WebhookEndpointIdPath: components["schemas"]["WebhookEndpointId"];
    };
    requestBodies: never;
    headers: {
        /** @description `true` when this response replays an earlier response for the same `Idempotency-Key`. */
        IdempotentReplayed: "true";
        /** @description Seconds to wait before retrying. */
        RetryAfter: number;
        /** @description Request identifier for support and troubleshooting. */
        XRequestID: string;
    };
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    listApiKeys: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The organization's API keys. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ApiKeyList"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    createApiKey: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ApiKeyCreateRequest"];
            };
        };
        responses: {
            /** @description Created. `key` is shown only in this response. */
            201: {
                headers: {
                    /** @description `no-store`: the response contains a secret and must not be cached. */
                    "Cache-Control"?: "no-store";
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ApiKeyCreated"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            413: components["responses"]["PayloadTooLarge"];
            415: components["responses"]["UnsupportedMediaType"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    revokeApiKey: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The API key's `id`. */
                api_key_id: components["schemas"]["ApiKeyId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The revoked key. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ApiKey"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    listAuditEvents: {
        parameters: {
            query?: {
                /** @description Only events with this action. */
                action?: components["schemas"]["AuditAction"];
                /** @description Opaque cursor from a previous page's `next_cursor`, used with the same filters. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Maximum number of items to return. */
                limit?: components["parameters"]["Limit"];
                /** @description Only events before this time (RFC 3339); must be later than `occurred_from`. */
                occurred_before?: string;
                /** @description Only events at or after this time (RFC 3339). */
                occurred_from?: string;
                /** @description Only events with this outcome. */
                outcome?: components["schemas"]["AuditOutcome"];
            };
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page of audit events. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuditEventList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    getBilling: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The organization's balance and rate. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BillingSummary"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    listBillingEntries: {
        parameters: {
            query?: {
                /** @description Opaque cursor from a previous page's `next_cursor`, used with the same filters. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Maximum number of items to return. */
                limit?: components["parameters"]["Limit"];
            };
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of ledger entries. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BillingEntryList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    previewBlast: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BlastCreateRequest"];
            };
        };
        responses: {
            /** @description The review of the blast. Nothing was stored. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BlastPreview"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            413: components["responses"]["PayloadTooLarge"];
            415: components["responses"]["UnsupportedMediaType"];
            422: components["responses"]["UnprocessableMessage"];
            500: components["responses"]["InternalError"];
        };
    };
    listBlasts: {
        parameters: {
            query?: {
                /** @description Opaque cursor from a previous page's `next_cursor`, used with the same filters. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Maximum number of items to return. */
                limit?: components["parameters"]["Limit"];
            };
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page of blasts. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BlastList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    createBlast: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description A unique value per intended send (the portal uses a random UUID), reused unchanged on retries.
                 *     Same rules as the public API (ADR-0018): scope is the organization + this operation; a different
                 *     body with the same key receives `422` (`idempotency-key-reused`); an identical body is replayed
                 *     with `Idempotent-Replayed: true`; keys are kept for seven days.
                 * @example 0c9d4bf1-3b52-4f6e-9a57-3f0b6f2f9b1e
                 */
                "Idempotency-Key": components["parameters"]["IdempotencyKey"];
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BlastCreateRequest"];
            };
        };
        responses: {
            /** @description Accepted (or replayed for the same key and body), as it was at acceptance. Not a delivery report. */
            202: {
                headers: {
                    "Idempotent-Replayed": components["headers"]["IdempotentReplayed"];
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Blast"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            402: components["responses"]["InsufficientCredit"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["IdempotencyRequestInProgress"];
            413: components["responses"]["PayloadTooLarge"];
            415: components["responses"]["UnsupportedMediaType"];
            422: components["responses"]["UnprocessableMessage"];
            429: components["responses"]["BlastCreateTooManyRequests"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceUnavailable"];
        };
    };
    getBlast: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The blast `id` returned at acceptance. */
                blast_id: components["parameters"]["BlastIdPath"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The blast. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Blast"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    listBlastRecipients: {
        parameters: {
            query?: {
                /** @description Opaque cursor from a previous page's `next_cursor`, used with the same filters. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Maximum number of items to return. */
                limit?: components["parameters"]["Limit"];
                /** @description Return only recipients whose message is currently in this status. */
                status?: components["schemas"]["MessageStatus"];
            };
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The blast `id` returned at acceptance. */
                blast_id: components["parameters"]["BlastIdPath"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page of recipients. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BlastRecipientList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    getBlastReport: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The blast `id` returned at acceptance. */
                blast_id: components["parameters"]["BlastIdPath"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The report. */
            200: {
                headers: {
                    /** @description `attachment; filename="<blast id>.csv"`. */
                    "Content-Disposition"?: string;
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "text/csv": string;
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    estimateMessage: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MessageEstimateRequest"];
            };
        };
        responses: {
            /** @description The estimate. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MessageEstimate"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            413: components["responses"]["PayloadTooLarge"];
            415: components["responses"]["UnsupportedMediaType"];
            500: components["responses"]["InternalError"];
        };
    };
    listMessages: {
        parameters: {
            query?: {
                /** @description Opaque cursor from a previous page's `next_cursor`, used with the same filters. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Maximum number of items to return. */
                limit?: components["parameters"]["Limit"];
                /** @description Only messages with this status. */
                status?: components["schemas"]["MessageStatus"];
            };
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page of messages. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MessageList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    createMessage: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description A unique value per intended send (the portal uses a random UUID), reused unchanged on retries.
                 *     Same rules as the public API (ADR-0018): scope is the organization + this operation; a different
                 *     body with the same key receives `422` (`idempotency-key-reused`); an identical body is replayed
                 *     with `Idempotent-Replayed: true`; keys are kept for seven days.
                 * @example 0c9d4bf1-3b52-4f6e-9a57-3f0b6f2f9b1e
                 */
                "Idempotency-Key": components["parameters"]["IdempotencyKey"];
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MessageCreateRequest"];
            };
        };
        responses: {
            /** @description Accepted (or replayed for the same key and body). Not a delivery report. */
            202: {
                headers: {
                    "Idempotent-Replayed": components["headers"]["IdempotentReplayed"];
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Message"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            402: components["responses"]["InsufficientCredit"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["IdempotencyRequestInProgress"];
            413: components["responses"]["PayloadTooLarge"];
            415: components["responses"]["UnsupportedMediaType"];
            422: components["responses"]["UnprocessableMessage"];
            429: components["responses"]["MessageCreateTooManyRequests"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceUnavailable"];
        };
    };
    getMessage: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The message `id` returned at acceptance. */
                message_id: components["schemas"]["MessageId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The message. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MessageDetail"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    listOptOuts: {
        parameters: {
            query?: {
                /** @description Opaque cursor from a previous page's `next_cursor`, used with the same filters. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Maximum number of items to return. */
                limit?: components["parameters"]["Limit"];
                /** @description Return only this number (E.164, or `09XXXXXXXXX`/`639XXXXXXXXX`, normalized as for blasts). */
                phone_number?: string;
            };
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page of the list. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OptOutList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    addOptOuts: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["OptOutAddRequest"];
            };
        };
        responses: {
            /** @description The numbers are on the list. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OptOutAddResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            413: components["responses"]["PayloadTooLarge"];
            415: components["responses"]["UnsupportedMediaType"];
            500: components["responses"]["InternalError"];
        };
    };
    removeOptOut: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The entry's `id`. */
                opt_out_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Removed. */
            204: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    listSenderIdRequests: {
        parameters: {
            query?: {
                /** @description Opaque cursor from a previous page's `next_cursor`, used with the same filters. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Maximum number of items to return. */
                limit?: components["parameters"]["Limit"];
            };
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page of requests. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdRequestList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    createSenderIdRequest: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SenderIdRequestCreate"];
            };
        };
        responses: {
            /** @description The request is pending review. */
            201: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdRequest"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["SenderIdRequestConflict"];
            415: components["responses"]["UnsupportedMediaType"];
            500: components["responses"]["InternalError"];
        };
    };
    withdrawSenderIdRequest: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The sender ID request's `id`. */
                request_id: components["parameters"]["SenderIdRequestIdPath"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The request is withdrawn. */
            204: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["SenderIdRequestConflict"];
            500: components["responses"]["InternalError"];
        };
    };
    listSenderIdStatuses: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The sender IDs. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdStatusList"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    listSenderIds: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The sender IDs new messages can use. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdList"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    getSession: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The current session. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Session"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    signIn: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SignInRequest"];
            };
        };
        responses: {
            /** @description Signed in. The response sets the session cookie. */
            200: {
                headers: {
                    /** @description The session cookie `__Host-sms_session` (`HttpOnly; Secure; SameSite=Strict; Path=/`). */
                    "Set-Cookie"?: string;
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Session"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["InvalidCredentials"];
            403: components["responses"]["Forbidden"];
            413: components["responses"]["PayloadTooLarge"];
            415: components["responses"]["UnsupportedMediaType"];
            429: components["responses"]["TooManySignInAttempts"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    signOut: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Signed out. The response clears the session cookie. */
            204: {
                headers: {
                    /** @description Expires the session cookie. */
                    "Set-Cookie"?: string;
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    getUsage: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The organization's usage. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UsageSummary"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    listWebhookEndpoints: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The organization's endpoints. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WebhookEndpointList"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    createWebhookEndpoint: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["WebhookEndpointCreateRequest"];
            };
        };
        responses: {
            /** @description Created. `secret` is shown only in this response. */
            201: {
                headers: {
                    /** @description `no-store`: the response contains a secret and must not be cached. */
                    "Cache-Control"?: "no-store";
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WebhookEndpointWithSecret"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["WebhookConflict"];
            413: components["responses"]["PayloadTooLarge"];
            415: components["responses"]["UnsupportedMediaType"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["WebhooksUnavailable"];
        };
    };
    deleteWebhookEndpoint: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The endpoint's `id`. */
                webhook_endpoint_id: components["parameters"]["WebhookEndpointIdPath"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Deleted. */
            204: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    updateWebhookEndpoint: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The endpoint's `id`. */
                webhook_endpoint_id: components["parameters"]["WebhookEndpointIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["WebhookEndpointUpdateRequest"];
            };
        };
        responses: {
            /** @description The endpoint after the change. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WebhookEndpoint"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            413: components["responses"]["PayloadTooLarge"];
            415: components["responses"]["UnsupportedMediaType"];
            500: components["responses"]["InternalError"];
        };
    };
    listWebhookDeliveries: {
        parameters: {
            query?: {
                /** @description Opaque cursor from a previous page's `next_cursor`, used with the same filters. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Maximum number of items to return. */
                limit?: components["parameters"]["Limit"];
            };
            header?: {
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The endpoint's `id`. */
                webhook_endpoint_id: components["parameters"]["WebhookEndpointIdPath"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page of the delivery log. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WebhookDeliveryList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    rotateWebhookEndpointSecret: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The endpoint's `id`. */
                webhook_endpoint_id: components["parameters"]["WebhookEndpointIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["WebhookSecretRotateRequest"];
            };
        };
        responses: {
            /** @description The endpoint and its new secret, shown only in this response. */
            200: {
                headers: {
                    /** @description `no-store`: the response contains a secret and must not be cached. */
                    "Cache-Control"?: "no-store";
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WebhookEndpointWithSecret"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            413: components["responses"]["PayloadTooLarge"];
            415: components["responses"]["UnsupportedMediaType"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["WebhooksUnavailable"];
        };
    };
    sendWebhookTestEvent: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The `csrf_token` of the current session. A missing or wrong token receives `403`
                 *     (`csrf-token-invalid`) and nothing is processed.
                 */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled exactly as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                /** @description The endpoint's `id`. */
                webhook_endpoint_id: components["parameters"]["WebhookEndpointIdPath"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Queued. */
            202: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WebhookTestEventQueued"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["WebhookConflict"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["WebhooksUnavailable"];
        };
    };
}
