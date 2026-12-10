import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { groupKey } from './TotpKey';
import { QrCode, qrPath } from './QrCode';

describe('QR code', () => {
  it('draws the code as one SVG path, without putting the value into the markup', () => {
    const hostile =
      'otpauth://totp/x?secret=ABC&issuer="><script>alert(1)</script><img src=x onerror=alert(1)>';
    const { container } = render(<QrCode value={hostile} label="QR code" />);
    const svg = container.querySelector('svg');
    expect(svg).not.toBeNull();
    expect(svg).toHaveAttribute('role', 'img');
    expect(svg).toHaveAccessibleName('QR code');
    const tags = [...(svg?.querySelectorAll('*') ?? [])].map((e) => e.tagName.toLowerCase());
    expect(new Set(tags)).toEqual(new Set(['rect', 'path']));
    expect(container.querySelector('script, img')).toBeNull();
    expect(container.innerHTML).not.toContain('script');
    expect(container.innerHTML).not.toContain('onerror');
    expect(svg?.querySelector('path')?.getAttribute('d')).toMatch(/^(M\d+ \d+h\d+v1h-\d+z)+$/);
  });

  it('is deterministic for a value', () => {
    expect(qrPath('otpauth://totp/a')).toEqual(qrPath('otpauth://totp/a'));
    expect(qrPath('otpauth://totp/a').path).not.toEqual(qrPath('otpauth://totp/b').path);
  });

  it('groups a key in fours for reading', () => {
    expect(groupKey('JBSWY3DPEHPK3PXP')).toBe('JBSW Y3DP EHPK 3PXP');
  });
});
