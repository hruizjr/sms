// Code generated from contracts/openapi/admin-api-v1.yaml by openapi-typescript. DO NOT EDIT.
// Regenerate with: pnpm --filter @sms/admin-portal generate:api
/* eslint-disable */
export interface paths {
    "/admin/v1/admin-users": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List administrators
         * @description Every administrator record (invited, active and disabled), without secrets. Disabled records are kept; an email is never reused (TD-7).
         */
        get: operations["listAdminUsers"];
        put?: never;
        /**
         * Invite an administrator
         * @description Creates an invited administrator and returns its setup link (24 hours, single use), shown once. An
         *     email already used by any administrator, whatever its status, receives `409 email-in-use` (emails are
         *     never reused).
         */
        post: operations["inviteAdminUser"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/admin-users/{admin_user_id}/credential-reset": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reset an administrator's credentials
         * @description Removes the password, second factor and recovery codes, ends the sessions and returns a new setup link, shown once.
         */
        post: operations["resetAdminUserCredentials"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/admin-users/{admin_user_id}/disable": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Disable an administrator
         * @description Ends the administrator's sessions and setup links. Not on one's own account; the last active Super Admin cannot be disabled.
         */
        post: operations["disableAdminUser"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/admin-users/{admin_user_id}/enable": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Re-enable an administrator
         * @description Active again if the administrator had completed setup; otherwise invited (a credential reset then issues a setup link).
         */
        post: operations["enableAdminUser"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/admin-users/{admin_user_id}/invitation-revocation": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Revoke an invitation
         * @description Disables an administrator who has not completed setup and revokes the setup links.
         */
        post: operations["revokeAdminUserInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/admin-users/{admin_user_id}/mfa-reset": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reset an administrator's MFA
         * @description Removes the second factor and recovery codes and ends the sessions; the administrator enrols again at the next sign-in.
         */
        post: operations["resetAdminUserMfa"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/admin-users/{admin_user_id}/role-change": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Change an administrator's role
         * @description Ends the administrator's sessions. Not on one's own account; the last active Super Admin cannot be demoted.
         */
        post: operations["changeAdminUserRole"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/admin-users/{admin_user_id}/session-revocation": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * End another administrator's sessions
         * @description Revokes every session of the target administrator. Needs a fresh-MFA window and a reason (G8-37); recorded as `admin.sessions_revoke`.
         */
        post: operations["revokeAdminUserSessions"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/me/password": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Change my password
         * @description Needs the current password, fresh MFA and a reason. The administrator's other sessions are ended.
         */
        post: operations["changeOwnPassword"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/me/recovery-codes": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Count my usable recovery codes
         * @description The number of unused recovery codes; a warning is shown at two or fewer (DG-2.6). The codes themselves are never shown again.
         */
        get: operations["getRecoveryCodeStatus"];
        put?: never;
        /**
         * Replace my recovery codes
         * @description Ten new codes, shown once; every earlier code stops working.
         */
        post: operations["regenerateRecoveryCodes"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/me/sessions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List my sessions
         * @description The caller's own unexpired, unrevoked sessions, newest first, with masked source addresses.
         */
        get: operations["listOwnSessions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/me/sessions/{session_id}": {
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
         * End one of my sessions
         * @description Revokes one of the caller's own sessions. Ending the current session this way is the same as signing out.
         */
        delete: operations["revokeOwnSession"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List organizations
         * @description The organization registry, newest first (ID, name, status, timestamps; G8-6). The registry is platform
         *     data, not an organization's data, so this read is not an audited organization read.
         */
        get: operations["listOrganizations"];
        put?: never;
        /**
         * Create an organization
         * @description Registers an organization in the `pending` status. It has no users or API keys yet (client user
         *     management is not part of the admin application, G8-10). Recorded in the new organization's audit log
         *     (actor `platform_operator`) and in the platform audit, in one transaction.
         */
        post: operations["createOrganization"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Get an organization
         * @description One organization of the registry (ID, name, status, timestamps).
         */
        get: operations["getOrganization"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/activate": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Activate an organization
         * @description From `pending` to `active`; any other status receives `409 invalid-state`.
         */
        post: operations["activateOrganization"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/api-keys/{api_key_id}/rate-limits/{operation}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Set one active API key's rate-limit policy for one operation
         * @description Sets an override of the approved default. Setting the policy that already applies changes and records
         *     nothing (`changed: false`). Recorded in the organization's audit log (actor `platform_operator`) and in
         *     the platform audit, in one transaction. An unknown or revoked key receives `404`.
         */
        put: operations["setApiKeyRateLimit"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/api-keys/{api_key_id}/rate-limits/{operation}/reset": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reset one active API key's rate-limit policy for one operation to the default
         * @description Removes the override. Without an override it changes and records nothing (`changed` is false).
         */
        post: operations["resetApiKeyRateLimit"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/quotas": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Get an organization's quotas and current usage
         * @description The organization's quotas (an absent field: none) and its accepted messages and segments of the current
         *     Asia/Manila day and month, from its usage counters (never individual usage records). The read is
         *     recorded as for the rate limits.
         */
        get: operations["getOrganizationQuotas"];
        /**
         * Set an organization's quotas
         * @description Replaces the four quotas (an absent field: no quota). Setting the quotas that already apply changes and records
         *     nothing (`changed: false`). Recorded in the organization's audit log (actor `platform_operator`) and in
         *     the platform audit, in one transaction.
         */
        put: operations["setOrganizationQuotas"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/rate-limits": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Get an organization's rate-limit policies
         * @description The organization's effective request-rate policies and its active API keys' metadata (ID, label, scopes,
         *     creation and last use; never the key or its hash) and policies (G8-8, DG-6.2). The read is recorded
         *     first, once per administrator, organization and data area per five minutes; if it cannot be recorded
         *     the request fails (`500`).
         */
        get: operations["getOrganizationRateLimits"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/rate-limits/{operation}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Set the organization's rate-limit policy for one operation
         * @description Sets an override of the approved default. Setting the policy that already applies changes and records
         *     nothing (`changed: false`). Recorded in the organization's audit log (actor `platform_operator`) and in
         *     the platform audit, in one transaction.
         */
        put: operations["setOrganizationRateLimit"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/rate-limits/{operation}/reset": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reset the organization's rate-limit policy for one operation to the default
         * @description Removes the override. Without an override it changes and records nothing (`changed` is false).
         */
        post: operations["resetOrganizationRateLimit"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/reactivate": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reactivate an organization
         * @description From `suspended` to `active`; any other status receives `409 invalid-state`.
         */
        post: operations["reactivateOrganization"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/sender-id-requests/{request_id}/approve": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Approve a sender ID request
         * @description Approves a pending request (G8-62). The organization receives the sender ID in a new approval generation
         *     and becomes its only holder (G8-69): if another organization holds the same sender ID under the comparison
         *     rule, the approval is refused with `409 sender-id-conflict` (sharing authorizations come in a later pull
         *     request). Requires M360's provisioning reference (R7), recorded in the lifecycle history and the platform
         *     audit, never in the organization's audit log. A request no longer pending receives `409 invalid-state`;
         *     two concurrent decisions on one request cannot both succeed. If the sender ID is locked longer than 2 seconds
         *     (a dispatcher or another decision), nothing changes and the answer is `503 service-busy`.
         */
        post: operations["approveSenderIdRequest"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/sender-id-requests/{request_id}/reject": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reject a sender ID request
         * @description Rejects a pending request with a reason for the customer (G8-70), shown in the client portal and the
         *     organization's audit log with the actor "platform operator". A request no longer pending receives
         *     `409 invalid-state`.
         */
        post: operations["rejectSenderIdRequest"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/sender-ids": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Get an organization's sender IDs, requests and history
         * @description The organization's sender IDs with their status, its 100 latest requests and its 200 latest lifecycle
         *     events (G8-71), read in the organization's context. History entries name no administrator: who decided is
         *     in the platform audit. The read is recorded first, once per administrator, organization and data area per
         *     five minutes; if it cannot be recorded the request fails (`500`).
         */
        get: operations["getOrganizationSenderIds"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/sender-ids/reinstate": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reinstate a sender ID
         * @description From `suspended` to `approved`; held messages continue. The reason for the customer is optional. Any other
         *     status receives `409 invalid-state`.
         */
        post: operations["reinstateSenderId"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/sender-ids/revoke": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Revoke a sender ID
         * @description From `approved` or `suspended` to `revoked`, with a reason for the customer. The approval generation ends:
         *     queued messages accepted under it are rejected with `policy_violation` by the dispatcher (TD-5), and the
         *     sender ID can be held again only through a new request and approval (a new generation). Messages already
         *     handed to the provider are unaffected. `revoked` receives `409 invalid-state`.
         */
        post: operations["revokeSenderId"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/sender-ids/suspend": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Suspend a sender ID
         * @description From `approved` to `suspended`, with a reason for the customer. New messages with it are refused at
         *     acceptance; queued messages are held, not lost, and fail as `expired_before_submission` if the suspension
         *     outlasts their maximum age (G8-73, TD-4). Messages already handed to the provider are unaffected. Any other
         *     status receives `409 invalid-state`.
         */
        post: operations["suspendSenderId"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/organizations/{organization_id}/suspend": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Suspend an organization
         * @description From `active` to `suspended`. Its portal users and API keys are then refused by the client portal and the public API until it is reactivated. Any other status receives `409 invalid-state`.
         */
        post: operations["suspendOrganization"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/platform-audit-events": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List platform administration audit records
         * @description Newest first. The read is recorded before any record is returned, once per administrator and filter set
         *     per five minutes; if it cannot be recorded the request fails (`500`). Source addresses are masked.
         */
        get: operations["listPlatformAuditEvents"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/platform-audit-events/{audit_event_id}/source-ip": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reveal one platform audit record's full source address
         * @description Super Admin only (TD-14). Needs fresh MFA and a `justification` of 10 to 500 characters (the reason of
         *     the reveal). Every reveal is recorded as `platform_audit.reveal_source_ip` with the record's ID, the
         *     justification and the fresh-MFA flag, never deduplicated, and the address is returned only after that
         *     record is committed. A record without a source address receives `404`. The response is `no-store`; the
         *     admin application keeps the address only while the record is open.
         */
        post: operations["revealPlatformAuditSourceIp"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/security-events": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List platform security events
         * @description Newest first, within a required time range of at most 31 days (`400` otherwise). Filters: action,
         *     outcome and a masked source prefix (an IPv4 prefix of at most /24 or an IPv6 prefix of at most /48, no
         *     host bits; no exact-address search, TD-12). The read is recorded before any event is returned, with its
         *     filters, once per administrator and filter set per five minutes; if it cannot be recorded the request
         *     fails (`500`). Source addresses are masked (IPv4 /24, IPv6 /48; G8-76). User agents are display strings:
         *     control, format, separator and private-use characters are escaped visibly and the text is cut at 512
         *     characters (TD-13). There is no export.
         */
        get: operations["listSecurityEvents"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/security-events/{security_event_id}/source-ip": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reveal one security event's full source address
         * @description Super Admin and Operations (TD-11). Needs fresh MFA and a `justification` of 10 to 500 characters.
         *     Every reveal is recorded as `security_events.reveal_source_ip` with the event's ID, the justification
         *     and the fresh-MFA flag, never deduplicated, and the address is returned only after that record is
         *     committed (G8-76). An event without a source address receives `404`. The response is `no-store`; the
         *     admin application keeps the address only while the event is open.
         */
        post: operations["revealSecurityEventSourceIp"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/sender-id-requests": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List the sender ID review queue
         * @description Pending sender ID requests of every organization, oldest first (G8-25, DG-10.5). Each entry has the
         *     organization's name and status, the requested sender ID exactly as submitted, the purpose and reference
         *     (customer text, shown as text), the organization's current status of the same sender ID, and the
         *     **conflict indicator** (DG-10.7): the other organizations that hold the same sender ID under the
         *     comparison rule, or have a pending request for it. The comparison rule (rule version 1: trim spaces, fold
         *     ASCII letters) is provisional until the carrier rules are confirmed (G8-78).
         *
         *     The queue is read with the dedicated read-only reviewer role (`sms_admin_review`, G8-59), which sees only
         *     pending requests and the columns the queue needs. The read is recorded first, once per administrator and
         *     page per five minutes; if it cannot be recorded the request fails (`500`).
         */
        get: operations["listSenderIdQueue"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/sender-id-sharing-authorizations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List sender ID sharing authorizations
         * @description The 200 latest sharing authorizations, newest first (G8-69, G8-79, TD-3), each with its latest terms, its
         *     member organizations, the sender ID's current holders (while the authorization is preparing or active)
         *     and its registry operations with their progress. These are platform registry records, not tenant data.
         */
        get: operations["listSenderIdSharing"];
        put?: never;
        /**
         * Record a sender ID sharing authorization
         * @description Records a documented sharing authorization of a sender ID held exclusively by one organization (G8-69, TD-3;
         *     Super Admin only, fresh MFA and a reason). The organizations named must include the current holder and have 2 to
         *     50 members. The document reference and the carrier or partner approval reference are both required; no file is
         *     uploaded. The authorization starts `preparing`; the `share` operation then runs one organization per step: the
         *     holder is linked to the authorization (which becomes `active`), then each other member's pending request for the
         *     sender ID is approved with the provisioning reference. A member without a pending request is skipped; it can be
         *     approved later while the authorization is active. The steps the request does not finish are run in the
         *     background by `cmd/admin`. `409 sharing-conflict` when the sender ID is not held exclusively, has an operation in
         *     progress or the holder is not a member.
         */
        post: operations["recordSenderIdSharing"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/sender-id-sharing-authorizations/{authorization_id}/abandon": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Abandon a sharing operation
         * @description Abandons the operation in progress of the authorization. Before the authorization is activated it is abandoned
         *     too; after that nothing is undone, and recovery is a new operation (renew or end). `409 sharing-conflict` when no
         *     operation is in progress.
         */
        post: operations["abandonSenderIdSharing"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/sender-id-sharing-authorizations/{authorization_id}/end": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * End a sharing authorization
         * @description Ends an active authorization. Every holder except the organization kept (optional) has its sender ID revoked, one
         *     organization per step, with the reason for the customer (required when a holder is revoked); the kept holder then
         *     becomes the exclusive holder and the authorization ends. With no holder left, the authorization ends at once.
         */
        post: operations["endSenderIdSharing"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/sender-id-sharing-authorizations/{authorization_id}/renew": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Renew the terms of a sharing authorization
         * @description Records new terms of an active authorization: never ending earlier than its current terms, with every current
         *     holder among the members. The `renew_terms` operation re-links each holder to the new terms, reinstates the
         *     holders the expiry sweep suspended and approves new members' pending requests (the provisioning reference is
         *     then required).
         */
        post: operations["renewSenderIdSharing"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/session": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read the current session
         * @description The signed-in administrator, the session's stage, permissions, CSRF token and fresh-MFA window.
         */
        get: operations["getSession"];
        put?: never;
        /**
         * Sign in with email and password
         * @description A correct password of an active administrator starts a pre-MFA session and sets the cookie. Unknown
         *     addresses, wrong passwords, invited and disabled accounts all receive the same `401`
         *     (`invalid-credentials`).
         */
        post: operations["signIn"];
        /**
         * Sign out
         * @description Ends the current session (pre-MFA or full) and clears the session cookie. Recorded as `admin.sign_out`.
         */
        delete: operations["signOut"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/session/mfa-enrolment": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start TOTP enrolment (after an MFA reset)
         * @description Generates a new pending TOTP secret, shown once. Only for an administrator without a confirmed factor.
         */
        post: operations["startMfaEnrolment"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/session/mfa-enrolment/confirmation": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Confirm TOTP enrolment and complete the sign-in
         * @description A valid code confirms the pending secret, issues ten new recovery codes (shown once) and completes the
         *     sign-in with a new full session.
         */
        post: operations["confirmMfaEnrolment"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/session/second-factor": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Complete the sign-in with a TOTP code or a recovery code
         * @description Exactly one of `totp_code` and `recovery_code`. Success discards the pre-MFA session and sets the
         *     cookie of a new full session. A wrong, reused or malformed code receives `401 invalid-credentials`.
         */
        post: operations["completeSignIn"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/session/step-up": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Open the fresh-MFA window with a TOTP code
         * @description Opens a 5-minute fresh-MFA window in this session. A recovery code is not accepted. A code already used
         *     (for example at sign-in) is refused: wait for the next one.
         */
        post: operations["stepUp"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/setup/completion": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Accept a setup link
         * @description Sets the password, confirms the TOTP secret from `startSetup` with a valid code, activates the account
         *     and returns ten recovery codes, shown once. No session is created: sign in afterwards.
         */
        post: operations["completeSetup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/v1/setup/start": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Open a setup link
         * @description Returns the account's email and role and a new TOTP secret to enrol (replacing any earlier pending
         *     one). An unknown, used, revoked or expired link receives `404 setup-link-invalid`.
         */
        post: operations["startSetup"];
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
        /**
         * @description The admin permission matrix (G8-12, amended by G8-82).
         * @enum {string}
         */
        AdminPermission: "tenants:read" | "tenants:create" | "tenants:change_status" | "sender_ids:read" | "sender_ids:approve" | "sender_ids:authorize_sharing" | "rate_limits:read" | "rate_limits:manage" | "quotas:read" | "quotas:manage" | "security_events:read" | "security_events:reveal_source_ip" | "platform_audit:read" | "platform_audit:reveal_source_ip" | "admin_users:read" | "admin_users:manage";
        /** @enum {string} */
        AdminRole: "super_admin" | "operations" | "finance";
        /** @enum {string} */
        AdminStatus: "invited" | "active" | "disabled";
        AdminUser: {
            /** Format: date-time */
            activated_at?: string;
            /** Format: date-time */
            created_at: string;
            /** Format: date-time */
            disabled_at?: string;
            email: string;
            id: components["schemas"]["Id"];
            /** Format: date-time */
            last_sign_in_at?: string;
            mfa_enrolled: boolean;
            role: components["schemas"]["AdminRole"];
            /**
             * Format: date-time
             * @description Expiry of a usable setup link of an invited administrator (never the link).
             */
            setup_link_expires_at?: string;
            status: components["schemas"]["AdminStatus"];
        };
        AdminUserList: {
            data: components["schemas"]["AdminUser"][];
        };
        ApiKeyRateLimits: {
            /** Format: date-time */
            created_at: string;
            id: components["schemas"]["Id"];
            label: string;
            /**
             * Format: date-time
             * @description Absent when the key was never used.
             */
            last_used_at?: string;
            policies: components["schemas"]["RateLimitPolicy"][];
            scopes: string[];
        };
        /** @enum {string} */
        AuditAction: "admin.bootstrap" | "admin.invite" | "admin.invite_revoke" | "admin.setup_complete" | "admin.credential_reset" | "admin.disable" | "admin.enable" | "admin.role_change" | "admin.mfa_reset" | "admin.sessions_revoke" | "admin.sign_in" | "admin.sign_out" | "admin.mfa_enrol" | "admin.mfa_failure" | "admin.recovery_code_use" | "admin.recovery_codes_regenerate" | "admin.password_change" | "admin.throttled" | "admin.step_up" | "tenant.create" | "tenant.activate" | "tenant.suspend" | "tenant.reactivate" | "rate_limit.update" | "rate_limit.reset" | "quota.update" | "platform_audit.list" | "tenant_data.read" | "security_events.list" | "security_events.reveal_source_ip" | "platform_audit.reveal_source_ip" | "sender_id_requests.list" | "sender_id.approve" | "sender_id.reject" | "sender_id.suspend" | "sender_id.reinstate" | "sender_id.revoke" | "sender_id_sharing.record" | "sender_id_sharing.renew" | "sender_id_sharing.end" | "sender_id_sharing.abandon" | "sender_id_sharing.expire" | "admin.production_enabled";
        AuditEvent: {
            /** @description An `AuditAction`; later pull requests add values, so clients must accept unknown ones. */
            action: string;
            actor_admin_id?: components["schemas"]["Id"];
            actor_email?: string;
            actor_role?: components["schemas"]["AdminRole"];
            /** @enum {string} */
            actor_type: "admin" | "bootstrap" | "anonymous" | "system";
            /** @description Closed, non-secret details (at most 4 KiB). */
            details: {
                [key: string]: unknown;
            };
            fresh_mfa: boolean;
            id: components["schemas"]["Id"];
            /** Format: date-time */
            occurred_at: string;
            outcome: components["schemas"]["AuditOutcome"];
            reason?: string;
            request_id?: string;
            /** @description Masked (IPv4 /24, IPv6 /48). */
            source_ip?: string;
            target_id?: string;
            target_tenant_id?: components["schemas"]["Id"];
            target_type?: string;
            /** @description A display string (TD-13); see `SecurityEvent.user_agent`. */
            user_agent?: string;
            /** @description The user agent was cut at 512 characters. */
            user_agent_truncated?: boolean;
        };
        AuditEventList: {
            data: components["schemas"]["AuditEvent"][];
            next_cursor?: string;
        };
        /** @enum {string} */
        AuditOutcome: "success" | "failure" | "denied" | "enforced";
        ChangePasswordRequest: {
            current_password: string;
            new_password: string;
            reason: components["schemas"]["Reason"];
        };
        CompleteSetupRequest: {
            /** @description At least 12 characters and at most 128 bytes, as for client portal passwords (G8-39). */
            password: string;
            token: string;
            totp_code: string;
        };
        CreateOrganizationRequest: {
            /** @description 1–200 characters after trimming, no control characters. Names need not be unique. */
            display_name: string;
        };
        /**
         * @description A reason written for the customer (G8-70), shown in the client portal and the organization's audit log.
         *     10 to 500 characters, no control characters. Separate from the internal `reason`.
         */
        CustomerReason: string;
        EnrolmentResult: {
            recovery_codes: string[];
            session: components["schemas"]["Session"];
        };
        FieldError: {
            code: string;
            detail: string;
            parameter?: string;
            pointer?: string;
        };
        /**
         * Format: uuid
         * @description Opaque identifier.
         */
        Id: string;
        Invitation: {
            admin_user: components["schemas"]["AdminUser"];
            setup_link: components["schemas"]["SetupLink"];
        };
        InviteRequest: {
            email: string;
            reason: components["schemas"]["Reason"];
            role: components["schemas"]["AdminRole"];
        };
        Organization: {
            /** Format: date-time */
            created_at: string;
            display_name: string;
            id: components["schemas"]["Id"];
            status: components["schemas"]["OrganizationStatus"];
            /** Format: date-time */
            updated_at: string;
        };
        OrganizationList: {
            data: components["schemas"]["Organization"][];
            /** @description Pass as `cursor` for the next page; absent on the last page. */
            next_cursor?: string;
        };
        OrganizationQuotas: {
            quotas: components["schemas"]["Quotas"];
            this_month: components["schemas"]["UsageTotals"];
            today: components["schemas"]["UsageTotals"];
        };
        OrganizationRateLimits: {
            /** @description The organization's active API keys, oldest first. */
            api_keys: components["schemas"]["ApiKeyRateLimits"][];
            /** @description One policy per operation. */
            organization: components["schemas"]["RateLimitPolicy"][];
        };
        OrganizationSenderId: {
            approval_generation: number;
            /**
             * Format: date-time
             * @description The end of the sharing authorization; absent when the holding has no expiry.
             */
            authorized_until?: string;
            /** @description Approved and within its authorization; new messages can use it now. */
            dispatchable: boolean;
            sender_id: components["schemas"]["SenderIdValue"];
            /** @description Held under a sharing authorization (TD-17). */
            shared: boolean;
            status: components["schemas"]["SenderIdStatus"];
            /** Format: date-time */
            status_changed_at: string;
        };
        OrganizationSenderIdRequest: {
            /** Format: date-time */
            created_at: string;
            customer_reason?: string;
            customer_reference?: string;
            /** Format: date-time */
            decided_at?: string;
            id: components["schemas"]["Id"];
            purpose: string;
            sender_id: components["schemas"]["SenderIdValue"];
            /**
             * @description `fixture`: recorded by the development tool `smsctl` (G8-67), not by a customer.
             * @enum {string}
             */
            source: "portal" | "fixture";
            status: components["schemas"]["SenderIdRequestStatus"];
        };
        OrganizationSenderIds: {
            /** @description The 200 latest lifecycle events, newest first. */
            history: components["schemas"]["SenderIdLifecycleEvent"][];
            /** @description The 100 latest requests, newest first. */
            requests: components["schemas"]["OrganizationSenderIdRequest"][];
            sender_ids: components["schemas"]["OrganizationSenderId"][];
        };
        /** @enum {string} */
        OrganizationStatus: "pending" | "active" | "suspended";
        OwnSession: {
            /** Format: date-time */
            created_at: string;
            current: boolean;
            /** Format: date-time */
            expires_at: string;
            id: components["schemas"]["Id"];
            /** Format: date-time */
            last_seen_at: string;
            mfa_method?: string;
            /** @description Masked (IPv4 /24, IPv6 /48). */
            source_ip?: string;
            user_agent?: string;
        };
        OwnSessionList: {
            data: components["schemas"]["OwnSession"][];
        };
        /** @description RFC 9457 problem details; `detail` never contains internal error text. */
        Problem: {
            detail?: string;
            errors?: components["schemas"]["FieldError"][];
            request_id?: string;
            status: number;
            title: string;
            /** Format: uri */
            type: string;
        };
        QuotaChange: {
            changed: boolean;
            current: components["schemas"]["Quotas"];
            previous: components["schemas"]["Quotas"];
        };
        /**
         * @description Quotas on accepted messages and segments per Asia/Manila day and month (G7-8). An absent field is no
         *     quota.
         */
        Quotas: {
            /** Format: int64 */
            daily_messages?: number;
            /** Format: int64 */
            daily_segments?: number;
            /** Format: int64 */
            monthly_messages?: number;
            /** Format: int64 */
            monthly_segments?: number;
        };
        /** @description The four quotas replace the current ones; an absent field removes that quota. */
        QuotasRequest: {
            /** Format: int64 */
            daily_messages?: number;
            /** Format: int64 */
            daily_segments?: number;
            /** Format: int64 */
            monthly_messages?: number;
            /** Format: int64 */
            monthly_segments?: number;
            reason: components["schemas"]["Reason"];
        };
        RateLimitChange: {
            changed: boolean;
            current: components["schemas"]["RateLimitPolicy"];
            previous: components["schemas"]["RateLimitPolicy"];
        };
        /**
         * @description The class of request a token bucket limits (message submissions, or reads of messages).
         * @enum {string}
         */
        RateLimitOperation: "submit" | "read";
        RateLimitPolicy: {
            capacity: number;
            /** @description True for the approved default (G7-1), false for an override. */
            is_default: boolean;
            operation: components["schemas"]["RateLimitOperation"];
            requests_per_second: number;
        };
        RateLimitRequest: {
            capacity: number;
            reason: components["schemas"]["Reason"];
            requests_per_second: number;
        };
        /** @description The internal reason, 10–500 characters, no control characters (G8-15). */
        Reason: string;
        ReasonRequest: {
            reason: components["schemas"]["Reason"];
        };
        RecoveryCodes: {
            /** @description Ten single-use codes, shown once. */
            recovery_codes: string[];
        };
        RecoveryCodeStatus: {
            remaining: number;
        };
        RevealedSourceAddress: {
            /** @description The full address of that one record (IPv4-mapped addresses as IPv4). */
            source_ip: string;
        };
        RevealRequest: {
            /** @description Why the full address is needed (the investigation), 10–500 characters, no control characters. */
            justification: string;
        };
        RoleChangeRequest: {
            reason: components["schemas"]["Reason"];
            role: components["schemas"]["AdminRole"];
        };
        /** @description Exactly one of the two. */
        SecondFactorRequest: {
            recovery_code?: string;
            totp_code?: string;
        };
        SecurityEvent: {
            /** @description A `SecurityEventAction`; later groups may add values, so clients must accept unknown ones. */
            action: string;
            /** @description Closed, non-secret details (at most 2 KiB), for example a masked phone number. */
            details: {
                [key: string]: unknown;
            };
            id: components["schemas"]["Id"];
            /** Format: date-time */
            occurred_at: string;
            outcome: components["schemas"]["SecurityEventOutcome"];
            request_id?: string;
            /** @description Masked (IPv4 /24, IPv6 /48). Absent when the event has no source address. */
            source_ip_masked?: string;
            /**
             * @description A display string (TD-13): characters of the Unicode categories Cc, Cf, Zl, Zp and Co and invalid
             *     UTF-8 bytes are escaped visibly (`\uXXXX`, `\UXXXXXXXX`, `\xXX`; a backslash as `\\`), at most 512
             *     characters. Render it as text only.
             */
            user_agent?: string;
            user_agent_truncated: boolean;
        };
        /**
         * @description The actions of platform security events (G6-1, DG-5.1).
         * @enum {string}
         */
        SecurityEventAction: "portal.sign_in" | "portal.sign_in_rate_limited" | "opt_out.platform_add" | "opt_out.platform_remove" | "admin.sign_in" | "admin.sign_in_throttled";
        SecurityEventList: {
            data: components["schemas"]["SecurityEvent"][];
            next_cursor?: string;
        };
        /** @enum {string} */
        SecurityEventOutcome: "success" | "failure" | "denied";
        SenderIdApprovalRequest: {
            customer_reason?: components["schemas"]["CustomerReason"];
            /** @description M360's reference for provisioning this sender ID (R7); no control characters. */
            provisioning_reference: string;
            reason: components["schemas"]["Reason"];
        };
        SenderIdChange: {
            approval_generation?: number;
            request_id?: components["schemas"]["Id"];
            sender_id: components["schemas"]["SenderIdValue"];
            status_after?: components["schemas"]["SenderIdStatus"];
            status_before?: components["schemas"]["SenderIdStatus"];
        };
        SenderIdConflict: {
            organization_id: components["schemas"]["Id"];
            organization_name: string;
            sender_id: components["schemas"]["SenderIdValue"];
            /**
             * @description `pending`: that organization has a pending request; otherwise it holds the sender ID.
             * @enum {string}
             */
            status: "approved" | "suspended" | "pending";
        };
        SenderIdLifecycleEvent: {
            /** @enum {string} */
            actor_type: "portal_user" | "platform_operator" | "system";
            approval_generation?: number;
            customer_reason?: string;
            /**
             * @description `requested`, `request_withdrawn`, `approved`, `rejected`, `suspended`, `reinstated`, `revoked`,
             *     `shared` or `unshared`; later pull requests add values, so clients must accept unknown ones.
             */
            event: string;
            id: components["schemas"]["Id"];
            /** Format: date-time */
            occurred_at: string;
            /** @description M360's provisioning reference of an approval (R7). Internal; never shown to customers. */
            provisioning_reference?: string;
            request_id?: components["schemas"]["Id"];
            sender_id: components["schemas"]["SenderIdValue"];
            /** @enum {string} */
            source: "portal" | "admin" | "fixture";
            status_after?: components["schemas"]["SenderIdStatus"];
            status_before?: components["schemas"]["SenderIdStatus"];
        };
        SenderIdQueue: {
            data: components["schemas"]["SenderIdQueueEntry"][];
            /** @description Pass as `cursor` for the next page; absent on the last page. */
            next_cursor?: string;
        };
        SenderIdQueueEntry: {
            conflicts: components["schemas"]["SenderIdConflict"][];
            current_status?: components["schemas"]["SenderIdStatus"];
            /** @description Customer text, at most 64 characters; render as text. */
            customer_reference?: string;
            organization_id: components["schemas"]["Id"];
            organization_name: string;
            organization_status: components["schemas"]["OrganizationStatus"];
            /** @description Customer text, 10 to 500 characters; render as text. */
            purpose: string;
            request_id: components["schemas"]["Id"];
            /** Format: date-time */
            requested_at: string;
            sender_id: components["schemas"]["SenderIdValue"];
        };
        SenderIdRejectionRequest: {
            customer_reason: components["schemas"]["CustomerReason"];
            reason: components["schemas"]["Reason"];
        };
        /** @enum {string} */
        SenderIdRequestStatus: "pending" | "approved" | "rejected" | "withdrawn";
        SenderIdSharingAbandonResult: {
            authorization_abandoned: boolean;
            kind: components["schemas"]["SenderIdSharingOperationKind"];
            operation_id: components["schemas"]["Id"];
        };
        SenderIdSharingAuthorization: {
            /** Format: date-time */
            abandoned_at?: string;
            /** Format: date-time */
            activated_at?: string;
            /** @description The sender ID under the comparison rule (rule version 1). */
            comparison_key: string;
            /** Format: date-time */
            created_at: string;
            /** Format: date-time */
            ended_at?: string;
            holders: components["schemas"]["SenderIdSharingHolder"][];
            id: components["schemas"]["Id"];
            members: components["schemas"]["SenderIdSharingMember"][];
            operations: components["schemas"]["SenderIdSharingOperation"][];
            /** @enum {string} */
            state: "preparing" | "active" | "ended" | "abandoned";
            terms: components["schemas"]["SenderIdSharingTermsRecord"];
        };
        SenderIdSharingEndRequest: {
            /** @description Required when a holder's sender ID is revoked. */
            customer_reason?: components["schemas"]["CustomerReason"];
            /** @description The holder that keeps the sender ID exclusively; absent to revoke every holder. */
            keep_organization_id?: components["schemas"]["Id"];
            reason: components["schemas"]["Reason"];
        };
        SenderIdSharingHolder: {
            /**
             * Format: date-time
             * @description Absent when the holding has no expiry.
             */
            authorized_until?: string;
            organization_id: components["schemas"]["Id"];
            organization_name: string;
            sender_id: components["schemas"]["SenderIdValue"];
            /** @description Held under this authorization (otherwise the exclusive holder). */
            shared: boolean;
            /** @enum {string} */
            status: "approved" | "suspended";
        };
        SenderIdSharingList: {
            data: components["schemas"]["SenderIdSharingAuthorization"][];
        };
        SenderIdSharingMember: {
            organization_id: components["schemas"]["Id"];
            organization_name: string;
        };
        SenderIdSharingOperation: {
            /** @enum {string} */
            actor_type: "admin" | "system";
            /** Format: date-time */
            completed_at?: string;
            /** Format: date-time */
            created_at: string;
            id: components["schemas"]["Id"];
            kind: components["schemas"]["SenderIdSharingOperationKind"];
            /** @enum {string} */
            state: "in_progress" | "completed" | "abandoned";
            steps: number;
            steps_completed: number;
        };
        /** @enum {string} */
        SenderIdSharingOperationKind: "share" | "renew_terms" | "end_authorization" | "expire";
        SenderIdSharingOperationResult: {
            /**
             * @description A step could no longer succeed before the authorization was activated (for example, its terms expired),
             *     and the system abandoned the operation and the authorization. Nothing continues in the background.
             */
            abandoned: boolean;
            authorization_id: components["schemas"]["Id"];
            /** @description Every step ran within the request; otherwise `cmd/admin` continues in the background. */
            completed: boolean;
            /** @description Absent when no step was needed. */
            operation_id?: components["schemas"]["Id"];
            steps: number;
            steps_completed: number;
        };
        SenderIdSharingRecordRequest: {
            organization_ids: components["schemas"]["SharingOrganizationIds"];
            /** @description M360's provisioning reference, recorded with each member's approval (R7). */
            provisioning_reference: string;
            reason: components["schemas"]["Reason"];
            sender_id: components["schemas"]["SenderIdValue"];
            terms: components["schemas"]["SenderIdSharingTerms"];
        };
        SenderIdSharingRenewRequest: {
            organization_ids: components["schemas"]["SharingOrganizationIds"];
            /** @description Required when a new member is added. */
            provisioning_reference?: string;
            reason: components["schemas"]["Reason"];
            terms: components["schemas"]["SenderIdSharingTerms"];
        };
        /**
         * @description The documented terms of an authorization (TD-3). Text fields have no control characters. No file is
         *     uploaded; the document is identified by its reference and description.
         */
        SenderIdSharingTerms: {
            /** Format: date */
            approval_date: string;
            /** @description The carrier or partner that approved the sharing. */
            approval_party: string;
            approval_reference: string;
            /** @description Shown to the member organizations; never names the other organizations (TD-17). */
            customer_note: string;
            /** Format: date */
            document_date: string;
            document_description: string;
            document_reference: string;
            /**
             * Format: date-time
             * @description The authorization's expiry; absent when it has none. Must be in the future.
             */
            expires_at?: string;
        };
        SenderIdSharingTermsRecord: components["schemas"]["SenderIdSharingTerms"] & {
            /** Format: date-time */
            recorded_at: string;
        };
        /** @enum {string} */
        SenderIdStatus: "approved" | "suspended" | "revoked";
        SenderIdStatusChangeRequest: {
            /** @description Required to suspend or revoke; optional to reinstate. */
            customer_reason?: components["schemas"]["CustomerReason"];
            reason: components["schemas"]["Reason"];
            sender_id: components["schemas"]["SenderIdValue"];
        };
        /**
         * @description A sender ID exactly as submitted (its original value). New requests are 1 to 11 characters (M360's
         *     documented limit, R7); sender IDs created before that rule may have up to 32.
         */
        SenderIdValue: string;
        Session: {
            admin_user_id: components["schemas"]["Id"];
            csrf_token: string;
            email: string;
            /**
             * @description The environment `cmd/admin` runs in (`APP_ENV`). The admin application shows it in its header
             *     (DG-9.3); it is never taken from the application's build.
             * @enum {string}
             */
            environment: "development" | "test" | "production";
            /** Format: date-time */
            expires_at: string;
            /**
             * Format: date-time
             * @description End of the fresh-MFA window, when open.
             */
            fresh_mfa_until?: string;
            /** Format: date-time */
            idle_expires_at: string;
            mfa_enrolled: boolean;
            /**
             * @description How the sign-in was completed (full sessions).
             * @enum {string}
             */
            mfa_method?: "totp" | "recovery_code";
            /** @description The role's permissions (empty for a pre-MFA session). */
            permissions: components["schemas"]["AdminPermission"][];
            /** @description Usable recovery codes (full sessions); the application warns at 2 or fewer. */
            recovery_codes_remaining?: number;
            /** @description Production is restricted until two active, MFA-enrolled Super Admins exist (G8-49). */
            restricted_mode: boolean;
            role: components["schemas"]["AdminRole"];
            /**
             * @description `pre_mfa`: only the second factor or enrolment is possible.
             * @enum {string}
             */
            stage: "pre_mfa" | "full";
        };
        SetupLink: {
            /** Format: date-time */
            expires_at: string;
            /** @description Shown once. The admin application builds `/setup#<token>`. */
            token: string;
        };
        SetupStart: {
            email: string;
            enrolment: components["schemas"]["TotpEnrolment"];
            /** Format: date-time */
            expires_at: string;
            role: components["schemas"]["AdminRole"];
        };
        SetupTokenRequest: {
            token: string;
        };
        SharingOrganizationIds: components["schemas"]["Id"][];
        SignInRequest: {
            email: string;
            password: string;
        };
        StatusResult: {
            status: components["schemas"]["AdminStatus"];
        };
        StepUpResult: {
            /** Format: date-time */
            fresh_mfa_until: string;
        };
        TotpCodeRequest: {
            totp_code: string;
        };
        TotpEnrolment: {
            /** @description The `otpauth://` URI, rendered as a QR code by the admin application. */
            otpauth_uri: string;
            /** @description Base32 secret for manual entry. Shown once; never stored by the browser. */
            secret: string;
        };
        UsageTotals: {
            /** Format: int64 */
            messages: number;
            /**
             * Format: date
             * @description The period's first Asia/Manila date.
             */
            period_start: string;
            /** Format: int64 */
            segments: number;
        };
    };
    responses: {
        /**
         * @description Malformed or invalid (`malformed-request`, `validation-error` with field `errors`; a weak password,
         *     an invalid email, role or reason are field errors).
         */
        BadRequest: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description Not allowed in the current state: `email-in-use`, `own-account`, `last-super-admin`, `invalid-state`
         *     (an administrator's, an organization's, a sender ID's or a request's status does not allow the action)
         *     or `sender-id-conflict` (another organization holds the sender ID), or `sharing-conflict` (the sender ID's
         *     sharing does not allow the change now: it is not held exclusively, already has an open authorization, has
         *     an operation in progress, a holder is not a member, the terms would end earlier, or the organization kept
         *     does not hold it).
         */
        Conflict: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description Done. */
        Done: {
            headers: {
                "X-Request-ID": components["headers"]["XRequestID"];
                [name: string]: unknown;
            };
            content?: never;
        };
        /**
         * @description Refused: `forbidden` (permission), `mfa-required` (pre-MFA session), `mfa-enrolment-required`,
         *     `step-up-required`, `restricted-mode`, `csrf-token-invalid` or `origin-not-allowed`.
         */
        Forbidden: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description Unexpected error (`internal-error`). */
        InternalError: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description The TOTP code is wrong or was already used (`invalid-code`). */
        InvalidCode: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description Wrong credentials or code (`invalid-credentials`), or no valid session (`unauthenticated`). */
        InvalidCredentials: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description No such resource (`not-found`). */
        NotFound: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description The request body is too large (`payload-too-large`). */
        PayloadTooLarge: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /**
         * @description `service-busy`: the password could not be checked now, or a sender ID stayed locked by another change
         *     or a dispatcher for more than 2 seconds (nothing changed). Retry shortly.
         */
        ServiceBusy: {
            headers: {
                "Retry-After": components["headers"]["RetryAfter"];
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description The setup link is unknown, used, revoked or expired (`setup-link-invalid`). */
        SetupLinkInvalid: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description Throttled (`too-many-attempts`); nothing was checked. */
        TooManyAttempts: {
            headers: {
                "Retry-After": components["headers"]["RetryAfter"];
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description No valid session (`unauthenticated`). */
        Unauthenticated: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
        /** @description The body is not `application/json` (`unsupported-media-type`). */
        UnsupportedMediaType: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
    };
    parameters: {
        AdminUserIdPath: components["schemas"]["Id"];
        ApiKeyIdPath: components["schemas"]["Id"];
        AuditEventIdPath: components["schemas"]["Id"];
        /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
        CsrfToken: string;
        OrganizationIdPath: components["schemas"]["Id"];
        RateLimitOperationPath: components["schemas"]["RateLimitOperation"];
        /** @description Optional correlation identifier, handled as in the public API. */
        RequestId: string;
        SecurityEventIdPath: components["schemas"]["Id"];
        SenderIdRequestIdPath: components["schemas"]["Id"];
        SharingAuthorizationIdPath: components["schemas"]["Id"];
    };
    requestBodies: never;
    headers: {
        /** @description Seconds to wait before retrying. */
        RetryAfter: number;
        /** @description The session cookie `__Host-sms_admin_session` (`HttpOnly; Secure; SameSite=Strict; Path=/`). */
        SessionCookie: string;
        /** @description Request identifier for support and troubleshooting. */
        XRequestID: string;
    };
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    listAdminUsers: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Every administrator, by email. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AdminUserList"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    inviteAdminUser: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["InviteRequest"];
            };
        };
        responses: {
            /** @description Invited. */
            201: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Invitation"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    resetAdminUserCredentials: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                admin_user_id: components["parameters"]["AdminUserIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            /** @description The new setup link. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SetupLink"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    disableAdminUser: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                admin_user_id: components["parameters"]["AdminUserIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            204: components["responses"]["Done"];
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    enableAdminUser: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                admin_user_id: components["parameters"]["AdminUserIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            /** @description Re-enabled. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["StatusResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    revokeAdminUserInvitation: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                admin_user_id: components["parameters"]["AdminUserIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            204: components["responses"]["Done"];
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    resetAdminUserMfa: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                admin_user_id: components["parameters"]["AdminUserIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            204: components["responses"]["Done"];
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    changeAdminUserRole: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                admin_user_id: components["parameters"]["AdminUserIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RoleChangeRequest"];
            };
        };
        responses: {
            204: components["responses"]["Done"];
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    revokeAdminUserSessions: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                admin_user_id: components["parameters"]["AdminUserIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            204: components["responses"]["Done"];
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    changeOwnPassword: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ChangePasswordRequest"];
            };
        };
        responses: {
            /** @description The password was changed. */
            204: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["InvalidCredentials"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    getRecoveryCodeStatus: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The number of usable codes. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecoveryCodeStatus"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    regenerateRecoveryCodes: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            /** @description The new codes. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecoveryCodes"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    listOwnSessions: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The administrator's usable sessions. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OwnSessionList"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    revokeOwnSession: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                session_id: components["schemas"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The session was ended. */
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
    listOrganizations: {
        parameters: {
            query?: {
                cursor?: string;
                limit?: number;
                /** @description A case-insensitive part of the organization's name. */
                q?: string;
                status?: components["schemas"]["OrganizationStatus"];
            };
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of organizations. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OrganizationList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    createOrganization: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateOrganizationRequest"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Organization"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    getOrganization: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The organization. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Organization"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    activateOrganization: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            /** @description The organization after the change. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Organization"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    setApiKeyRateLimit: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                api_key_id: components["parameters"]["ApiKeyIdPath"];
                operation: components["parameters"]["RateLimitOperationPath"];
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RateLimitRequest"];
            };
        };
        responses: {
            /** @description The policy before and after. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RateLimitChange"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    resetApiKeyRateLimit: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                api_key_id: components["parameters"]["ApiKeyIdPath"];
                operation: components["parameters"]["RateLimitOperationPath"];
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            /** @description The policy before and after. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RateLimitChange"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    getOrganizationQuotas: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The quotas and current usage. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OrganizationQuotas"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    setOrganizationQuotas: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["QuotasRequest"];
            };
        };
        responses: {
            /** @description The quotas before and after. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["QuotaChange"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    getOrganizationRateLimits: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The policies. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OrganizationRateLimits"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    setOrganizationRateLimit: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                operation: components["parameters"]["RateLimitOperationPath"];
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RateLimitRequest"];
            };
        };
        responses: {
            /** @description The policy before and after. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RateLimitChange"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    resetOrganizationRateLimit: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                operation: components["parameters"]["RateLimitOperationPath"];
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            /** @description The policy before and after. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RateLimitChange"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    reactivateOrganization: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            /** @description The organization after the change. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Organization"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    approveSenderIdRequest: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
                request_id: components["parameters"]["SenderIdRequestIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SenderIdApprovalRequest"];
            };
        };
        responses: {
            /** @description The decision. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdChange"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    rejectSenderIdRequest: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
                request_id: components["parameters"]["SenderIdRequestIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SenderIdRejectionRequest"];
            };
        };
        responses: {
            /** @description The decision. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdChange"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    getOrganizationSenderIds: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The organization's sender IDs. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OrganizationSenderIds"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    reinstateSenderId: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SenderIdStatusChangeRequest"];
            };
        };
        responses: {
            /** @description The change. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdChange"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    revokeSenderId: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SenderIdStatusChangeRequest"];
            };
        };
        responses: {
            /** @description The change. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdChange"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    suspendSenderId: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SenderIdStatusChangeRequest"];
            };
        };
        responses: {
            /** @description The change. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdChange"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    suspendOrganization: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                organization_id: components["parameters"]["OrganizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            /** @description The organization after the change. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Organization"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    listPlatformAuditEvents: {
        parameters: {
            query?: {
                action?: components["schemas"]["AuditAction"];
                actor_admin_id?: components["schemas"]["Id"];
                /** @description Records before this time. */
                before?: string;
                cursor?: string;
                /** @description Records at or after this time. */
                from?: string;
                limit?: number;
                outcome?: components["schemas"]["AuditOutcome"];
                target_tenant_id?: components["schemas"]["Id"];
            };
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of records. */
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
    revealPlatformAuditSourceIp: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                audit_event_id: components["parameters"]["AuditEventIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RevealRequest"];
            };
        };
        responses: {
            /** @description The full source address. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RevealedSourceAddress"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    listSecurityEvents: {
        parameters: {
            query: {
                action?: components["schemas"]["SecurityEventAction"];
                /** @description Events before this time; at most 31 days after `from`. */
                before: string;
                cursor?: string;
                /** @description Events at or after this time. */
                from: string;
                limit?: number;
                outcome?: components["schemas"]["SecurityEventOutcome"];
                /** @description A masked prefix in CIDR notation, for example `203.0.113.0/24` or `2001:db8:1234::/48`. */
                source_prefix?: string;
            };
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of events. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SecurityEventList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    revealSecurityEventSourceIp: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                security_event_id: components["parameters"]["SecurityEventIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RevealRequest"];
            };
        };
        responses: {
            /** @description The full source address. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RevealedSourceAddress"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            500: components["responses"]["InternalError"];
        };
    };
    listSenderIdQueue: {
        parameters: {
            query?: {
                cursor?: string;
                limit?: number;
            };
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of pending requests. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdQueue"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    listSenderIdSharing: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The authorizations. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdSharingList"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            500: components["responses"]["InternalError"];
        };
    };
    recordSenderIdSharing: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SenderIdSharingRecordRequest"];
            };
        };
        responses: {
            /** @description The recorded change. */
            201: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdSharingOperationResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    abandonSenderIdSharing: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                authorization_id: components["parameters"]["SharingAuthorizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReasonRequest"];
            };
        };
        responses: {
            /** @description The recorded change. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdSharingAbandonResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    endSenderIdSharing: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                authorization_id: components["parameters"]["SharingAuthorizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SenderIdSharingEndRequest"];
            };
        };
        responses: {
            /** @description The recorded change. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdSharingOperationResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    renewSenderIdSharing: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path: {
                authorization_id: components["parameters"]["SharingAuthorizationIdPath"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SenderIdSharingRenewRequest"];
            };
        };
        responses: {
            /** @description The recorded change. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderIdSharingOperationResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    getSession: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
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
            500: components["responses"]["InternalError"];
        };
    };
    signIn: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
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
            /** @description Password accepted; a pre-MFA session was started. */
            201: {
                headers: {
                    "Set-Cookie": components["headers"]["SessionCookie"];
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
            429: components["responses"]["TooManyAttempts"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    signOut: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Signed out. The response clears the cookie. */
            204: {
                headers: {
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
    startMfaEnrolment: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The secret to add to an authenticator application. */
            201: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TotpEnrolment"];
                };
            };
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["Conflict"];
            500: components["responses"]["InternalError"];
        };
    };
    confirmMfaEnrolment: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TotpCodeRequest"];
            };
        };
        responses: {
            /** @description Enrolled and signed in. */
            200: {
                headers: {
                    "Set-Cookie": components["headers"]["SessionCookie"];
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["EnrolmentResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["InvalidCredentials"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["Conflict"];
            429: components["responses"]["TooManyAttempts"];
            500: components["responses"]["InternalError"];
        };
    };
    completeSignIn: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SecondFactorRequest"];
            };
        };
        responses: {
            /** @description Signed in. */
            200: {
                headers: {
                    "Set-Cookie": components["headers"]["SessionCookie"];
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
            429: components["responses"]["TooManyAttempts"];
            500: components["responses"]["InternalError"];
        };
    };
    stepUp: {
        parameters: {
            query?: never;
            header: {
                /** @description The `csrf_token` of the current session. A missing or wrong token receives `403 csrf-token-invalid`. */
                "X-CSRF-Token": components["parameters"]["CsrfToken"];
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TotpCodeRequest"];
            };
        };
        responses: {
            /** @description The window is open. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["StepUpResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthenticated"];
            403: components["responses"]["Forbidden"];
            422: components["responses"]["InvalidCode"];
            429: components["responses"]["TooManyAttempts"];
            500: components["responses"]["InternalError"];
        };
    };
    completeSetup: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CompleteSetupRequest"];
            };
        };
        responses: {
            /** @description The account is active. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecoveryCodes"];
                };
            };
            400: components["responses"]["BadRequest"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["SetupLinkInvalid"];
            422: components["responses"]["InvalidCode"];
            429: components["responses"]["TooManyAttempts"];
            500: components["responses"]["InternalError"];
            503: components["responses"]["ServiceBusy"];
        };
    };
    startSetup: {
        parameters: {
            query?: never;
            header?: {
                /** @description Optional correlation identifier, handled as in the public API. */
                "X-Request-ID"?: components["parameters"]["RequestId"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetupTokenRequest"];
            };
        };
        responses: {
            /** @description The account and the secret to enrol. */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["XRequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SetupStart"];
                };
            };
            400: components["responses"]["BadRequest"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["SetupLinkInvalid"];
            500: components["responses"]["InternalError"];
        };
    };
}
