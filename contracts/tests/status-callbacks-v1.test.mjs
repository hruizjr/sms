// Contract tests for contracts/openapi/status-callbacks-v1.yaml (Phase 4 Group 12, decision log §30).
//
// The status callbacks are signed, sent at least once and not ordered, never contain the message text, and
// carry the same status fields as the public API's message representation. They read the bundled
// specifications, so run `pnpm run bundle` first (`pnpm run check` does both). Standard library only.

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
const spec = bundle('status-callbacks-v1');
const publicSpec = bundle('public-api-v1');

function resolve(node) {
  let n = node;
  while (n && n.$ref) {
    const parts = n.$ref.replace(/^#\//, '').split('/').map((p) => p.replace(/~1/g, '/').replace(/~0/g, '~'));
    n = parts.reduce((acc, key) => acc[key], spec);
  }
  return n;
}
const flat = (text) => text.replace(/\s+/g, ' ');

test('the callbacks are the only content: no paths and no servers', () => {
  assert.equal(spec.paths, undefined);
  assert.deepEqual(Object.keys(spec.webhooks).sort(), ['message.status_changed', 'webhook.test']);
});

test('every callback is signed with the Standard Webhooks headers', () => {
  for (const [name, item] of Object.entries(spec.webhooks)) {
    const headers = item.post.parameters.map(resolve).filter((p) => p.in === 'header');
    assert.deepEqual(headers.map((h) => h.name).sort(), ['webhook-id', 'webhook-signature', 'webhook-timestamp'], name);
    for (const h of headers) assert.equal(h.required, true, `${name} ${h.name}`);
  }
  const d = flat(spec.webhooks['message.status_changed'].post.description);
  assert.match(d, /`\{webhook-id\}\.\{webhook-timestamp\}\.\{raw request body\}`/);
  assert.match(d, /HMAC-SHA256/);
  assert.match(d, /constant time/);
});

test('delivery is documented as at least once, unordered, retried for 24 hours, without promising exactly-once', () => {
  const d = flat(spec.info.description + ' ' + spec.webhooks['message.status_changed'].post.description);
  assert.match(d, /at least once and not ordered/i);
  assert.match(d, /deduplicate by `webhook-id`/i);
  assert.match(d, /24 hours after the event/);
  assert.match(d, /does not promise exactly-once/);
});

test('the status payload mirrors the public message fields and never contains the message text', () => {
  const data = spec.components.schemas.MessageStatusChangedEvent.properties.data;
  const message = publicSpec.components.schemas.Message.properties;
  for (const field of data.required) {
    const name = field === 'message_id' ? 'id' : field;
    assert.ok(message[name] !== undefined || field === 'blast_id', `payload field ${field} must exist on Message`);
  }
  assert.ok(!data.required.includes('body'));
  assert.equal(data.properties.body, undefined);
  assert.deepEqual(resolve(data.properties.status).enum, publicSpec.components.schemas.MessageStatus.enum);
});

test('a test event carries no data', () => {
  assert.equal(spec.components.schemas.WebhookTestEvent.properties.data.maxProperties, 0);
});
