/*
 * Reading a blast's recipients from what people paste or upload (decision log §28, G10-6).
 *
 * Accepted input: one number per line, or numbers separated by commas, semicolons or tabs; a CSV file
 * whose first column holds the numbers (other columns are ignored). In a file, a first line without any
 * digit is treated as a header and skipped (and the page says so); pasted text has no header. Numbers are sent as entered; the server normalizes the Philippine
 * local forms (09XXXXXXXXX, 639XXXXXXXXX), removes duplicates and refuses the blast if any entry is
 * invalid. Nothing here decides validity.
 */

/** The most entries a blast may contain, duplicates included (owner decision G10-3). */
export const MAX_RECIPIENTS = 100_000;

/** The largest recipient file read (well above 100,000 numbers with a few extra columns). */
export const MAX_FILE_BYTES = 3 * 1024 * 1024;

export type ParsedRecipients = {
  entries: string[];
  /** A first line that held no digit and was skipped. */
  skippedHeader: string | undefined;
};

/** Splits text into recipient entries. */
export function parseRecipients(text: string, form: 'pasted' | 'csv'): ParsedRecipients {
  const lines = text.replace(/^\uFEFF/, '').split(/\r\n|\n|\r/);
  let skippedHeader: string | undefined;
  const first = lines.findIndex((l) => l.trim() !== '');
  if (form === 'csv' && first >= 0 && !/\d/.test(lines[first] ?? '')) {
    skippedHeader = lines[first]?.trim();
    lines.splice(first, 1);
  }
  const entries: string[] = [];
  for (const line of lines) {
    if (form === 'csv') {
      const cell = firstCell(line).trim();
      if (cell !== '') entries.push(cell);
      continue;
    }
    for (const part of line.split(/[,;\t]/)) {
      const v = part.trim();
      if (v !== '') entries.push(v);
    }
  }
  return { entries, skippedHeader };
}

/** The first cell of a CSV line, with surrounding double quotes removed (RFC 4180 escaping). */
function firstCell(line: string): string {
  const trimmed = line.trimStart();
  if (trimmed.startsWith('"')) {
    let out = '';
    for (let i = 1; i < trimmed.length; i++) {
      const c = trimmed.charAt(i);
      if (c === '"') {
        if (trimmed[i + 1] === '"') {
          out += '"';
          i++;
          continue;
        }
        return out;
      }
      out += c;
    }
    return out;
  }
  const end = line.search(/[,;\t]/);
  return end < 0 ? line : line.slice(0, end);
}

/** "1 recipient" or "N recipients", with thousands separators. */
export function countText(n: number, one: string, many: string): string {
  return `${n.toLocaleString('en-PH')} ${n === 1 ? one : many}`;
}
