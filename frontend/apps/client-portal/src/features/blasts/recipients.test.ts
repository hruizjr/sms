import { describe, expect, it } from 'vitest';
import { countText, parseRecipients } from './recipients';

describe('parseRecipients', () => {
  it('splits pasted numbers on lines, commas, semicolons and tabs', () => {
    expect(
      parseRecipients('+639000000001\n09000000002, 639000000003;\t+639000000004\r\n\n  ', 'pasted'),
    ).toEqual({
      entries: ['+639000000001', '09000000002', '639000000003', '+639000000004'],
      skippedHeader: undefined,
    });
  });

  it('keeps an invalid first pasted line for the server to report', () => {
    expect(parseRecipients('phone\n+639000000001', 'pasted').entries).toEqual([
      'phone',
      '+639000000001',
    ]);
  });

  it('reads the first column of a CSV file and skips a header row', () => {
    const csv = '﻿phone,name\r\n+639000000001,Ana\r\n"0900 000 0002","Cruz, B"\r\n;x\n';
    expect(parseRecipients(csv, 'csv')).toEqual({
      entries: ['+639000000001', '0900 000 0002'],
      skippedHeader: 'phone,name',
    });
  });

  it('unescapes quoted CSV cells', () => {
    expect(parseRecipients('"+63""9""",x', 'csv').entries).toEqual(['+63"9"']);
  });
});

describe('countText', () => {
  it('uses the singular for one and thousands separators', () => {
    expect(countText(1, 'entry', 'entries')).toBe('1 entry');
    expect(countText(100000, 'entry', 'entries')).toBe('100,000 entries');
  });
});
