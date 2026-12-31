import { mkdirSync, writeFileSync, readFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { defineConfig } from 'vitest/config';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// emptyOutDir removes dist/.gitkeep on every build, which leaves a spurious
// deletion in git status. Restore it once the bundle is written.
function restoreDistPlaceholder() {
  return {
    name: 'restore-dist-placeholder',
    apply: 'build' as const,
    closeBundle() {
      const directory = join(process.cwd(), 'dist');
      mkdirSync(directory, { recursive: true });
      writeFileSync(join(directory, '.gitkeep'), '\n');
    },
  };
}

/** Only Web builds ship the worker runtime; native assets keep using Wails. */
function browserRuntimeAssets(enabled: boolean) {
  let root = process.cwd();
  // The wasm gzip sidecar is emitted too so the Go static server can pick it
  // up by the stable `.gz` name when the browser accepts gzip.
  const files: Record<string, string> = {
    'rta-browser.wasm': 'application/wasm',
    'rta-browser.wasm.gz': 'application/wasm',
    'wasm_exec.js': 'text/javascript; charset=utf-8',
  };
  return {
    name: 'browser-runtime-assets',
    configResolved(config: { root: string }) { root = config.root; },
    configureServer(server: any) {
      if (!enabled) return;
      server.middlewares.use((request: any, response: any, next: () => void) => {
        const name = (request.url ?? '').split('?')[0].replace(/^\/wasm\//, '');
        if (request.method !== 'GET' || !(name in files) || !request.url?.startsWith('/wasm/')) return next();
        try {
          response.setHeader('Content-Type', files[name]);
          response.setHeader('Cache-Control', 'no-store');
          if (name.endsWith('.gz')) response.setHeader('Content-Encoding', 'gzip');
          response.end(readFileSync(resolve(root, '.web-assets', name)));
        }
        catch { response.statusCode = 503; response.end('Run the WebAssembly build before starting web development.'); }
      });
    },
    generateBundle(this: any) {
      if (!enabled) return;
      for (const name of Object.keys(files)) this.emitFile({ type: 'asset', fileName: 'wasm/' + name, source: readFileSync(resolve(root, '.web-assets', name)) });
    },
  };
}

export default defineConfig(({ mode }) => {
  const web = mode === 'web';
  return {
    define: {
      'import.meta.env.VITE_WEB': JSON.stringify(web ? 'true' : ''),
    },
    plugins: [svelte(), restoreDistPlaceholder(), browserRuntimeAssets(web)],
    resolve: {
      conditions: ['browser'],
    },
    server: {
      host: '127.0.0.1',
      port: web ? 5173 : Number(process.env.WAILS_VITE_PORT) || 9245,
      strictPort: !web,
      proxy: web ? { '/api': 'http://127.0.0.1:8787' } : undefined,
    },
    assetsInclude: ['**/*.wasm'],
    build: {
      target: 'es2022',
      outDir: web ? 'dist-web' : 'dist',
      emptyOutDir: true,
    },
    test: {
      include: ['src/**/*.test.ts'],
      environment: 'jsdom',
      setupFiles: ['./src/test/setup.ts'],
      css: true,
    },
  };
});
