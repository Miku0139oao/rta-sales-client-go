import { test, expect } from '@playwright/test';

// Boots the production build (dist-web) through the real Go relay binary and
// checks that CSP, the WASM worker and the relay endpoint all work together.
// Needs the production build served by the real relay:
//   go build -o /tmp/rta-web ./cmd/rta-web
//   RTA_WEB_STATIC=<repo>/desktop/frontend/dist-web /tmp/rta-web   (127.0.0.1:8791)
// Skipped by default so CI's dev-server suite does not fail on a missing relay.
test.skip(!process.env.RTA_PROD_SMOKE, 'set RTA_PROD_SMOKE=1 with the relay running on 8791');

test('production build boots with the real relay and CSP', async ({ page }) => {
  const errors: string[] = [];
  const notFound: string[] = [];
  page.on('response', r => { if (r.status() === 404) notFound.push(r.url()); });
  const failed: string[] = [];
  page.on('pageerror', e => errors.push(e.message));
  page.on('console', m => { if (m.type() === 'error') errors.push('console: ' + m.text()); });
  page.on('requestfailed', r => failed.push(r.url() + ' :: ' + (r.failure()?.errorText ?? '')));
  page.on('response', r => { if (r.status() >= 400) failed.push(r.url() + ' :: HTTP ' + r.status()); });

  await page.goto('http://127.0.0.1:8791/');
  await expect(page.getByRole('link', { name: 'RTA 銷售分析' })).toBeVisible({ timeout: 20000 });
  await expect(page.getByRole('heading', { name: '銷售分析', level: 1 })).toBeVisible();

  // Exercise the relay session endpoint under the production CSP.
  const session = await page.evaluate(async () => {
    const response = await fetch('/api/rta/session', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
    return { status: response.status, body: await response.text() };
  });
  console.log('session:', JSON.stringify(session));
  expect(session.status).toBe(200);

  console.log('404s:', JSON.stringify(notFound));
  console.log('errors:', JSON.stringify(errors));
  console.log('failed:', JSON.stringify(failed));
  // Only the browser's default favicon probe may 404.
  expect(notFound.filter(u => !u.endsWith('/favicon.ico'))).toEqual([]);
  expect(errors.filter(e => !e.includes('Failed to load resource'))).toEqual([]);
  expect(failed.filter(f => !f.includes('/api/rta/request'))).toEqual([]);
});
