import { describe, expect, it } from 'vitest';
import { adminUser } from '../../test/fake-api';
import { actionsFor } from './actions';

describe('administrator actions by status', () => {
  it('offers only what the server allows', () => {
    expect(
      actionsFor(adminUser({ id: 'a', email: 'a@example.invalid', status: 'active' })),
    ).toEqual(['role-change', 'session-revocation', 'mfa-reset', 'credential-reset', 'disable']);
    expect(
      actionsFor(adminUser({ id: 'b', email: 'b@example.invalid', status: 'invited' })),
    ).toEqual(['role-change', 'credential-reset', 'invitation-revocation', 'disable']);
    expect(
      actionsFor(adminUser({ id: 'c', email: 'c@example.invalid', status: 'disabled' })),
    ).toEqual(['enable']);
  });
});
