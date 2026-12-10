import { describe, expect, it } from 'vitest';
import { characterCount } from './text';

describe('characterCount', () => {
  it('counts code points like the server', () => {
    expect(characterCount('')).toBe(0);
    expect(characterCount('abc')).toBe(3);
    expect(characterCount('ñandú')).toBe(5);
    expect(characterCount('😀😀')).toBe(2);
    expect(characterCount('\ud800x')).toBe(2); // a lone surrogate counts once
  });
});
