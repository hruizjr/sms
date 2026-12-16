// Contract tests for contracts/openapi/portal-api-v1.yaml (Phase 4 Group 3; owner decisions G3-1 to
// G3-6; Group 6: audit log, API key last use, sign-in rate limit). Redocly checks validity and style; these tests check the security rules of the portal API
// and that it stays consistent with the public API. They read the bundled specifications, so run
// `pnpm run bundle` first (`pnpm run check` does both). Standard library only (node:test).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const root = new URL('..', import.meta.url);
function load(name) {
  const path = fileURLToPath(new URL(`build/${name}.json`, root));
  if (!existsSync(path)) {
    throw new Error(`${path} not found: run "pnpm run bundle" first (or "pnpm run check")`);
  }
  return JSON.parse(readFileSync(path, 'utf8'));
}
const spec = load('portal-api-v1');
const publicSpec = load('public-api-v1');

const METHODS = ['get', 'put', 'post', 'delete', 'patch'];
function operations() {
  const ops = [];
  for (const [path, item] of Object.entries(spec.paths)) {
    for (const method of METHODS) {
      if (item[method]) ops.push({ path, method, op: item[method], id: `${method.toUpperCase()} ${path}` });
    }
  }
  return ops;
}
function resolve(node) {
  let n = node;
  while (n && n.$ref) {
    n = n.$ref.replace(/^#\//, '').split('/').reduce((acc, key) => acc[key], spec);
  }
  return n;
}
function headerParams(op) {
  return (op.parameters ?? []).map(resolve).filter((p) => p.in === 'header');
}
const isSignIn = ({ path, method }) => path === '/portal/v1/session' && method === 'post';

test('every path is under /portal/v1 and none is a public API path', () => {
  for (const path of Object.keys(spec.paths)) {
    assert.match(path, /^\/portal\/v1\//, path);
  }
});

test('the session cookie authenticates every operation except sign-in', () => {
  assert.deepEqual(spec.security, [{ portal_session: [] }]);
  const scheme = spec.components.securitySchemes.portal_session;
  assert.equal(scheme.type, 'apiKey');
  assert.equal(scheme.in, 'cookie');
  assert.equal(scheme.name, '__Host-sms_session');
  for (const o of operations()) {
    if (isSignIn(o)) {
      assert.deepEqual(o.op.security, [], 'sign-in must not require a session');
    } else {
      assert.equal(o.op.security, undefined, `${o.id} must use the global session security`);
      assert.ok(o.op.responses['401'], `${o.id} must document 401`);
    }
  }
});

test('every state-changing operation except sign-in requires the CSRF token header', () => {
  for (const o of operations()) {
    const csrf = headerParams(o.op).find((p) => p.name === 'X-CSRF-Token');
    if (o.method === 'get' || isSignIn(o)) {
      assert.equal(csrf, undefined, `${o.id} must not require a CSRF token`);
    } else {
      assert.ok(csrf?.required, `${o.id} must require X-CSRF-Token`);
      assert.ok(o.op.responses['403'], `${o.id} must document 403 for a missing CSRF token`);
    }
  }
});

test('message submission requires an Idempotency-Key, like the public API', () => {
  const create = spec.paths['/portal/v1/messages'].post;
  const key = headerParams(create).find((p) => p.name === 'Idempotency-Key');
  assert.ok(key?.required);
  const publicKey = resolve.call(null, publicSpec.components.parameters.IdempotencyKey);
  assert.equal(key.schema.pattern, publicKey.schema.pattern);
});

test('every operation except the session declares the permission it requires', () => {
  for (const o of operations()) {
    if (o.path === '/portal/v1/session') continue;
    const want = o.path.startsWith('/portal/v1/api-keys')
      ? 'api_keys:manage'
      : o.path.startsWith('/portal/v1/audit-events')
        ? 'audit_log:read'
        : o.path === '/portal/v1/usage'
        ? 'usage:read'
        : o.path.startsWith('/portal/v1/billing')
        ? 'billing:read'
        : o.path.startsWith('/portal/v1/webhook-endpoints')
        ? 'webhooks:manage'
        : o.path === '/portal/v1/opt-outs/{opt_out_id}' && o.method === 'delete'
        ? 'opt_outs:remove'
        : o.path.startsWith('/portal/v1/sender-id-') && o.method === 'get'
        ? 'sender_ids:read'
        : o.path.startsWith('/portal/v1/sender-id-')
        ? 'sender_ids:request'
        : o.method === 'get'
        ? 'messages:read'
        : 'messages:send';
    assert.equal(o.op['x-required-permission'], want, o.id);
  }
});

test('API key scopes are exactly the public API permissions', () => {
  const publicPermissions = new Set();
  for (const item of Object.values(publicSpec.paths)) {
    for (const method of METHODS) {
      const permission = item[method]?.['x-required-permission'];
      if (permission) publicPermissions.add(permission);
    }
  }
  assert.deepEqual([...spec.components.schemas.ApiKeyScope.enum].sort(), [...publicPermissions].sort());
});

test('API key metadata never contains a secret; only the create response returns the key, uncached', () => {
  const properties = Object.keys(spec.components.schemas.ApiKey.properties);
  for (const name of properties) {
    assert.doesNotMatch(name, /secret|hash|^key$|token|tenant/, `ApiKey property ${name}`);
  }
  assert.equal(spec.components.schemas.ApiKeyList.properties.data.items.$ref, '#/components/schemas/ApiKey');
  const keyBearing = Object.entries(spec.components.schemas)
    .filter(([, schema]) => schema.properties?.key !== undefined)
    .map(([name]) => name);
  assert.deepEqual(keyBearing, ['ApiKeyCreated']);
  const created = spec.paths['/portal/v1/api-keys'].post.responses['201'];
  assert.equal(created.content['application/json'].schema.$ref, '#/components/schemas/ApiKeyCreated');
  assert.deepEqual(created.headers['Cache-Control'].schema.enum, ['no-store']);
});

test('creating an API key requires re-authentication with the current password', () => {
  const request = spec.components.schemas.ApiKeyCreateRequest;
  assert.ok(request.required.includes('current_password'));
  assert.equal(request.properties.current_password.writeOnly, true);
  assert.equal(request.properties.current_password.format, 'password');
  assert.ok(spec.paths['/portal/v1/api-keys'].post.responses['403']);
  for (const name of ['ApiKey', 'ApiKeyCreated', 'Session']) {
    assert.ok(!JSON.stringify(spec.components.schemas[name]).includes('password'), `${name} must not contain a password`);
  }
});

test('no request lets the browser choose a tenant', () => {
  for (const o of operations()) {
    for (const p of (o.op.parameters ?? []).map(resolve)) {
      assert.doesNotMatch(p.name, /tenant|account|organization/i, `${o.id} parameter ${p.name}`);
    }
    const schema = resolve(o.op.requestBody?.content?.['application/json']?.schema);
    if (schema) {
      assert.equal(schema.additionalProperties, false, `${o.id} request body must be closed`);
      for (const name of Object.keys(schema.properties)) {
        assert.doesNotMatch(name, /tenant|account|organization/i, `${o.id} body field ${name}`);
      }
    }
  }
});

test('statuses, categories and encodings match the public API', () => {
  for (const name of ['MessageStatus', 'StatusCategory']) {
    assert.deepEqual(spec.components.schemas[name].enum, publicSpec.components.schemas[name].enum, name);
  }
  assert.deepEqual(spec.components.schemas.Encoding.enum, publicSpec.components.schemas.Encoding.enum);
  assert.equal(publicSpec.components.schemas.Message.properties.encoding.$ref, '#/components/schemas/Encoding');
});

test('responses never contain the message text or provider identifiers', () => {
  for (const name of ['Message', 'MessageDetail', 'StatusChange']) {
    const text = JSON.stringify(spec.components.schemas[name]);
    for (const forbidden of ['"body"', 'provider_message', 'provider_id', 'password']) {
      assert.ok(!text.includes(forbidden), `${name} must not contain ${forbidden}`);
    }
  }
});

test('the audit log is read-only and never contains secrets, credentials or message text', () => {
  const item = spec.paths['/portal/v1/audit-events'];
  assert.deepEqual(Object.keys(item).filter((k) => METHODS.includes(k)), ['get']);
  assert.equal(item.get['x-required-permission'], 'audit_log:read');
  assert.ok(item.get.responses['403']);
  const names = ['AuditEvent', 'AuditParty', 'AuditDetails'].flatMap((name) =>
    Object.keys(spec.components.schemas[name].properties),
  );
  for (const name of names) {
    assert.doesNotMatch(name, /password|secret|hash|token|authorization|cookie|^key$|body|text|tenant/i, `audit field ${name}`);
  }
  assert.equal(spec.components.schemas.AuditDetails.additionalProperties, false);
  // Only owners hold audit_log:read, as for API key management.
  assert.ok(spec.components.schemas.Permission.enum.includes('audit_log:read'));
});

test('sign-in declares the per-source rate limit with Retry-After', () => {
  const tooMany = resolve(spec.paths['/portal/v1/session'].post.responses['429']);
  assert.ok(tooMany, 'POST /portal/v1/session must declare 429');
  assert.ok(resolve(tooMany.headers['Retry-After']), '429 must declare Retry-After');
  assert.match(tooMany.content['application/problem+json'].example.type, /too-many-sign-in-attempts$/);
});

test('an account lock is recorded with the outcome enforced, not success', () => {
  const outcome = spec.components.schemas.AuditOutcome;
  assert.deepEqual(outcome.enum, ['success', 'failure', 'denied', 'enforced']);
  assert.match(outcome.description, /`enforced`[^]*`portal\.account_locked`/);
});

test('the audit log does not claim tamper-proof storage', () => {
  const text = JSON.stringify(spec);
  assert.doesNotMatch(text, /cannot be changed or deleted/i);
  assert.doesNotMatch(text, /(?<!not )tamper-proof/i);
  assert.match(spec.info.description, /not tamper-proof storage: a database\s+superuser can still change or remove\s+records/);
});

test('password checks declare 503 service-busy with Retry-After', () => {
  for (const [path, method] of [['/portal/v1/session', 'post'], ['/portal/v1/api-keys', 'post']]) {
    const busy = resolve(spec.paths[path][method].responses['503']);
    assert.ok(busy, `${method.toUpperCase()} ${path} must declare 503`);
    assert.ok(resolve(busy.headers['Retry-After']), '503 must declare Retry-After');
    assert.match(busy.content['application/problem+json'].example.type, /service-busy$/);
  }
});

test('refused requests carry their deduplication interval; administration actions are listed', () => {
  const details = spec.components.schemas.AuditDetails.properties;
  assert.equal(details.dedup_interval_seconds.type, 'integer');
  for (const action of ['portal_user.create', 'portal_user.unlock', 'portal_user.sessions_revoke', 'sender_id.approve']) {
    assert.ok(spec.components.schemas.AuditAction.enum.includes(action), action);
  }
  assert.equal(details.sender_id.type, 'string');
  assert.equal(details.sender_id.maxLength, 32);
});

test('API keys report when they were last used, nullable', () => {
  const key = spec.components.schemas.ApiKey;
  assert.ok(key.required.includes('last_used_at'));
  assert.deepEqual(
    key.properties.last_used_at.oneOf.map((s) => s.type),
    ['string', 'null'],
  );
});

test('quota-exceeded distinguishes an exhausted quota from a message larger than a quota (G7-20)', () => {
  const reason = spec.components.schemas.Problem.properties.reason;
  assert.equal(reason.type, 'string');
  assert.match(reason.description, /`quota_exhausted`/);
  assert.match(reason.description, /`message_exceeds_quota`/);
  const tooMany = resolve(spec.paths['/portal/v1/messages'].post.responses['429']);
  const examples = tooMany.content['application/problem+json'].examples;
  assert.equal(examples.quotaExhausted.value.reason, 'quota_exhausted');
  assert.equal(examples.messageExceedsQuota.value.reason, 'message_exceeds_quota');
  assert.equal(examples.rateLimited.value.reason, undefined);
  assert.match(tooMany.description, /`message_exceeds_quota`[^]*`Retry-After` is \*\*absent\*\*/);
});

test('callback endpoints: the secret is returned only on create and rotation, uncached, after re-authentication', () => {
  const endpoint = spec.components.schemas.WebhookEndpoint;
  for (const name of Object.keys(endpoint.properties)) {
    assert.doesNotMatch(name, /^secret$|hash|ciphertext|token|tenant|password/, `WebhookEndpoint property ${name}`);
  }
  const secretBearing = Object.entries(spec.components.schemas)
    .filter(([, schema]) => schema.properties?.secret !== undefined)
    .map(([name]) => name);
  assert.deepEqual(secretBearing, ['WebhookEndpointWithSecret']);
  const create = spec.paths['/portal/v1/webhook-endpoints'].post;
  const rotate = spec.paths['/portal/v1/webhook-endpoints/{webhook_endpoint_id}/secret-rotations'].post;
  for (const [op, status] of [[create, '201'], [rotate, '200']]) {
    const response = op.responses[status];
    assert.equal(response.content['application/json'].schema.$ref, '#/components/schemas/WebhookEndpointWithSecret');
    assert.deepEqual(response.headers['Cache-Control'].schema.enum, ['no-store']);
    assert.ok(op.responses['403']);
    assert.ok(op.responses['503']);
  }
  for (const name of ['WebhookEndpointCreateRequest', 'WebhookSecretRotateRequest']) {
    const request = spec.components.schemas[name];
    assert.ok(request.required.includes('current_password'), name);
    assert.equal(request.properties.current_password.writeOnly, true, name);
  }
  assert.equal(spec.components.schemas.WebhookEndpointList.properties.data.maxItems, 5);
});

test('callback endpoint changes are audit actions with a webhook_endpoint target', () => {
  const actions = spec.components.schemas.AuditAction.enum;
  for (const action of ['create', 'update', 'delete', 'rotate_secret']) {
    assert.ok(actions.includes(`webhook_endpoint.${action}`), action);
  }
  assert.ok(spec.components.schemas.AuditParty.properties.type.enum.includes('webhook_endpoint'));
  assert.ok(spec.components.schemas.AuditDetails.properties.webhook_host);
  assert.ok(spec.components.schemas.Permission.enum.includes('webhooks:manage'));
});

test('billing: owners read the balance and ledger; amounts are 4-decimal strings; submissions can answer 402', () => {
  assert.ok(spec.components.schemas.Permission.enum.includes('billing:read'));
  for (const path of ['/portal/v1/billing', '/portal/v1/billing/entries']) {
    assert.deepEqual(Object.keys(spec.paths[path]), ['get'], path);
  }
  const money = spec.components.schemas.MoneyAmount;
  assert.equal(money.type, 'string');
  const pattern = new RegExp(money.pattern);
  for (const ok of ['0.0000', '12.3550', '-5.0000']) assert.ok(pattern.test(ok), ok);
  for (const bad of ['12.355', '12', '1e3', '12.35500', '']) assert.ok(!pattern.test(bad), bad);
  for (const name of ['MessageEstimate', 'BlastPreview']) {
    assert.ok(spec.components.schemas[name].required.includes('cost'), name);
    assert.equal(spec.components.schemas[name].properties.cost.$ref, '#/components/schemas/CostEstimate');
  }
  assert.deepEqual(spec.components.schemas.BillingEntryType.enum, ['top_up', 'adjustment', 'reservation', 'charge', 'release']);
  for (const path of ['/portal/v1/messages', '/portal/v1/blasts']) {
    assert.equal(spec.paths[path].post.responses['402'].$ref, '#/components/responses/InsufficientCredit', path);
  }
  const types = Object.values(spec.components.responses.InsufficientCredit.content['application/problem+json'].examples)
    .map((e) => e.value.type.split('/').pop());
  assert.deepEqual(types, ['insufficient-credit', 'rate-not-configured']);
  const actions = spec.components.schemas.AuditAction.enum;
  for (const action of ['billing.rate_set', 'billing.top_up', 'billing.adjust']) assert.ok(actions.includes(action), action);
  for (const field of ['billing_rate', 'previous_billing_rate', 'billing_amount']) {
    assert.equal(spec.components.schemas.AuditDetails.properties[field].$ref, '#/components/schemas/MoneyAmount', field);
  }
});

test('platform administrators appear as an unidentified platform_operator; organization lifecycle actions are listed (G8-70)', () => {
  assert.ok(spec.components.schemas.AuditParty.properties.type.enum.includes('platform_operator'));
  const actions = spec.components.schemas.AuditAction.enum;
  for (const action of ['create', 'activate', 'suspend', 'reactivate']) assert.ok(actions.includes(`tenant.${action}`), action);
});

test('sender ID requests (Phase 4 Group 8, pull request 8.5a, G8-65)', () => {
  const perms = spec.components.schemas.Permission.enum;
  assert.ok(perms.includes('sender_ids:read') && perms.includes('sender_ids:request'));
  // The audit log shows every sender ID action, the request target and the customer-facing reason only.
  const actions = spec.components.schemas.AuditAction.enum;
  for (const a of ['sender_id.request', 'sender_id.request_withdraw', 'sender_id.approve', 'sender_id.reject',
    'sender_id.suspend', 'sender_id.reinstate', 'sender_id.revoke', 'sender_id.finalize', 'sender_id.share',
    'sender_id.unshare']) {
    assert.ok(actions.includes(a), a);
  }
  // A shared sender ID says so, never which other organizations share it (TD-17, pull request 8.5b).
  const status = spec.components.schemas.SenderIdStatus;
  assert.ok(status.required.includes('shared'));
  assert.deepEqual(Object.keys(status.properties).filter((k) => /organi[sz]ation|tenant|member/.test(k)), []);
  assert.ok(spec.components.schemas.AuditParty.properties.type.enum.includes('sender_id_request'));
  const details = spec.components.schemas.AuditDetails.properties;
  assert.ok(details.customer_reason && details.finalized_messages);
  assert.equal(details.provisioning_reference, undefined, 'the provisioning reference is internal');
  // New requests follow M360's 11-character limit; listed sender IDs may be older and longer.
  const create = spec.components.schemas.SenderIdRequestCreate;
  assert.equal(create.properties.sender_id.maxLength, 11);
  assert.equal(create.additionalProperties, false);
  assert.deepEqual([...create.required].sort(), ['purpose', 'sender_id']);
  assert.equal(spec.components.schemas.SenderIdStatus.properties.sender_id.maxLength, 32);
  for (const [path, method] of [['/portal/v1/sender-id-requests', 'post'], ['/portal/v1/sender-id-requests/{request_id}/withdrawals', 'post']]) {
    const op = spec.paths[path][method];
    assert.ok(op.responses['409'], `${method} ${path} documents its conflicts`);
    assert.ok(headerParams(op).some((p) => p.name === 'X-CSRF-Token'), `${method} ${path} needs the CSRF token`);
  }
});
