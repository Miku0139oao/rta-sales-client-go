import { writable } from 'svelte/store';
import type { SalesAnalysisPackedItems, SalesAnalysisResult, SalesAnalysisRequest } from './types';

export interface BrowserReport {
  version: 1;
  savedAt: string;
  profileId: string;
  profileName: string;
  result: SalesAnalysisResult;
  packed: Record<string, SalesAnalysisPackedItems>;
  localQuery?: SalesAnalysisRequest['localQuery'];
}
export const BROWSER_REPORT_KEY = 'rta-sales-report-v1';
export const BROWSER_REPORT_DB = 'rta-sales-report-cache-v1';
const COMMITTED_KEY = 'committed-v2';
interface CommittedReport {
  schemaVersion: 2;
  // A persistent clear barrier prevents leftover legacy markers resurrecting data.
  report: BrowserReport | null;
}
export const browserReportStatus = writable<{
  operationId?: string;
  savedAt?: string;
  storage?: string;
  error?: boolean;
  operation?: 'load' | 'save' | 'clear';
}>({});
let writes: Promise<unknown> = Promise.resolve();

function serialize<T>(action: () => Promise<T>): Promise<T> {
  const task = writes.catch(() => undefined).then(action);
  writes = task;
  return task;
}

async function database<T>(
  mode: IDBTransactionMode,
  action: (store: IDBObjectStore, result: (value: T) => void) => void,
): Promise<T> {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open(BROWSER_REPORT_DB, 1);
    let abandoned = false;
    const timeout = setTimeout(() => {
      abandoned = true;
      reject(new Error('Report storage blocked'));
    }, 5000);
    open.onupgradeneeded = () => {
      if (!open.result.objectStoreNames.contains('report')) open.result.createObjectStore('report');
    };
    open.onerror = () => {
      clearTimeout(timeout);
      reject(open.error ?? new Error('Report storage unavailable'));
    };
    open.onblocked = () => {
      clearTimeout(timeout);
      abandoned = true;
      reject(new Error('Report storage blocked'));
    };
    open.onsuccess = () => {
      clearTimeout(timeout);
      const db = open.result;
      if (abandoned) {
        db.close();
        return;
      }
      db.onversionchange = () => db.close();
      let tx: IDBTransaction;
      try {
        tx = db.transaction('report', mode);
      } catch (error) {
        db.close();
        reject(error);
        return;
      }
      let result: T;
      tx.oncomplete = () => {
        db.close();
        resolve(result);
      };
      tx.onabort = () => {
        db.close();
        reject(tx.error ?? new Error('Report storage failed'));
      };
      try {
        action(tx.objectStore('report'), (value) => (result = value));
      } catch (error) {
        tx.abort();
        db.close();
        reject(error);
      }
    };
  });
}

export function reportIsCached(report: BrowserReport): boolean {
  return (
    report.result.complete === true &&
    !report.result.pending &&
    Boolean(report.result.periods?.length) &&
    report.result.periods!.every((period) => {
      const batch = report.packed[period.key];
      return batch && (batch.r ?? batch.rows ?? []).length >= (period.itemCount ?? 0);
    })
  );
}
function valid(value: unknown): value is BrowserReport {
  if (!value || typeof value !== 'object') return false;
  const report = value as BrowserReport;
  return (
    report.version === 1 &&
    typeof report.savedAt === 'string' &&
    Number.isFinite(Date.parse(report.savedAt)) &&
    typeof report.profileId === 'string' &&
    typeof report.profileName === 'string' &&
    (!report.localQuery ||
      (['month', 'range'].includes(report.localQuery.periodMode) &&
        /^\d{4}-\d{2}$/.test(report.localQuery.month) &&
        typeof report.localQuery.weekCompare === 'boolean')) &&
    Boolean(report.result?.operationId) &&
    typeof report.result?.from === 'string' &&
    typeof report.result?.to === 'string' &&
    Array.isArray(report.result?.stores) &&
    Number.isFinite(report.result?.totals?.netSalesAmount) &&
    Array.isArray(report.result?.periods) &&
    typeof report.packed === 'object' &&
    report.packed !== null &&
    report.result.periods.every((period) => {
      if (!period || typeof period.key !== 'string') return false;
      const batch = report.packed[period.key];
      return batch && Array.isArray(batch.d ?? batch.dict) && Array.isArray(batch.r ?? batch.rows);
    }) &&
    reportIsCached(report)
  );
}


function committed(value: unknown): value is CommittedReport {
  // Metadata remains authoritative even when its payload is corrupt. Falling
  // back to legacy storage in that case could revive data a user cleared.
  return Boolean(value) && typeof value === 'object' && (value as CommittedReport).schemaVersion === 2;
}

