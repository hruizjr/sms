import { describe, expect, it } from 'vitest';
import viteConfig from '../vite.config.ts';
import { DEV_ADMIN_PROXY, DEV_ADMIN_TARGET } from './dev-proxy';

describe('development proxy', () => {
  it('forwards only /healthz, /readyz and the admin API to the local admin process', () => {
    expect(Object.keys(DEV_ADMIN_PROXY).sort()).toEqual(['/admin/v1/', '/healthz', '/readyz']);
    for (const options of Object.values(DEV_ADMIN_PROXY)) {
      expect(options.target).toBe('http://127.0.0.1:8081');
    }
    expect(DEV_ADMIN_TARGET).toBe('http://127.0.0.1:8081');
  });

  it('is used by the development server on port 5174 only, not by preview', () => {
    expect(viteConfig.server?.proxy).toBe(DEV_ADMIN_PROXY);
    expect(viteConfig.server?.port).toBe(5174);
    expect(viteConfig.server?.host).toBe('127.0.0.1'); // the default ADMIN_ORIGIN
    expect(viteConfig.preview?.proxy).toEqual({});
  });

  it('never proxies the application’s own pages (Vite matches keys as path prefixes)', () => {
    const keys = Object.keys(DEV_ADMIN_PROXY);
    for (const page of ['/', '/administrators', '/account', '/setup', '/admin', '/adminx']) {
      expect(keys.some((key) => page.startsWith(key))).toBe(false);
    }
    expect(keys.some((key) => '/admin/v1/session'.startsWith(key))).toBe(true);
  });

  it('proxies neither the client portal API nor the public API', () => {
    const paths = Object.keys(viteConfig.server?.proxy ?? {});
    expect(paths.some((path) => path.startsWith('/v1') || path.startsWith('/portal'))).toBe(false);
  });
});
