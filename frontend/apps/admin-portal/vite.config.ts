import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';
import { contentSecurityPolicy } from './config/content-security-policy.ts';
import { DEV_ADMIN_PROXY } from './config/dev-proxy.ts';

export default defineConfig({
  plugins: [react(), tailwindcss(), contentSecurityPolicy()],
  // Development only: /healthz, /readyz and /admin/v1/ go to the local cmd/admin (config/dev-proxy.ts).
  // The address is the default ADMIN_ORIGIN, http://127.0.0.1:5174: cmd/admin accepts state-changing
  // requests only from that exact origin, and "localhost" may resolve to ::1 alone.
  server: { host: '127.0.0.1', port: 5174, strictPort: true, proxy: DEV_ADMIN_PROXY },
  // `vite preview` serves the production build and proxies nothing.
  preview: { host: '127.0.0.1', port: 4174, strictPort: true, proxy: {} },
  build: {
    // Keep inline assets out of the build so the Content Security Policy needs no data: URLs.
    assetsInlineLimit: 0,
  },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.{ts,tsx}', 'config/**/*.test.ts'],
    setupFiles: ['./src/test/setup.ts'],
    restoreMocks: true,
  },
});
