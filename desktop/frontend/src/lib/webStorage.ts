import { writable } from 'svelte/store';
import type { ManCodeGroup, Profile, SalesAnalysisResult } from './types';

export const WEB_STORAGE_KEY = 'rta-sales-web-v1';
export const webStorageStatus = writable<{
  error?: boolean;
  operation?: 'load' | 'save' | 'clear';
  migrated?: boolean;
}>({});

export interface StoredProfileSecret {
  account: string;
  password: string;
}

export interface WebSnapshot {
  profiles: Profile[];
  secrets: Record<string, StoredProfileSecret>;
  manCodeGroups: ManCodeGroup[];
  analysis: SalesAnalysisResult | null;
  articleNames: Record<string, string>;
}

const emptySnapshot = (): WebSnapshot => ({
  profiles: [],
  secrets: {},
  manCodeGroups: [],
  analysis: null,
  articleNames: {},
});
let memorySnapshot: WebSnapshot | undefined;
let storedSecretIDs = new Set<string>();

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value);
}

function asString(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function asBoolean(value: unknown): boolean {
  return value === true;
}

function asNumber(value: unknown, fallback = 0): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : fallback;
}

function isFiniteNumber(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value);
}

function normalizeProfile(value: unknown): Profile | undefined {
  if (!isRecord(value) || !asString(value.id) || !asString(value.displayName)) return undefined;
  const lastTestStatus = value.lastTestStatus;
  return {
    id: asString(value.id),
    displayName: asString(value.displayName),
    enabled: asBoolean(value.enabled),
    priority: Math.max(1, asNumber(value.priority, 1)),
    hasCredentials: asBoolean(value.hasCredentials),
    rememberPassword: asBoolean(value.rememberPassword),
    accountHint: asString(value.accountHint) || undefined,
    lastTestStatus: lastTestStatus === 'success' || lastTestStatus === 'failed' || lastTestStatus === 'untested'
      ? lastTestStatus
      : 'untested',
    lastTestMessage: asString(value.lastTestMessage) || undefined,
  };
}

function normalizeGroup(value: unknown): ManCodeGroup | undefined {
  if (!isRecord(value) || !asString(value.id) || !asString(value.name)) return undefined;
  const codes = Array.isArray(value.codes)
    ? value.codes.filter((code): code is string => typeof code === 'string' && code.trim() !== '').map((code) => code.trim())
    : [];
  return { id: asString(value.id), name: asString(value.name), codes };
}

function normalizeSecrets(value: unknown): Record<string, StoredProfileSecret> {
  if (!isRecord(value)) return {};
  const secrets: Record<string, StoredProfileSecret> = Object.create(null);
  for (const [id, secret] of Object.entries(value)) {
    if (!isRecord(secret)) continue;
    secrets[id] = { account: asString(secret.account), password: asString(secret.password) };
  }
  return secrets;
}

function normalizeArticleNames(value: unknown): Record<string, string> {
  if (!isRecord(value)) return {};
  const names: Record<string, string> = Object.create(null);
  for (const [code, name] of Object.entries(value)) {
    if (typeof name === 'string' && name.trim()) names[code] = name;
  }
  return names;
}

function normalizeAnalysis(value: unknown): SalesAnalysisResult | null {
  if (!isRecord(value)) return null;
  if (!asString(value.operationId) || !asString(value.from) || !asString(value.to)) return null;
  const totals = value.totals;
  if (typeof value.complete !== 'boolean' || !isRecord(totals) || !Array.isArray(value.stores)) return null;
  if (!isFiniteNumber(value.selectedStores) || !isFiniteNumber(value.successfulStores) || !isFiniteNumber(value.queryDurationMs)) return null;
  const requiredTotals = ['saleQuantity', 'saleAmount', 'returnQuantity', 'returnAmount', 'netQuantity', 'netSalesAmount'];
  if (!requiredTotals.every((key) => isFiniteNumber(totals[key]))) return null;
  if (value.periods !== undefined && !Array.isArray(value.periods)) return null;
  if (value.weeks !== undefined && !Array.isArray(value.weeks)) return null;
  return value as unknown as SalesAnalysisResult;
}

function normalizeSnapshot(value: unknown): WebSnapshot {
  const raw = isRecord(value) ? value : {};
  const profiles = Array.isArray(raw.profiles)
    ? raw.profiles.flatMap((profile) => {
      const next = normalizeProfile(profile);
      return next ? [next] : [];
    })
    : [];
  const manCodeGroups = Array.isArray(raw.manCodeGroups)
    ? raw.manCodeGroups.flatMap((group) => {
      const next = normalizeGroup(group);
      return next ? [next] : [];
    })
    : [];
  const rawSecrets = normalizeSecrets(raw.secrets);
  const secrets = Object.fromEntries(profiles.flatMap((profile) => {
    const secret = Object.hasOwn(rawSecrets, profile.id) ? rawSecrets[profile.id] : undefined;
    return secret ? [[profile.id, secret]] : [];
  }));
  return {
    profiles: profiles.map((profile) => ({
      ...profile,
      hasCredentials: Boolean(secrets[profile.id]?.account && secrets[profile.id]?.password),
    })),
    secrets,
    manCodeGroups,
    analysis: normalizeAnalysis(raw.analysis),
    articleNames: normalizeArticleNames(raw.articleNames),
  };
}

