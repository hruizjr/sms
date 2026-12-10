import { useMemo } from 'react';
import { encode } from 'uqr';

/**
 * The QR code of an otpauth:// URI (G8-30, G8-50), drawn as SVG elements by React from uqr's module
 * matrix: no HTML string, no dangerouslySetInnerHTML, no data: or blob: image, so the Content Security
 * Policy is unchanged. Each run of dark modules in a row becomes one rectangle of a single path.
 */
export function QrCode({ value, label }: { value: string; label: string }) {
  const { size, path } = useMemo(() => qrPath(value), [value]);
  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`0 0 ${String(size)} ${String(size)}`}
      shapeRendering="crispEdges"
      className="size-48 shrink-0 rounded-control border border-border bg-surface"
    >
      <rect width={size} height={size} className="fill-surface" />
      <path d={path} className="fill-text" />
    </svg>
  );
}

/**
 * The size (in modules, with the quiet zone) and the SVG path of value's QR code: error correction
 * level M, a quiet zone of four modules (ISO/IEC 18004).
 */
export function qrPath(value: string): { size: number; path: string } {
  const { size, data } = encode(value, { ecc: 'M', border: 4 });
  const parts: string[] = [];
  data.forEach((row, y) => {
    let x = 0;
    while (x < row.length) {
      if (row[x] !== true) {
        x++;
        continue;
      }
      const start = x;
      while (row[x] === true) x++;
      parts.push(`M${String(start)} ${String(y)}h${String(x - start)}v1h-${String(x - start)}z`);
    }
  });
  return { size, path: parts.join('') };
}
