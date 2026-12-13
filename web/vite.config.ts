/// <reference types="vitest/config" />
import { copyFileSync, mkdirSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { svelteTesting } from '@testing-library/svelte/vite';
import { defineConfig, type Plugin } from 'vite';

const here = dirname(fileURLToPath(import.meta.url));

// The files the Go module embeds (webassets) and apps load before their own bundle.
const kitFiles = ['styles/tokens.css', 'styles/base.css', 'styles/components.css', 'theme.js', 'icons/icons.json'];

/** kitAssets copies the kit's plain assets to dist/kit, and theme.js next to the harness page. */
function kitAssets(): Plugin {
  return {
    name: 'webmcp-kit-assets',
    apply: 'build',
    closeBundle() {
      const out = resolve(here, 'dist/kit');
      mkdirSync(out, { recursive: true });
      for (const f of kitFiles) copyFileSync(resolve(here, f), resolve(out, f.split('/').pop() as string));
      copyFileSync(resolve(here, 'theme.js'), resolve(here, 'dist/theme.js'));
    },
  };
}

export default defineConfig({
  plugins: [svelte(), svelteTesting(), kitAssets()],
  publicDir: false,
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    sourcemap: false,
    assetsInlineLimit: 0,
    rollupOptions: {
      // The harness page shows every component; it is never part of the package.
      input: { harness: resolve(here, 'harness/index.html') },
    },
  },
  server: {
    host: '127.0.0.1',
  },
  test: {
    environment: 'jsdom',
    include: ['tests/**/*.test.ts'],
    css: true,
  },
});