export function loadWebSnapshot(): WebSnapshot {
  if (memorySnapshot) return normalizeSnapshot(memorySnapshot);
  try {
    const raw = localStorage.getItem(WEB_STORAGE_KEY);
    if (!raw) {
      memorySnapshot = emptySnapshot();
      return normalizeSnapshot(memorySnapshot);
    }
    const parsed: unknown = JSON.parse(raw);
    memorySnapshot = normalizeSnapshot(parsed);
    storedSecretIDs = new Set(isRecord(parsed) && isRecord(parsed.secrets) ? Object.keys(parsed.secrets) : []);
    const optedIn = new Set(memorySnapshot.profiles.filter((profile) => profile.rememberPassword).map((profile) => profile.id));
    const mustMigrate = !isRecord(parsed) || parsed.storageVersion !== 2 || [...storedSecretIDs].some((id) => !optedIn.has(id));
    if (mustMigrate) persistSnapshot(memorySnapshot, 'load', true);
    return normalizeSnapshot(memorySnapshot);
  } catch {
    memorySnapshot = emptySnapshot();
    webStorageStatus.set({ error: true, operation: 'load' });
    return normalizeSnapshot(memorySnapshot);
  }
}

function persistSnapshot(snapshot: WebSnapshot, operation: 'load' | 'save', migrated = false): void {
  const secrets = Object.fromEntries(snapshot.profiles.flatMap((profile) => {
    const secret = snapshot.secrets[profile.id];
    return profile.rememberPassword === true && secret?.account && secret.password ? [[profile.id, secret]] : [];
  }));
  const profiles = snapshot.profiles.map((profile) => ({
    ...profile,
    hasCredentials: Boolean(secrets[profile.id]),
  }));
  try {
    // Reports belong to the transactional IndexedDB cache. A legacy analysis
    // remains readable in this page while its duplicate local copy is retired.
    localStorage.setItem(WEB_STORAGE_KEY, JSON.stringify({ ...snapshot, profiles, secrets, analysis: null, storageVersion: 2 }));
    storedSecretIDs = new Set(Object.keys(secrets));
    webStorageStatus.set(migrated ? { migrated: true } : {});
  } catch {
    // Revoking permission to remember a password must not leave its previous
    // plaintext copy behind merely because rewriting the snapshot hit quota.
    if ([...storedSecretIDs].some((id) => !Object.hasOwn(secrets, id))) {
      try {
        localStorage.removeItem(WEB_STORAGE_KEY);
        storedSecretIDs.clear();
      } catch {
        // The error remains visible; no promise of persistent deletion is made.
      }
    }
    webStorageStatus.set({ error: true, operation });
  }
}

export function saveWebSnapshot(snapshot: WebSnapshot): WebSnapshot {
  if (!memorySnapshot) loadWebSnapshot();
  memorySnapshot = normalizeSnapshot(snapshot);
  persistSnapshot(memorySnapshot, 'save');
  return normalizeSnapshot(memorySnapshot);
}

export function updateWebSnapshot(patch: Partial<WebSnapshot>): WebSnapshot {
  return saveWebSnapshot({ ...loadWebSnapshot(), ...patch });
}

export function loadWebAnalysisSnapshot(): SalesAnalysisResult | null {
  return loadWebSnapshot().analysis;
}

export function saveWebAnalysisSnapshot(analysis: SalesAnalysisResult | null): void {
  updateWebSnapshot({ analysis });
}

/**
 * Drops this page's cached snapshot without touching storage. Used when
 * another tab already cleared the persistent copy, so the next save cannot
 * write stale accounts or passwords back over the cleared state.
 */
export function discardWebSnapshotMemory(): void {
  memorySnapshot = emptySnapshot();
  storedSecretIDs.clear();
  webStorageStatus.set({});
}

export function clearWebSnapshot(): void {
  // Clear this page even if persistent storage is blocked. Keep an empty
  // memory snapshot on failure so another load cannot rehydrate old secrets.
  memorySnapshot = emptySnapshot();
  try {
    localStorage.removeItem(WEB_STORAGE_KEY);
    storedSecretIDs.clear();
    memorySnapshot = undefined;
    webStorageStatus.set({});
  } catch (error) {
    webStorageStatus.set({ error: true, operation: 'clear' });
    throw error;
  }
}
