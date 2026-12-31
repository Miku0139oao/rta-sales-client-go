import { configureBackend } from './backend';
import { collectManCodes } from './manCodes';
import { decodeManCodeCatalog, encodeManCodeCatalog } from './manCodeCatalog';
import { packSalesAnalysisItems, unpackSalesAnalysisItems } from './salesAnalysisItems';
import { loadBrowserReport, saveBrowserReport, clearBrowserReport, browserReportStatus, type BrowserReport } from './browserReportCache';
import {
  AppError,
  type ManCodeGroup,
  type Profile,
  type ProfileUpsertRequest,
  type SalesAnalysisReportMemoRequest,
  type SalesAnalysisRequest,
  type SalesAnalysisResult,
  type SalesAnalysisPackedItems,
  type SalesAnalysisPeriodResult,
} from './types';
import { ensureRelaySession, destroyRelaySession, invalidateRelaySession } from './webApi';
import { browserCall, onBrowserWorkerEvent, resetBrowserWorker } from './browserWorker';
import { clearLocalBrowserData, onLocalDataCleared } from './localData';
import { downloadBase64, downloadBytes, downloadText, pickBinaryFile, pickTextFile } from './webDownloads';
import { buildWebReportMemo, collectReportGlyphs } from './webReportMemo';
import { loadWebSnapshot, saveWebSnapshot, clearWebSnapshot, discardWebSnapshotMemory, type StoredProfileSecret, type WebSnapshot } from './webStorage';

const WEB_DOWNLOADS = 'downloads';

let snapshot = loadWebSnapshot();
let syncedPayload = '';
let syncedAt = 0;
let syncQueue: Promise<void> = Promise.resolve();
let generation = 0;
const savedWorkbooks = new Map<string, Uint8Array>();
// The browser stores opaque handles, so keep the picked display names too.
const importedFileNames = new Map<string, string>();
let cachedReport: BrowserReport | null = null;
let cacheReady: Promise<void> = Promise.resolve();
const recentUpdates = new Map<string, SalesAnalysisResult>();
const listeners = new Map<string, Set<(payload: unknown) => void>>();

function emit(name: string, payload: unknown): void {
  listeners.get(name)?.forEach((listener) => listener(payload));
}

function persist(next: WebSnapshot): WebSnapshot {
  snapshot = saveWebSnapshot(next);
  return snapshot;
}

function cloneProfile(profile: Profile): Profile {
  return { ...profile };
}

function cloneGroup(group: ManCodeGroup): ManCodeGroup {
  return { ...group, codes: [...group.codes] };
}

function accountHint(account: string): string {
  if (account.length <= 4) return `${account.slice(0, 1)}••••`;
  return `${account.slice(0, 2)}••••${account.slice(-2)}`;
}

function newId(prefix: string): string {
  const random = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : `${Date.now()}-${Math.random().toString(16).slice(2)}`;
  return prefix === 'profile' ? random : `${prefix}-${random}`;
}

function isProfileUUID(value: string): boolean {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(value);
}

function normalizeSnapshotIDs(value: WebSnapshot): WebSnapshot {
  const secrets = { ...value.secrets };
  const profiles = value.profiles.map((profile) => {
    if (isProfileUUID(profile.id)) return profile;
    const nextId = newId('profile');
    if (secrets[profile.id]) {
      secrets[nextId] = secrets[profile.id];
      delete secrets[profile.id];
    }
    return { ...profile, id: nextId };
  });
  return { ...value, profiles, secrets };
}

async function syncLiveSession(): Promise<void> {
  const payload = { profiles: snapshot.profiles, secrets: snapshot.secrets };
  const identity = JSON.stringify(payload);
  const sync = syncQueue.catch(() => undefined).then(async () => {
    if (identity === syncedPayload) return;
    await browserCall('Configure', payload);
    syncedPayload = identity;
  });
  syncQueue = sync;
  await sync;
}

