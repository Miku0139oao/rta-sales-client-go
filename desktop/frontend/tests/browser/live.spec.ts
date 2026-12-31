import { test, expect } from '@playwright/test';

// Runs against the deployed site (RTA_LIVE_BASE, default https://rtasales.com).
test.skip(!process.env.RTA_LIVE_BASE, 'set RTA_LIVE_BASE to check the deployed site');
test('deployed site boots and runs the Go WASM worker', async ({ page }) => {
  const base = process.env.RTA_LIVE_BASE!;
  const errors: string[] = [];
  const notFound: string[] = [];
  page.on('pageerror', e => errors.push(e.message));
  page.on('console', m => { if (m.type() === 'error') errors.push('console: ' + m.text()); });
  page.on('response', r => { if (r.status() >= 400) notFound.push(r.status() + ' ' + r.url()); });

  await page.goto(base, { waitUntil: 'domcontentloaded', timeout: 60000 });
  await expect(page.getByRole('link', { name: 'RTA 銷售分析' })).toBeVisible({ timeout: 45000 });

  const result = await page.evaluate(async () => {
    const seen = new Set<string>();
    // Only same-origin bundles: Cloudflare injects its own beacon, which our
    // CSP blocks and which has nothing to do with the app.
    const queue = Array.from(document.querySelectorAll('script[type="module"][src]'))
      .map((s) => (s as HTMLScriptElement).src)
      .filter((u) => u.startsWith(location.origin));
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
    if (!found) return { error: 'worker chunk not referenced' };

    const worker = new Worker('/' + found, { type: 'module', name: 'live smoke' });
    let nextId = 0;
    const pending = new Map<number, (r: any) => void>();
    const ready = new Promise<string>((resolve) => {
      worker.onmessage = ({ data }: MessageEvent) => {
        if (data.type === 'ready') return resolve('ready');
        if (data.type === 'startup-error') return resolve('startup-error: ' + data.message);
        const task = pending.get(data.id);
        if (task) { pending.delete(data.id); task(data); }
      };
      worker.onerror = (e) => resolve('worker-error: ' + e.message);
    });
    const call = (method: string, payload: unknown) => new Promise<any>((resolve) => {
      const id = ++nextId; pending.set(id, resolve);
      worker.postMessage({ id, method, payload });
    });
    worker.postMessage({ type: 'initialize', origin: location.origin });
    const startup = await Promise.race([ready, new Promise<string>((r) => setTimeout(() => r('timeout'), 120000))]);
    if (startup !== 'ready') { worker.terminate(); return { error: startup, chunk: found }; }
    await call('Configure', { profiles: [], secrets: {} });
    const reply = await call('BuildSalesAnalysisWorkbook', {
      filename: 'live.xlsx', context: ['live'],
      sheets: [{ name: 'S', columns: [{ id: 'n', label: 'P', format: 'text' }, { id: 's', label: 'S', format: 'money' }], rows: [['商品', 1]] }],
    });
    worker.terminate();
    const bytes = reply.bytes as Uint8Array;
    return { header: Array.from(bytes.slice(0, 2)), length: bytes.length, chunk: found };
  });

  const session = await page.evaluate(async () => {
    const r = await fetch('/api/rta/session', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
    return { status: r.status, cookie: r.headers.get('set-cookie') ? 'set' : 'none' };
  });
  console.log('wasm:', JSON.stringify(result));
  console.log('session:', JSON.stringify(session));
  console.log('bad:', JSON.stringify(notFound));

  expect(result).toMatchObject({ header: [80, 75] });
  expect(session.status).toBe(200);
  expect(session.cookie).toBe('none'); // HttpOnly cookies are not visible to JS
  expect(notFound.filter(u => !u.includes('favicon'))).toEqual([]);
  // Cloudflare injects its analytics beacon into proxied HTML; our CSP blocks
  // it by design. Ignore that and the generic resource-load line it produces.
  const appErrors = errors.filter(e => !e.includes('Failed to load resource') && !e.includes('static.cloudflareinsights.com'));
  expect(appErrors).toEqual([]);
});
