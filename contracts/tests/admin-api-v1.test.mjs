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
  assert.equal(stepUp.length, 10);
  for (const { path, method, op } of stepUp) {
    const schema = resolve(op.requestBody.content['application/json'].schema);
    assert.ok(schema.required.includes('reason'), `${method} ${path}`);
    const reason = resolve(schema.properties.reason);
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