async function liveRPC<T>(method: string, arg?: unknown): Promise<T> {
  if (method === 'Cancel' || method === 'CancelSalesAnalysis') return (await browserCall<T>(method, arg)).result;
  await syncLiveSession();
  if (['TestProfile', 'ListSalesAnalysisStores', 'RunSalesAnalysis', 'RetrySalesAnalysis', 'Analyze', 'RetryFailed'].includes(method)) await ensureRelaySession();
  let reply;
  try { reply = await browserCall<T>(method, arg); }
  catch (error) {
    if (!(error instanceof AppError) || error.code !== 'web_session_expired') throw error;
    invalidateRelaySession(); await ensureRelaySession();
    reply = await browserCall<T>(method, arg);
  }
  if (method === 'BuildSalesAnalysisWorkbook' && reply.bytes) return bytesBase64(reply.bytes) as T;
  if (method === 'Apply' && reply.bytes) {
    const result = reply.result as { outputPath: string };
    const filename = result.outputPath || 'RTA-filled.xlsx';
    savedWorkbooks.clear(); savedWorkbooks.set(filename, reply.bytes);
    downloadBytes(filename, reply.bytes, 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet');
  }
  return reply.result;
}

function bytesBase64(bytes: Uint8Array): string {
  let result = ''; for (let i = 0; i < bytes.length; i += 8192) result += String.fromCharCode(...bytes.subarray(i, i + 8192));
  return btoa(result);
}
export async function importBrowserFile(file: File): Promise<string> {
  if (file.size > 32 * 1024 * 1024) throw new AppError('backend_error', 'File exceeds 32 MiB');
  // The handle carries the file name so settings persisted across a reload can
  // still show and validate it; the worker is keyed by the same value.
  const id = 'local:' + encodeURIComponent(file.name) + ':' + newId('file');
  await syncLiveSession();
  await browserCall('PutFile', { id, name: file.name }, new Uint8Array(await file.arrayBuffer()));
  importedFileNames.set(id, file.name);
  return id;
}

/** Recovers the display name from a handle this module issued. */
export function browserFileName(handle: string): string {
  const remembered = importedFileNames.get(handle);
  if (remembered) return remembered;
  const rest = handle.startsWith('local:') ? handle.slice('local:'.length) : '';
  const separator = rest.lastIndexOf(':');
  if (separator <= 0) return '';
  try {
    return decodeURIComponent(rest.slice(0, separator));
  } catch {
    return '';
  }
}
function downloadSaved(path: string): void {
  const bytes = savedWorkbooks.get(path);
  if (bytes) downloadBytes(path, bytes, 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet');
}
/**
 * True when the packed batch covers every row the period reports. A batch can
 * exist yet be truncated (a pending progress update saved it first), so mere
 * presence is not enough before building a report memo.
 */
function packedComplete(batch: SalesAnalysisPackedItems | undefined, period: SalesAnalysisPeriodResult): boolean {
  if (!batch) return false;
  return (batch.r ?? batch.rows ?? []).length >= (period.itemCount ?? 0);
}

async function hydrateSavedReport(result: SalesAnalysisResult, epoch = generation): Promise<void> {
  if (result.pending || !result.complete) return;
  for (const period of result.periods ?? []) {
    if (epoch !== generation || cachedReport?.result.operationId !== result.operationId) return;
    if (packedComplete(cachedReport.packed[period.key], period)) continue;
    let batch: SalesAnalysisPackedItems | undefined;
    try {
      batch = (await browserCall<SalesAnalysisPackedItems>('GetSalesAnalysisItems', { operationId: result.operationId, periodKey: period.key })).result;
    } catch {
      // The worker may already have dropped the operation (cancel, retry or a
      // clear). Persisted details then simply stay incomplete; callers hydrate
      // from the packed cache or report that the analysis expired.
      continue;
    }
    if (epoch !== generation || cachedReport?.result.operationId !== result.operationId) return;
    cachedReport = { ...cachedReport, packed: { ...cachedReport.packed, [period.key]: batch } };
  }
  if (epoch === generation && cachedReport?.result.operationId === result.operationId) await saveBrowserReport(cachedReport);
}

/**
 * Loads missing packed details for a persisted report before a report memo or
 * font-subset glyph list is built. `expandedCachedReport` only returns a result
 * once every period is present, so without this a reloaded report silently
 * falls back to the slim live snapshot, which has no product rows.
 */
async function hydrateCachedReport(operationId: string, epoch = generation): Promise<SalesAnalysisResult | undefined> {
  const cache = cachedReport;
  if (!cache || cache.result.operationId !== operationId) return undefined;
  if ((cache.result.periods ?? []).every((period) => packedComplete(cache.packed[period.key], period))) return expandedCachedReport(operationId);
  if (cache.result.pending || !cache.result.complete) return undefined;
  try {
    await hydrateSavedReport(cache.result, epoch);
  } catch {
    return expandedCachedReport(operationId);
  }
  return expandedCachedReport(operationId);
}

function currentAnalysis(operationId?: string): SalesAnalysisResult {
  if (!snapshot.analysis || (operationId && snapshot.analysis.operationId !== operationId)) {
    throw new AppError('analysis_required', 'Sales analysis result is no longer available');
  }
  return snapshot.analysis;
}

function asRecord(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' ? value as Record<string, unknown> : {};
}

function rememberArticleNames(result: SalesAnalysisResult): void {
  const names = { ...snapshot.articleNames };
  for (const period of result.periods ?? []) {
    for (const item of period.items ?? []) {
      const code = item.articleCode?.trim();
      const name = item.articleName?.trim();
      if (code && name) names[code] = name;
    }
  }
  persist({ ...snapshot, articleNames: names, analysis: result });
}

function rememberReport(
  result: SalesAnalysisResult,
  profileId?: string,
  localQuery?: SalesAnalysisRequest['localQuery'],
): void {
  const previous = cachedReport?.result.operationId === result.operationId ? cachedReport : null;
  const packed = { ...previous?.packed };
  for (const period of result.periods ?? []) {
    if (Array.isArray(period.items) && period.items.length >= (period.itemCount ?? 0))
      packed[period.key] = packSalesAnalysisItems(period.key, period.items, period.stores ?? result.stores);
    else if (
      packed[period.key] &&
      (packed[period.key]!.r ?? packed[period.key]!.rows ?? []).length < (period.itemCount ?? 0)
    )
      delete packed[period.key];
  }
  const owner = profileId ?? previous?.profileId ?? '';
  cachedReport = {
    version: 1,
    savedAt: new Date().toISOString(),
    profileId: owner,
    profileName: previous?.profileName ?? snapshot.profiles.find((profile) => profile.id === owner)?.displayName ?? '',
    result: {
      ...result,
      items: undefined,
      periods: result.periods?.map((period) => ({ ...period, items: undefined })),
    },
    packed,
    localQuery: localQuery ?? previous?.localQuery,
  };
  void saveBrowserReport(cachedReport).catch(() => undefined);
  void hydrateSavedReport(result).catch(() => { browserReportStatus.update(status => ({ ...status, error: true })); });
}

function expandedCachedReport(operationId: string): SalesAnalysisResult | undefined {
  const cache = cachedReport;
  if (!cache || cache.result.operationId !== operationId) return undefined;
  if (!(cache.result.periods ?? []).every((period) => Boolean(cache.packed[period.key]))) return undefined;
  return {
    ...cache.result,
    periods: cache.result.periods?.map((period) => ({
      ...period,
      items: unpackSalesAnalysisItems(cache.packed[period.key]!, period.stores ?? cache.result.stores),
    })),
  };
}

export function installWebBackend(): void {
  resetBrowserWorker();
  invalidateRelaySession();
  generation++;
  recentUpdates.clear();
  // Another tab cleared this application's data: drop the in-memory copy so a
  // later save cannot resurrect accounts, passwords or the report.
  onLocalDataCleared(() => {
    generation++;
    cachedReport = null;
    discardWebSnapshotMemory();
    snapshot = loadWebSnapshot();
    syncedPayload = '';
    resetBrowserWorker();
    invalidateRelaySession();
  });
  onBrowserWorkerEvent((name, payload) => {
    if (name === 'rta:sales-analysis-update' && payload && typeof payload === 'object') {
      const next = payload as SalesAnalysisResult;
      if(recentUpdates.size > 8) recentUpdates.clear();
      recentUpdates.set(next.operationId, next);
      if (cachedReport?.result.operationId === next.operationId) { rememberArticleNames(next); rememberReport(next); }
    }
    emit(name, payload);
  });
  syncedPayload = '';
  syncedAt = 0;
  syncQueue = Promise.resolve();
  snapshot = normalizeSnapshotIDs(loadWebSnapshot());
  persist(snapshot);
  cachedReport = null;
  browserReportStatus.set({});
  const epoch=generation;
  cacheReady=loadBrowserReport().then(report=>{if(epoch===generation)cachedReport=report;});
  configureBackend({
    methods: {
      OpenWorkbook: async () => {
        const file = await pickBinaryFile('.xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet');
        if (!file) return '';
        // accept= is only a hint; the page validates paths by extension and it
        // receives an opaque handle, so reject the wrong type here instead.
        if (!file.name.toLowerCase().endsWith('.xlsx')) throw new AppError('backend_error', 'Only .xlsx workbooks are supported');
        return importBrowserFile(file);
      },
      OpenMappingFile: async () => {
        const file = await pickBinaryFile('.json,.csv,application/json,text/csv');
        if (!file) return '';
        return importBrowserFile(file);
      },
      mappingFileName: async (handle: unknown) => browserFileName(String(handle ?? '')),
      SaveWorkbook: async (value: unknown) => { const request = asRecord(value); return `RTA-${String(request.from || request.date || 'sales')}-filled.xlsx`; },
      LoadLastWorkbook: async () => ({ inputPath: '', sheetName: '' }),
      ScanWorkbook: async (value: unknown) => liveRPC('ScanWorkbook', value),
      Analyze: async (value: unknown) => liveRPC('Analyze', value),
      RetryFailed: async (value: unknown) => liveRPC('RetryFailed', value),
      Apply: async (value: unknown) => liveRPC('Apply', value),
      Cancel: async (value: unknown) => liveRPC('Cancel', value),
      OpenSavedWorkbook: async (value: unknown) => {
        const path = String(asRecord(value).path ?? '');
        if (path) downloadSaved(path);
      },
      RevealSavedWorkbook: async (value: unknown) => {
        const path = String(asRecord(value).path ?? '');
        if (path) downloadSaved(path);
      },
      OpenSavedFolder: async (value: unknown) => {
        const path = String(asRecord(value).path ?? '');
        if (path) downloadSaved(path);
      },
      TestProfile: async (value: unknown) => {
        const profileId = String(asRecord(value).profileId ?? '');
        const result = await liveRPC<{ success?: boolean; ok?: boolean; storeCount?: number; message?: string }>('TestProfile', { profileId });
        const success = result.success === true || result.ok === true;
        persist({
          ...snapshot,
          profiles: snapshot.profiles.map((profile) => profile.id === profileId
            ? {
              ...profile,
              lastTestStatus: success ? 'success' : 'failed',
              lastTestMessage: result.message,
              enabled: success ? true : profile.enabled,
            }
            : profile),
        });
        return result;
      },

      ListProfiles: async () => snapshot.profiles.map(cloneProfile),

      CreateOrUpdateProfile: async (value: unknown) => {
        const request = value as ProfileUpsertRequest;
        const current = request.id ? snapshot.profiles.find((profile) => profile.id === request.id) : undefined;
        if (request.id && !current) throw new AppError('profile_not_found', 'Profile not found');
        const secrets = { ...snapshot.secrets };
        const incomingAccount = request.account.trim();
        const incomingPassword = request.password;
        const previousSecret = current ? secrets[current.id] : undefined;
        const nextSecret: StoredProfileSecret | undefined = incomingAccount || incomingPassword
          ? {
            account: incomingAccount || previousSecret?.account || '',
            password: incomingPassword || previousSecret?.password || '',
          }
          : previousSecret;
        if (nextSecret && (!nextSecret.account || !nextSecret.password) && !current?.hasCredentials) {
          throw new AppError('credentials_required', 'Enter an account and password');
        }
        const saved: Profile = {
          id: current?.id ?? newId('profile'),
          displayName: request.displayName.trim(),
          enabled: request.enabled,
          priority: current?.priority ?? snapshot.profiles.length + 1,
          hasCredentials: Boolean(nextSecret?.account && nextSecret?.password),
          rememberPassword: request.rememberPassword === true,
          accountHint: nextSecret?.account ? accountHint(nextSecret.account) : current?.accountHint,
          lastTestStatus: incomingAccount || incomingPassword ? 'untested' : current?.lastTestStatus ?? 'untested',
        };
        const profiles = current
          ? snapshot.profiles.map((profile) => profile.id === saved.id ? saved : profile)
          : [...snapshot.profiles, saved];
        if (nextSecret) secrets[saved.id] = nextSecret;
        persist({ ...snapshot, profiles, secrets });
        syncedPayload = '';
        if (current && (incomingAccount || incomingPassword)) await destroyRelaySession();
        return cloneProfile(saved);
      },

      ClearLocalData: async () => {
        generation++;
        // Drop in-memory state first: any step below can fail (a blocked
        // IndexedDB delete in another tab, storage quota), and leaving the
        // cache intact lets the next save resurrect what was just cleared.
        cachedReport = null;
        discardWebSnapshotMemory();
        syncedPayload = '';
        savedWorkbooks.clear();
        resetBrowserWorker();
        await destroyRelaySession(true);
        await clearBrowserReport();
        clearWebSnapshot();
        await clearLocalBrowserData();
        snapshot = loadWebSnapshot();
      },

      DeleteProfile: async (value: unknown) => {
        const profileId = String(asRecord(value).profileId ?? '');
        const secrets = { ...snapshot.secrets };
        delete secrets[profileId];
        await destroyRelaySession();
        syncedPayload = '';
        persist({
          ...snapshot,
          profiles: snapshot.profiles.filter((profile) => profile.id !== profileId)
            .map((profile, index) => ({ ...profile, priority: index + 1 })),
          secrets,
        });
      },

      Reorder: async (value: unknown) => {
        const profileIds = (asRecord(value).profileIds as string[] | undefined) ?? [];
        const byId = new Map(snapshot.profiles.map((profile) => [profile.id, profile]));
        const profiles = profileIds.flatMap((id, index) => {
          const profile = byId.get(id);
          return profile ? [{ ...profile, priority: index + 1 }] : [];
        });
        persist({ ...snapshot, profiles });
        return profiles.map(cloneProfile);
      },

      Enable: async (value: unknown) => {
        const request = asRecord(value);
        const profileId = String(request.profileId ?? '');
        const enabled = request.enabled === true;
        const found = snapshot.profiles.find((profile) => profile.id === profileId);
        if (!found) throw new AppError('profile_not_found', 'Profile not found');
        const saved = { ...found, enabled };
        persist({
          ...snapshot,
          profiles: snapshot.profiles.map((profile) => profile.id === saved.id ? saved : profile),
        });
        return cloneProfile(saved);
      },

      ListManCodeGroups: async () => snapshot.manCodeGroups.map(cloneGroup),

      SaveManCodeGroup: async (value: unknown) => {
        const request = value as { id?: string; name: string; codes?: string[]; raw?: string };
        const name = request.name.trim();
        if (!name) throw new AppError('backend_error', 'group name is required');
        const current = request.id ? snapshot.manCodeGroups.find((group) => group.id === request.id) : undefined;
        if (request.id && !current) throw new AppError('backend_error', 'mancode group does not exist');
        if (snapshot.manCodeGroups.some((group) => group.name === name && group.id !== request.id)) {
          throw new AppError('backend_error', 'group name already exists');
        }
        const saved: ManCodeGroup = {
          id: current?.id ?? newId('group'),
          name,
          codes: current && request.codes === undefined && !request.raw
            ? [...current.codes]
            : collectManCodes(request.raw, request.codes),
        };
        persist({
          ...snapshot,
          manCodeGroups: current
            ? snapshot.manCodeGroups.map((group) => group.id === saved.id ? saved : group)
            : [...snapshot.manCodeGroups, saved],
        });
        return cloneGroup(saved);
      },

      DeleteManCodeGroup: async (value: unknown) => {
        const id = String(value ?? '');
        persist({ ...snapshot, manCodeGroups: snapshot.manCodeGroups.filter((group) => group.id !== id) });
      },

      ReplaceManCodeGroupCodes: async (value: unknown) => {
        const request = value as { id: string; raw?: string; codes?: string[] };
        const current = snapshot.manCodeGroups.find((group) => group.id === request.id);
        if (!current) throw new AppError('backend_error', 'mancode group does not exist');
        const saved: ManCodeGroup = { ...current, codes: collectManCodes(request.raw, request.codes) };
        persist({
          ...snapshot,
          manCodeGroups: snapshot.manCodeGroups.map((group) => group.id === saved.id ? saved : group),
        });
        return cloneGroup(saved);
      },

      ExportManCodeCatalog: async () => {
        const groups = snapshot.manCodeGroups.map(cloneGroup);
        const filename = 'item-codes.json';
        downloadText(filename, encodeManCodeCatalog(groups), 'application/json');
        return { cancelled: false, path: filename, groups };
      },

      ImportManCodeCatalog: async () => {
        const picked = await pickTextFile('application/json,.json');
        if (!picked) return { cancelled: true };
        const groups = decodeManCodeCatalog(picked.text);
        persist({ ...snapshot, manCodeGroups: groups });
        return { cancelled: false, path: picked.name, groups: groups.map(cloneGroup) };
      },

      GetLatestArticleNames: async () => ({ ...snapshot.articleNames }),

      ListSalesAnalysisStores: async (value: unknown) =>
        liveRPC('ListSalesAnalysisStores', value),

      LoadSalesAnalysisSnapshot: async () => {
        await cacheReady;
        const cache=cachedReport;
        return {result:cache?.result ?? null,profileId:cache?.profileId ?? '',savedAt:cache?.savedAt ?? '',localQuery:cache?.localQuery};
      },

      RetrySalesAnalysis: async (value: unknown) => {
        await cacheReady;
        const previous=cachedReport;
        recentUpdates.clear();
        // A retry may change amounts without changing row counts. Invalidate
        // packed details before progress updates can save an old batch.
        if (cachedReport?.result.operationId === String(asRecord(value).operationId ?? ''))
          cachedReport={...cachedReport,packed:{}};
        let result:SalesAnalysisResult;
        try { result = await liveRPC<SalesAnalysisResult>('RetrySalesAnalysis', value); }
        catch(error) { cachedReport=previous; throw error; }
        result = recentUpdates.get(result.operationId) ?? result;
        rememberArticleNames(result);
        rememberReport(result);
        return result;
      },
      RunSalesAnalysis: async (value: unknown) => {
        await cacheReady;
        recentUpdates.clear();
        const {localQuery,...request}=value as SalesAnalysisRequest;
        let result = await liveRPC<SalesAnalysisResult>('RunSalesAnalysis', request);
        result = recentUpdates.get(result.operationId) ?? result;
        rememberArticleNames(result);
        rememberReport(result,request.profileId ?? '',localQuery);
        return result;
      },

      GetSalesAnalysisItems: async (value: unknown) => {
        await cacheReady;
        const request=asRecord(value);
        const operationId=String(request.operationId ?? '');
        const periodKey=String(request.periodKey ?? '');
        const storeId=String(request.storeId ?? '');
        const cache=cachedReport;
        const local=cache?.result.operationId === operationId ? cache.packed[periodKey] : undefined;
        if (local) {
          if (!storeId) return local;
          const period=cache!.result.periods?.find(period=>period.key===periodKey);
          const stores=period?.stores ?? cache!.result.stores;
          return packSalesAnalysisItems(periodKey,unpackSalesAnalysisItems(local,stores).filter(item=>item.storeId===storeId),stores);
        }
        try {
          const packed=await liveRPC<SalesAnalysisPackedItems>('GetSalesAnalysisItems', value);
          const current=cachedReport;
          if (!storeId && current?.result.operationId === operationId) {
            cachedReport={...current,packed:{...current.packed,[periodKey]:packed}};
            // A quota failure must not turn a successful query into an error.
            await saveBrowserReport(cachedReport).catch(()=>undefined);
          }
          return packed;
        } catch (error) {
          const request = asRecord(value);
          const operationId = String(request.operationId ?? '');
          const periodKey = String(request.periodKey ?? '');
          if (!snapshot.analysis || snapshot.analysis.operationId !== operationId) throw error;
          const result = snapshot.analysis;
          const period = result.periods?.find((candidate) => candidate.key === periodKey);
          if (!period?.items || period.items.length < (period.itemCount ?? 0)) throw error;
          return packSalesAnalysisItems(periodKey, period?.items ?? [], period?.stores ?? result.stores ?? []);
        }
      },

      GetSalesAnalysisReportGlyphs: async (value: unknown) => {
        await cacheReady;
        const local=await hydrateCachedReport(String(asRecord(value).operationId ?? ''));
        if (local) return collectReportGlyphs(local,snapshot.manCodeGroups);
        try {
          return await liveRPC<string>('GetSalesAnalysisReportGlyphs', value);
        } catch {
          return collectReportGlyphs(currentAnalysis(String(asRecord(value).operationId ?? '')), snapshot.manCodeGroups);
        }
      },

      GetSalesAnalysisReportMemo: async (value: unknown) => {
        await cacheReady;
        const local=await hydrateCachedReport(String(asRecord(value).operationId ?? ''));
        if (local) return buildWebReportMemo(local,value as SalesAnalysisReportMemoRequest,snapshot.manCodeGroups);
        try {
          return await liveRPC('GetSalesAnalysisReportMemo', value);
        } catch {
          const request = value as SalesAnalysisReportMemoRequest;
          return buildWebReportMemo(currentAnalysis(request.operationId), request, snapshot.manCodeGroups);
        }
      },

      ClearSalesAnalysis: async (value: unknown) => {
        const operationId = String(asRecord(value).operationId ?? '');
        await cacheReady;
        if (!operationId || cachedReport?.result.operationId === operationId) {
          // Discarding the active server result (including starting a new
          // query) must not erase the last committed local report. Only the
          // explicit ClearLocalReportCache action removes persisted data.
          cachedReport=null;
        }
        try { await liveRPC('ClearSalesAnalysis', value); } catch { /* keep local copy if the session expired */ }
        if (snapshot.analysis?.operationId === operationId) persist({ ...snapshot, analysis: null });
      },
      ClearLocalReportCache: async () => {
        await cacheReady;
        const previous=cachedReport;
        cachedReport=null;
        try { await clearBrowserReport(); }
        catch(error) { cachedReport=previous; throw error; }
        persist({...snapshot,analysis:null});
      },

      CancelSalesAnalysis: async (value: unknown) => {
        await liveRPC('CancelSalesAnalysis', value ?? {});
      },

      ChooseSalesAnalysisPDFDirectory: async () => WEB_DOWNLOADS,
      BuildSalesAnalysisWorkbook: async (value: unknown) => liveRPC<string>('BuildSalesAnalysisWorkbook', value),

      ExportSalesAnalysisWorkbook: async (value: unknown) => {
        const request = value as import('./analysisTable').AnalysisWorkbookRequest;
        const data = await liveRPC<string>('BuildSalesAnalysisWorkbook', request);
        return downloadBase64(request.filename, data, 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet');
      },

      WriteSalesAnalysisPDF: async (value: unknown) => {
        const request = asRecord(value);
        return downloadBase64(String(request.filename ?? 'report.pdf'), String(request.dataBase64 ?? ''), 'application/pdf');
      },

      WriteSalesAnalysisTextExport: async (value: unknown) => {
        const request = asRecord(value);
        return downloadBase64(String(request.filename ?? 'export.md'), String(request.dataBase64 ?? ''), 'text/markdown;charset=utf-8');
      },
    },
    events: {
      on(name, listener) {
        let set = listeners.get(name);
        if (!set) {
          set = new Set();
          listeners.set(name, set);
        }
        set.add(listener);
        return () => set!.delete(listener);
      },
    },
  });
}
