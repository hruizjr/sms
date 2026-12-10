import { describe, expect, it } from 'vitest';
import { auditEventFixture } from '../../test/fake-api';
import { actorText, eventSummary, eventTitle } from './events';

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
