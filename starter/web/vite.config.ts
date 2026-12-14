/// <reference types="vitest/config" />
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { svelteTesting } from '@testing-library/svelte/vite';
import { defineConfig } from 'vite';

// `pnpm dev` serves the web app with hot reload and sends server routes to the Go server
// (scripts/dev.ps1 serve) on 127.0.0.1:8080.
const server = 'http://127.0.0.1:8080';

export default defineConfig({
  plugins: [svelte(), svelteTesting()],
  publicDir: false,
  build: { outDir: 'dist', emptyOutDir: true, sourcemap: false, assetsInlineLimit: 0 },
  server: {
    host: '127.0.0.1',
    proxy: Object.fromEntries(['/api', '/auth', '/oauth', '/.well-known', '/_kit', '/mcp', '/device', '/favicon.svg'].map((p) => [p, server])),
  },
  test: { environment: 'jsdom', include: ['tests/**/*.test.ts'], css: true },
});