function readCommitted(): Promise<unknown> {
  return database<unknown>('readonly', (store, done) => {
    const read = store.get(COMMITTED_KEY);
    read.onsuccess = () => done(read.result);
  });
}

function readLegacyLocal(): unknown {
  try {
    const raw = localStorage.getItem(BROWSER_REPORT_KEY);
    return raw ? JSON.parse(raw) as unknown : null;
  } catch {
    // IndexedDB remains usable when localStorage access is denied.
    return null;
  }
}

function removeLegacyLocal(): void {
  localStorage.removeItem(BROWSER_REPORT_KEY);
}

function setSavedStatus(report: BrowserReport | null): void {
  browserReportStatus.set(report ? {
    operationId: report.result.operationId, savedAt: report.savedAt, storage: 'IndexedDB',
  } : {});
}

export function loadBrowserReport(): Promise<BrowserReport | null> {
  return serialize(async () => {
    let legacy: unknown;
    let absenceConfirmed = false;
    try {
      const current = await readCommitted();
      if (committed(current)) {
        if (current.report !== null && !valid(current.report)) {
          browserReportStatus.set({ error: true, operation: 'load' });
          return null;
        }
        setSavedStatus(current.report);
        return current.report;
      }
      absenceConfirmed = true;
      legacy = readLegacyLocal();
      // Recheck in the migration transaction: another tab may have committed
      // a new report or clear barrier since the readonly lookup above.
      const migrated = await database<CommittedReport>('readwrite', (store, done) => {
        const latest = store.get(COMMITTED_KEY);
        latest.onsuccess = () => {
          if (committed(latest.result)) {
            done(latest.result);
            return;
          }
          const old = store.get('latest');
          old.onsuccess = () => {
            try {
              const report = valid(legacy) ? legacy : valid(old.result) ? old.result : null;
              const record = { schemaVersion: 2, report } satisfies CommittedReport;
              store.put(record, COMMITTED_KEY);
              store.delete('latest');
              done(record);
            } catch {
              store.transaction.abort();
            }
          };
        };
      });
      if (migrated.report !== null && !valid(migrated.report)) {
        browserReportStatus.set({ error: true, operation: 'load' });
        return null;
      }
      setSavedStatus(migrated.report);
      try {
        removeLegacyLocal();
      } catch {
        // A committed report needs no localStorage pointer, but incomplete
        // legacy cleanup is still visible and can be retried.
        browserReportStatus.set({ error: true, operation: 'load', operationId: migrated.report?.result.operationId });
      }
      return migrated.report;
    } catch {
      browserReportStatus.set({ error: true, operation: 'load' });
      if (absenceConfirmed) {
        try {
          // Only return the old readable copy after confirming there is still
          // no committed record; another tab may have cleared during migration.
          const current = await readCommitted();
          if (committed(current)) return valid(current.report) ? current.report : null;
          return valid(legacy) ? legacy : null;
        } catch {
          // An inaccessible canonical store must not resurrect a stale marker.
        }
      }
      return null;
    }
  });
}

export function saveBrowserReport(report: BrowserReport): Promise<void> {
  if (!valid(report)) return Promise.resolve();
  let snapshot: BrowserReport;
  try {
    // Capture before a later progress callback can mutate this queued value.
    snapshot = structuredClone(report);
  } catch (error) {
    browserReportStatus.set({ error: true, operation: 'save', operationId: report.result.operationId });
    return Promise.reject(error);
  }
  return serialize(async () => {
    try {
      await database<void>('readwrite', (store, done) => {
        store.put({ schemaVersion: 2, report: snapshot } satisfies CommittedReport, COMMITTED_KEY);
        store.delete('latest');
        done(undefined);
      });
      setSavedStatus(snapshot);
      try {
        removeLegacyLocal();
      } catch {
        browserReportStatus.set({ error: true, operation: 'save', operationId: snapshot.result.operationId });
      }
    } catch (error) {
      browserReportStatus.set({ error: true, operation: 'save', operationId: snapshot.result.operationId });
      throw error;
    }
  });
}

export function clearBrowserReport(): Promise<void> {
  return serialize(async () => {
    try {
      await database<void>('readwrite', (store, done) => {
        store.put({ schemaVersion: 2, report: null } satisfies CommittedReport, COMMITTED_KEY);
        store.delete('latest');
        done(undefined);
      });
      removeLegacyLocal();
      browserReportStatus.set({});
    } catch (error) {
      browserReportStatus.set({ error: true, operation: 'clear' });
      throw error;
    }
  });
}
