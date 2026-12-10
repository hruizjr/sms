import type { ProxyOptions } from 'vite';

/**
 * Development-server proxy to the local admin process (DG-9.1, G8-20).
 *
 * The Vite dev server (port 5174) forwards exactly these paths to `cmd/admin`, started by the `admin`
 * profile of infra/local/compose.yaml and published on 127.0.0.1:8081. The admin application and the
 * admin API therefore share one origin in development, as they do in production: the session cookie is
 * first-party, the Origin check passes (ADMIN_ORIGIN), and the API needs no CORS. Neither the client
 * portal API (/portal) nor the public API (/v1) is proxied: cmd/admin serves neither.
 *
 * The target is fixed (ADMIN_PORT's default); reading an environment variable here would need Node.js
 * type definitions, which are not added.
 *
 * Vite matches a key as a path prefix, so the API key ends with a slash: "/admin" alone would also send
 * the application's own pages (/administrators) to cmd/admin on a full page load.
 */
export const DEV_ADMIN_TARGET = 'http://127.0.0.1:8081';

export const DEV_ADMIN_PROXY: Record<string, ProxyOptions> = {
  '/healthz': { target: DEV_ADMIN_TARGET, changeOrigin: false },
  '/readyz': { target: DEV_ADMIN_TARGET, changeOrigin: false },
  '/admin/v1/': { target: DEV_ADMIN_TARGET, changeOrigin: false },
};
