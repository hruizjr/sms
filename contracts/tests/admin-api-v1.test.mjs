// Contract tests for contracts/openapi/admin-api-v1.yaml (Phase 4 Group 8, pull request 8.1; decision log §25).
//
// The admin API is a separate application on its own origin: every operation declares its permission (DG-1.6),
// every state-changing operation of a session needs the CSRF token, step-up operations carry a reason, and no
// response repeats a password. They read the bundled specification, so run `pnpm run bundle` first
// (`pnpm run check` does both). Standard library only.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const root = new URL('..', import.meta.url);
function bundle(name) {
  const path = fileURLToPath(new URL(`build/${name}.json`, root));
  if (!existsSync(path)) throw new Error(`${path} not found: run "pnpm run bundle" first (or "pnpm run check")`);
  return JSON.parse(readFileSync(path, 'utf8'));
}
const spec = bundle('admin-api-v1');
const portal = bundle('portal-api-v1');
const publicApi = bundle('public-api-v1');

function resolve(node) {
  let n = node;
  while (n && n.$ref) {
    const parts = n.$ref.replace(/^#\//, '').split('/').map((p) => p.replace(/~1/g, '/').replace(/~0/g, '~'));
    n = parts.reduce((acc, key) => acc[key], spec);
  }
  return n;
}

const methods = ['get', 'post', 'put', 'patch', 'delete'];
const operations = [];
for (const [path, item] of Object.entries(spec.paths)) {
  for (const method of methods) {
    if (item[method]) operations.push({ path, method, op: item[method] });
  }
}
const permissions = spec.components.schemas.AdminPermission.enum;

test('every path is under /admin/v1, and no path is shared with the client APIs', () => {
  for (const { path } of operations) assert.match(path, /^\/admin\/v1\//);
  for (const other of [portal, publicApi]) {
    for (const path of Object.keys(other.paths)) assert.ok(!path.startsWith('/admin'), path);
  }
});

test('every operation declares a known permission and session stage', () => {
  for (const { path, method, op } of operations) {
    const p = op['x-required-permission'];
    assert.ok(p === 'public' || p === 'self' || permissions.includes(p), `${method} ${path}: ${p}`);
    const stage = op['x-session-stage'];
    assert.ok(stage === undefined || stage === 'any' || stage === 'pre_mfa', `${method} ${path}: stage ${stage}`);
    if (p === 'public') {
      assert.deepEqual(op.security, [], `${method} ${path}: a public operation needs no session`);
    } else {
      assert.equal(op.security, undefined, `${method} ${path}: uses the global session security`);
    }
  }
  assert.deepEqual(spec.security, [{ admin_session: [] }]);
  const scheme = spec.components.securitySchemes.admin_session;
  assert.equal(scheme.type, 'apiKey');
  assert.equal(scheme.in, 'cookie');
  assert.equal(scheme.name, '__Host-sms_admin_session');
});

test('every state-changing operation of a session requires the CSRF token', () => {
  for (const { path, method, op } of operations) {
    const names = (op.parameters ?? []).map(resolve).filter((x) => x.in === 'header').map((x) => x.name);
    const unsafe = method !== 'get';
    const needs = unsafe && op['x-required-permission'] !== 'public';
    assert.equal(names.includes('X-CSRF-Token'), needs, `${method} ${path}`);
  }
});

test('every step-up operation needs a reason of 10 to 500 characters and documents step-up-required', () => {
  const stepUp = operations.filter(({ op }) => op['x-step-up-required'] === true);
  assert.equal(stepUp.length, 29); // 8.5b added record, renew, end and abandon (sender ID sharing)
  for (const { path, method, op } of stepUp) {
    const schema = resolve(op.requestBody.content['application/json'].schema);
    // A source-address reveal's reason is its investigation justification (G8-76, DG-5.2).
    const field = path.endsWith('/source-ip') ? 'justification' : 'reason';
    assert.ok(schema.required.includes(field), `${method} ${path}`);
    const reason = resolve(schema.properties[field]);
    assert.equal(reason.minLength, 10);
    assert.equal(reason.maxLength, 500);
    assert.ok(op.responses['403'], `${method} ${path}: 403 documented`);
  }
});

test('no response contains a password, and secrets appear only where they are issued once', () => {
  const issued = new Set(['TotpEnrolment', 'RecoveryCodes', 'SetupLink', 'EnrolmentResult', 'Invitation', 'Session']);
  for (const [name, schema] of Object.entries(spec.components.schemas)) {
    const props = Object.keys(schema.properties ?? {});
    if (name.endsWith('Request')) continue;
    assert.ok(!props.some((p) => /password/.test(p)), `${name} returns a password field`);
    if (!issued.has(name)) {
      assert.ok(!props.some((p) => /secret|token|recovery_codes/.test(p)), `${name}: ${props}`);
    }
  }
});

test('audit records show masked source addresses only (G8-76)', () => {
  const ip = spec.components.schemas.AuditEvent.properties.source_ip;
  assert.match(ip.description, /Masked \(IPv4 \/24, IPv6 \/48\)/);
});

test('security events: a required time range, capped pages, masked addresses, no export (DG-5, G8-76, TD-12, TD-13)', () => {
  const list = spec.paths['/admin/v1/security-events'].get;
  assert.equal(list['x-required-permission'], 'security_events:read');
  const params = Object.fromEntries((list.parameters ?? []).map(resolve).map((p) => [p.name, p]));
  assert.equal(params.from.required, true);
  assert.equal(params.before.required, true);
  assert.equal(params.limit.schema.maximum, 100);
  assert.ok(params.source_prefix, 'masked-prefix filter');
  assert.ok(!params.source_ip, 'no exact-address search (TD-12)');
  const event = spec.components.schemas.SecurityEvent.properties;
  assert.ok(!('source_ip' in event), 'a security event never carries a full address');
  assert.match(event.source_ip_masked.description, /Masked \(IPv4 \/24, IPv6 \/48\)/);
  assert.match(event.user_agent.description, /512/);
  // Only the list and the reveal: no export or bulk download of security events.
  const ops = operations.filter(({ path }) => path.startsWith('/admin/v1/security-events'));
  assert.deepEqual(ops.map(({ method, path }) => `${method} ${path}`).sort(), [
    'get /admin/v1/security-events',
    'post /admin/v1/security-events/{security_event_id}/source-ip',
  ]);
});

test('source-address reveals: their own permission, fresh MFA, and one record at a time (TD-11, TD-14)', () => {
  const reveals = {
    '/admin/v1/security-events/{security_event_id}/source-ip': 'security_events:reveal_source_ip',
    '/admin/v1/platform-audit-events/{audit_event_id}/source-ip': 'platform_audit:reveal_source_ip',
  };
  for (const [path, permission] of Object.entries(reveals)) {
    const op = spec.paths[path].post;
    assert.equal(op['x-required-permission'], permission, path);
    assert.equal(op['x-step-up-required'], true, path);
    const result = resolve(op.responses['200'].content['application/json'].schema);
    assert.deepEqual(Object.keys(result.properties), ['source_ip'], path);
    assert.ok(op.responses['404'], `${path}: 404 documented`);
  }
  for (const action of ['security_events.list', 'security_events.reveal_source_ip', 'platform_audit.reveal_source_ip']) {
    assert.ok(spec.components.schemas.AuditAction.enum.includes(action), action);
  }
});

test('sender ID sharing: Super Admin changes with fresh MFA, documented terms, no other organization exposed (TD-3, TD-17)', () => {
  const base = '/admin/v1/sender-id-sharing-authorizations';
  assert.equal(spec.paths[base].get['x-required-permission'], 'sender_ids:read');
  const changes = operations.filter(({ path, method }) => method === 'post' && path.startsWith(base));
  assert.deepEqual(changes.map(({ path }) => path.split('/').pop()).sort(),
    ['abandon', 'end', 'renew', 'sender-id-sharing-authorizations']);
  for (const { path, op } of changes) {
    assert.equal(op['x-required-permission'], 'sender_ids:authorize_sharing', path);
    assert.equal(op['x-step-up-required'], true, path);
    for (const status of ['400', '409']) assert.ok(op.responses[status], `${path}: ${status} documented`);
  }
  const terms = spec.components.schemas.SenderIdSharingTerms;
  for (const field of ['document_reference', 'approval_party', 'approval_reference', 'customer_note']) {
    assert.ok(terms.required.includes(field), field);
  }
  assert.ok(!terms.required.includes('expires_at'), 'the expiry is optional (TD-3)');
  const members = spec.components.schemas.SharingOrganizationIds;
  assert.equal(members.minItems, 2);
  assert.equal(members.maxItems, 50);
  assert.ok(spec.components.schemas.SenderIdSharingEndRequest.properties.customer_reason);
  for (const action of ['sender_id_sharing.record', 'sender_id_sharing.renew', 'sender_id_sharing.end',
    'sender_id_sharing.abandon', 'sender_id_sharing.expire']) {
    assert.ok(spec.components.schemas.AuditAction.enum.includes(action), action);
  }
});

test('sender IDs: the queue reads pending requests, decisions need approve and fresh MFA (G8-25, G8-62, DG-10)', () => {
  const queue = spec.paths['/admin/v1/sender-id-requests'].get;
  assert.equal(queue['x-required-permission'], 'sender_ids:read');
  assert.match(queue.description, /sms_admin_review/);
  const view = spec.paths['/admin/v1/organizations/{organization_id}/sender-ids'].get;
  assert.equal(view['x-required-permission'], 'sender_ids:read');
  const decisions = operations.filter(({ path, method }) => method === 'post' && /sender-id(?!-sharing)/.test(path));
  assert.deepEqual(decisions.map(({ path }) => path.split('/').pop()).sort(),
    ['approve', 'reinstate', 'reject', 'revoke', 'suspend']);
  for (const { path, op } of decisions) {
    assert.equal(op['x-required-permission'], 'sender_ids:approve', path);
    assert.equal(op['x-step-up-required'], true, path);
    for (const status of ['409', '503']) assert.ok(op.responses[status], `${path}: ${status} documented`);
  }
  const approval = spec.components.schemas.SenderIdApprovalRequest;
  assert.ok(approval.required.includes('provisioning_reference'), 'an approval records M360 provisioning (R7)');
  assert.ok(spec.components.schemas.SenderIdRejectionRequest.required.includes('customer_reason'));
  // No upload or document endpoint (G8-25).
  assert.ok(!operations.some(({ path }) => /document|upload/.test(path)));
  for (const action of ['sender_id_requests.list', 'sender_id.approve', 'sender_id.reject', 'sender_id.suspend',
    'sender_id.reinstate', 'sender_id.revoke']) {
    assert.ok(spec.components.schemas.AuditAction.enum.includes(action), action);
  }
});
