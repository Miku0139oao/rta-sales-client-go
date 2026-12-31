import 'fake-indexeddb/auto';
import { IDBFactory, IDBObjectStore } from 'fake-indexeddb';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';
import { dataFixture } from '../test/analysisDataFixture';
import { packSalesAnalysisItems } from './salesAnalysisItems';
import {
  BROWSER_REPORT_KEY,
  BROWSER_REPORT_DB,
  browserReportStatus,
  clearBrowserReport,
  loadBrowserReport,
  saveBrowserReport,
  type BrowserReport,
} from './browserReportCache';

function report(): BrowserReport {
  const result = dataFixture();
  return {
    version: 1,
    savedAt: '2026-10-02T01:00:00Z',
    profileId: 'owner-2',
    profileName: 'Second account',
    result: { ...result, periods: result.periods!.map((period) => ({ ...period, items: undefined })) },
    packed: Object.fromEntries(
      result.periods!.map((period) => [period.key, packSalesAnalysisItems(period.key, period.items!, period.stores)]),
    ),
  };
}

async function seedLegacyIndexedDB(source: BrowserReport): Promise<void> {
  await new Promise<void>((resolve, reject) => {
    const open = indexedDB.open(BROWSER_REPORT_DB, 1);
    open.onupgradeneeded = () => open.result.createObjectStore('report');
    open.onerror = () => reject(open.error);
    open.onsuccess = () => {
      const db = open.result;
      const tx = db.transaction('report', 'readwrite');
      tx.objectStore('report').put(source, 'latest');
      tx.oncomplete = () => { db.close(); resolve(); };
      tx.onabort = () => { db.close(); reject(tx.error); };
    };
  });
}

beforeEach(() => {
  vi.stubGlobal('indexedDB', new IDBFactory());
  localStorage.clear();
  browserReportStatus.set({});
});
afterEach(async () => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  await clearBrowserReport();
  localStorage.clear();
});

it('restores every period and owner from IndexedDB without a localStorage pointer', async () => {
  const source = report();
  await saveBrowserReport(source);
  expect(localStorage.getItem(BROWSER_REPORT_KEY)).toBeNull();
  expect(await loadBrowserReport()).toEqual(source);
  expect(get(browserReportStatus)).toMatchObject({ savedAt: source.savedAt, storage: 'IndexedDB' });
});

it('stores large and small reports in the same canonical backend', async () => {
  const large = report();
  large.packed.current!.d!.push('x'.repeat(1_100_000));
  await saveBrowserReport(large);
  expect(await loadBrowserReport()).toEqual(large);
  const small = report();
  small.result.operationId = 'new-op';
  await saveBrowserReport(small);
  expect(await loadBrowserReport()).toEqual(small);
  expect(localStorage.getItem(BROWSER_REPORT_KEY)).toBeNull();
});

it('reads committed IndexedDB data when all localStorage access is blocked', async () => {
  const source = report();
  await saveBrowserReport(source);
  for (const method of ['getItem', 'setItem', 'removeItem'] as const) {
    vi.spyOn(Storage.prototype, method).mockImplementation(() => { throw new DOMException('blocked', 'SecurityError'); });
  }
  expect(await loadBrowserReport()).toEqual(source);
  expect(get(browserReportStatus)).toMatchObject({ storage: 'IndexedDB' });
  expect(get(browserReportStatus).error).not.toBe(true);
});

it('migrates the legacy small report over an older orphaned IndexedDB copy', async () => {
  const previous = report();
  previous.result.operationId = 'older-large';
  await seedLegacyIndexedDB(previous);
  const latest = report();
  localStorage.setItem(BROWSER_REPORT_KEY, JSON.stringify(latest));
  expect(await loadBrowserReport()).toEqual(latest);
  expect(localStorage.getItem(BROWSER_REPORT_KEY)).toBeNull();
  expect(await loadBrowserReport()).toEqual(latest);
});

it('migrates a legacy IndexedDB report without depending on its marker', async () => {
  const source = report();
  await seedLegacyIndexedDB(source);
  vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new DOMException('blocked', 'SecurityError'); });
  expect(await loadBrowserReport()).toEqual(source);
  expect(await loadBrowserReport()).toEqual(source);
});

it('does not resurrect legacy data when a clear commits but marker removal fails', async () => {
  const source = report();
  await saveBrowserReport(source);
  localStorage.setItem(BROWSER_REPORT_KEY, JSON.stringify(source));
  vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => { throw new DOMException('blocked', 'SecurityError'); });
  await expect(clearBrowserReport()).rejects.toThrow('blocked');
  expect(get(browserReportStatus)).toMatchObject({ error: true, operation: 'clear' });
  vi.restoreAllMocks();
  expect(localStorage.getItem(BROWSER_REPORT_KEY)).not.toBeNull();
  expect(await loadBrowserReport()).toBeNull();
  const factory = indexedDB;
  vi.stubGlobal('indexedDB', undefined);
  expect(await loadBrowserReport()).toBeNull();
  expect(get(browserReportStatus)).toMatchObject({ error: true, operation: 'load' });
  vi.stubGlobal('indexedDB', factory);
});

it('retains legacy data and surfaces a failed migration', async () => {
  const source = report();
  localStorage.setItem(BROWSER_REPORT_KEY, JSON.stringify(source));
  vi.spyOn(IDBObjectStore.prototype, 'put').mockImplementation(() => { throw new DOMException('full', 'QuotaExceededError'); });
  expect(await loadBrowserReport()).toEqual(source);
  expect(get(browserReportStatus)).toMatchObject({ error: true, operation: 'load' });
  expect(JSON.parse(localStorage.getItem(BROWSER_REPORT_KEY)!)).toEqual(source);
});

it('does not replace a readable report with pending or truncated period data', async () => {
  const source = report();
  await saveBrowserReport(source);
  const partial = report();
  partial.result.operationId = 'in-progress';
  partial.result.pending = true;
  await saveBrowserReport(partial);
  partial.result.pending = false;
  partial.result.periods![1]!.itemCount = 999;
  await saveBrowserReport(partial);
  expect(await loadBrowserReport()).toEqual(source);
});

it('clears after queued writes and keeps account settings intact', async () => {
  localStorage.setItem('account-setting', 'retained');
  const pending = saveBrowserReport(report());
  await clearBrowserReport();
  await pending;
  expect(await loadBrowserReport()).toBeNull();
  expect(localStorage.getItem('account-setting')).toBe('retained');
  const next = report();
  next.result.operationId = 'after-clear';
  await saveBrowserReport(next);
  expect(await loadBrowserReport()).toEqual(next);
});

it('snapshots queued values before callers mutate them', async () => {
  const source = report();
  const saving = saveBrowserReport(source);
  source.result.operationId = 'later-mutation';
  source.packed.current!.d!.push('later-text');
  await saving;
  const restored = await loadBrowserReport();
  expect(restored?.result.operationId).toBe('data-test');
  expect(restored?.packed.current?.d).not.toContain('later-text');
});

it('makes a failed save visible while retaining the previous committed report', async () => {
  await saveBrowserReport(report());
  const factory = indexedDB;
  vi.stubGlobal('indexedDB', undefined);
  const next = report();
  next.result.operationId = 'failed';
  await expect(saveBrowserReport(next)).rejects.toThrow();
  expect(get(browserReportStatus)).toMatchObject({ error: true, operationId: 'failed' });
  vi.stubGlobal('indexedDB', factory);
  expect((await loadBrowserReport())?.result.operationId).toBe('data-test');
});
