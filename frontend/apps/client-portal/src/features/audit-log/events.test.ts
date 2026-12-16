import { describe, expect, it } from 'vitest';
import { auditEventFixture } from '../../test/fake-api';
import { actorText, eventSummary, eventTitle, targetText } from './events';

describe('opt-out audit events', () => {
  it('describes an addition by an API key with a count, never a full number', () => {
    const event = auditEventFixture({
      action: 'opt_out.add',
      actor: { type: 'api_key', id: '0d4sz1q7x6n2a8kmr5vbt3hc9w', email: null },
      target: null,
      details: { opt_out_count: 25 },
    });
    expect(eventTitle(event)).toBe('Added to the opt-out list');
    expect(eventSummary(event)).toBe('25 numbers');
    expect(actorText(event)).toBe('API key …vbt3hc9w');
  });

  it('shows the masked number of a single removal', () => {
    const event = auditEventFixture({
      action: 'opt_out.remove',
      target: null,
      details: { opt_out_count: 1, phone_number_masked: '+63900****001' },
    });
    expect(eventTitle(event)).toBe('Removed from the opt-out list');
    expect(eventSummary(event)).toBe('+63900****001');
    expect(actorText(event)).toBe('owner@example.invalid');
  });
});

describe('callback endpoint audit events', () => {
  it('shows the endpoint’s host and state, never its path', () => {
    const event = auditEventFixture({
      action: 'webhook_endpoint.update',
      target: { type: 'webhook_endpoint', id: 'whep_068FQ0JZ8X1Q2T7N5M4K3J2H1G', email: null },
      details: { webhook_host: 'hooks.example.com', webhook_enabled: false },
    });
    expect(eventTitle(event)).toBe('Callback endpoint changed');
    expect(eventSummary(event)).toBe('hooks.example.com · disabled');
    expect(targetText(event)).toBe('Callback endpoint hooks.example.com');
  });

  it('describes a refused secret replacement', () => {
    const event = auditEventFixture({
      action: 'webhook_endpoint.rotate_secret',
      outcome: 'failure',
      target: null,
      details: { reason: 'invalid_password' },
    });
    expect(eventTitle(event)).toBe('Callback secret replacement failed');
    expect(eventSummary(event)).toBe('The password was wrong');
  });
});

describe('billing audit events', () => {
  it('shows a rate change with the previous rate', () => {
    const event = auditEventFixture({
      action: 'billing.rate_set',
      target: null,
      details: { billing_rate: '0.3500', previous_billing_rate: '0.3000', via: 'smsctl' },
    });
    expect(eventTitle(event)).toBe('Rate per SMS segment set');
    expect(eventSummary(event)).toBe('₱0.3500 per segment (was ₱0.3000)');
  });

  it('shows a top-up with its reference and an adjustment with its reason', () => {
    const topUp = auditEventFixture({
      action: 'billing.top_up',
      target: null,
      details: { billing_amount: '1500.0000', billing_reference: 'INV-2026-001' },
    });
    expect(eventTitle(topUp)).toBe('Credit added');
    expect(eventSummary(topUp)).toBe('₱1,500.0000 · reference INV-2026-001');

    const adjust = auditEventFixture({
      action: 'billing.adjust',
      target: null,
      details: { billing_amount: '-5.0000', billing_reason: 'duplicate top-up' },
    });
    expect(eventTitle(adjust)).toBe('Balance adjusted');
    expect(eventSummary(adjust)).toBe('−₱5.0000 · duplicate top-up');
  });
});

describe('organization lifecycle audit events', () => {
  it('shows a platform administrator without identifying them (G8-70)', () => {
    const event = auditEventFixture({
      action: 'tenant.suspend',
      actor: { type: 'platform_operator', id: null, email: null },
      target: null,
      details: {},
    });
    expect(eventTitle(event)).toBe('Organization suspended');
    expect(actorText(event)).toBe('Platform administrator');
    expect(eventSummary(event)).toBe('');
  });
});

describe('sender ID sharing audit events', () => {
  it('shows a sharing with the note for customers, never other organizations', () => {
    const event = auditEventFixture({
      action: 'sender_id.share',
      actor: { type: 'platform_operator', id: null, email: null },
      target: null,
      details: { sender_id: 'BRAND', customer_reason: 'Shared under the group authorization.' },
    });
    expect(eventTitle(event)).toBe('Sender ID shared under an authorization');
    expect(actorText(event)).toBe('Platform administrator');
    expect(eventSummary(event)).toBe('BRAND · Shared under the group authorization.');
  });

  it('shows the end of a sharing', () => {
    const event = auditEventFixture({
      action: 'sender_id.unshare',
      actor: { type: 'platform_operator', id: null, email: null },
      target: null,
      details: { sender_id: 'BRAND' },
    });
    expect(eventTitle(event)).toBe('Sender ID sharing ended');
    expect(eventSummary(event)).toBe('BRAND');
  });
});
