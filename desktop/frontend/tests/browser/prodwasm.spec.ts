import { test, expect } from '@playwright/test';

// Boots the packaged worker exactly the way the app does: a real module Worker
// pointed at the hashed chunk, speaking the postMessage protocol, loading
// /wasm/wasm_exec.js and /wasm/rta-browser.wasm under the production CSP.
// The dev-server test cannot prove that graph works after deployment.
// Needs the production build served by the real relay:
//   go build -o /tmp/rta-web ./cmd/rta-web
//   RTA_WEB_STATIC=<repo>/desktop/frontend/dist-web /tmp/rta-web   (127.0.0.1:8791)
// Skipped by default so CI's dev-server suite does not fail on a missing relay.
test.skip(!process.env.RTA_PROD_SMOKE, 'set RTA_PROD_SMOKE=1 with the relay running on 8791');

test('packaged WASM worker runs a Go operation under production CSP', async ({ page }) => {
  const errors: string[] = [];
  const notFound: string[] = [];
  page.on('response', r => { if (r.status() === 404) notFound.push(r.url()); });
  page.on('pageerror', e => errors.push(e.message));
  // A missing /favicon.ico is a harmless browser default request, not an app failure.
  page.on('console', m => { if (m.type() === 'error' && !m.text().includes('favicon')) errors.push('console: ' + m.text()); });
  await page.goto('http://127.0.0.1:8791/');
  await expect(page.getByRole('link', { name: 'RTA 銷售分析' })).toBeVisible({ timeout: 20000 });

  const result = await page.evaluate(async () => {
    // The worker chunk is referenced from a lazily imported page chunk, so walk
    // the static import graph instead of only reading the entry script.
    const seen = new Set<string>();
    const queue = Array.from(document.querySelectorAll('script[type="module"][src]')).map((s) => (s as HTMLScriptElement).src);
    let found = '';
    while (queue.length && !found) {
      const url = queue.shift()!;
      if (seen.has(url)) continue;
      seen.add(url);
      const text = await fetch(url).then((r) => r.text());
      const direct = text.match(/assets\/rta\.worker-[A-Za-z0-9_-]+\.js/);
      if (direct) { found = direct[0]; break; }
      for (const m of text.matchAll(/["'](\.\/[^"']+\.js)["']/g)) queue.push(new URL(m[1], url).href);
      for (const m of text.matchAll(/["'](\/assets\/[^"']+\.js)["']/g)) queue.push(new URL(m[1], location.origin).href);
    }
    if (!found) return { error: 'worker chunk not referenced by the bundle' };

    const worker = new Worker('/' + found, { type: 'module', name: 'prod smoke' });
    let nextId = 0;
    const pending = new Map<number, (reply: any) => void>();
    const ready = new Promise<string>((resolve) => {
      worker.onmessage = ({ data }: MessageEvent) => {
        if (data.type === 'ready') { resolve('ready'); return; }
        if (data.type === 'startup-error') { resolve('startup-error: ' + data.message); return; }
        const task = pending.get(data.id);
        if (task) { pending.delete(data.id); task(data); }
      };
      worker.onerror = (event) => resolve('worker-error: ' + event.message);
    });
    const call = (method: string, payload: unknown) => new Promise<any>((resolve) => {
      const id = ++nextId;
      pending.set(id, resolve);
      worker.postMessage({ id, method, payload });
    });
    worker.postMessage({ type: 'initialize', origin: location.origin });
    const startup = await Promise.race([ready, new Promise<string>((r) => setTimeout(() => r('timeout'), 60000))]);
    if (startup !== 'ready') { worker.terminate(); return { error: startup, chunk: found }; }

    await call('Configure', { profiles: [], secrets: {} });
    const reply = await call('BuildSalesAnalysisWorkbook', {
      filename: 'prod-smoke.xlsx', context: ['production build'],
      sheets: [{ name: 'Local', columns: [{ id: 'n', label: 'Product', format: 'text' }, { id: 's', label: 'Sales', format: 'money' }], rows: [['範例商品', 42]] }],
    });
    worker.terminate();
    const bytes = reply.bytes as Uint8Array;
    return { header: Array.from(bytes.slice(0, 2)), length: bytes.length, chunk: found };
  });

  console.log('wasm:', JSON.stringify(result));
  expect(result).toMatchObject({ header: [80, 75] });
  expect((result as { length: number }).length).toBeGreaterThan(1000);
  console.log('404s:', JSON.stringify(notFound));
  // Only the browser's default favicon probe may 404; anything else is a real gap.
  expect(notFound.filter(u => !u.endsWith('/favicon.ico'))).toEqual([]);
  expect(errors.filter(e => !e.includes('Failed to load resource'))).toEqual([]);
});
