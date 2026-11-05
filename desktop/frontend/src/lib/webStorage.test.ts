import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';
import { clearWebSnapshot, loadWebSnapshot, saveWebSnapshot, webStorageStatus, WEB_STORAGE_KEY, type WebSnapshot } from './webStorage';

function snapshot(rememberPassword = false): WebSnapshot {
  return {
    profiles: [{ id: 'profile-1', displayName: '店長', enabled: true, priority: 1, hasCredentials: true, rememberPassword, accountHint: 'sa••••01' }],
    secrets: { 'profile-1': { account: 'sa01', password: 'secret' } },
    manCodeGroups: [{ id: 'group-1', name: '保健', codes: ['123456'] }],
    analysis: null,
    articleNames: { '123456': '維他命' },
  };
}

async function reloadSnapshot(): Promise<WebSnapshot> {
  vi.resetModules();
  return (await import('./webStorage')).loadWebSnapshot();
}

beforeEach(() => {
  clearWebSnapshot();
  localStorage.clear();
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  clearWebSnapshot();
  localStorage.clear();
});

describe('web localStorage snapshot', () => {
  it('starts empty when nothing is stored', () => {
    expect(loadWebSnapshot()).toEqual({ profiles: [], secrets: {}, manCodeGroups: [], analysis: null, articleNames: {} });
  });

  it('only remembers credentials after explicit opt-in while preserving other settings', async () => {
    saveWebSnapshot(snapshot(true));
    const stored = JSON.parse(localStorage.getItem(WEB_STORAGE_KEY)!);
    expect(stored.storageVersion).toBe(2);
    expect(stored.secrets['profile-1']).toEqual({ account: 'sa01', password: 'secret' });
    const reloaded = await reloadSnapshot();
    expect(reloaded.profiles[0]).toMatchObject({ displayName: '店長', hasCredentials: true, rememberPassword: true });
    expect(reloaded.secrets['profile-1']).toEqual({ account: 'sa01', password: 'secret' });
    expect(reloaded.manCodeGroups).toEqual([{ id: 'group-1', name: '保健', codes: ['123456'] }]);
    expect(reloaded.articleNames).toEqual({ '123456': '維他命' });
  });

  it('keeps unchecked credentials in the current page but not across a reload', async () => {
    const saved = saveWebSnapshot(snapshot());
    expect(saved.secrets['profile-1']).toEqual({ account: 'sa01', password: 'secret' });
    expect(loadWebSnapshot().secrets['profile-1']).toEqual(saved.secrets['profile-1']);
    const stored = JSON.parse(localStorage.getItem(WEB_STORAGE_KEY)!);
    expect(stored.secrets).toEqual({});
    expect(stored.profiles[0].hasCredentials).toBe(false);
    const reloaded = await reloadSnapshot();
    expect(reloaded.profiles[0]).toMatchObject({ displayName: '店長', hasCredentials: false, rememberPassword: false });
    expect(reloaded.secrets).toEqual({});
  });

  it('migrates legacy passwords to this page only and immediately removes the permanent copy', async () => {
    const legacy = snapshot();
    delete legacy.profiles[0]!.rememberPassword;
    localStorage.setItem(WEB_STORAGE_KEY, JSON.stringify(legacy));
    expect(loadWebSnapshot().secrets['profile-1']).toEqual(legacy.secrets['profile-1']);
    expect(loadWebSnapshot().secrets['profile-1']).toEqual(legacy.secrets['profile-1']);
    expect(get(webStorageStatus)).toMatchObject({ migrated: true });
    expect(JSON.parse(localStorage.getItem(WEB_STORAGE_KEY)!).secrets).toEqual({});
    expect((await reloadSnapshot()).secrets).toEqual({});
  });

  it('retains useful memory state and makes quota/privacy failures visible', () => {
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new DOMException('full', 'QuotaExceededError'); });
    const saved = saveWebSnapshot(snapshot(true));
    expect(saved.secrets['profile-1']?.password).toBe('secret');
    expect(loadWebSnapshot().profiles[0]?.displayName).toBe('店長');
    expect(get(webStorageStatus)).toMatchObject({ error: true, operation: 'save' });
  });

  it('removes a previously remembered password when opt-out rewriting hits quota', () => {
    saveWebSnapshot(snapshot(true));
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new DOMException('full', 'QuotaExceededError'); });
    const saved = saveWebSnapshot(snapshot(false));
    expect(saved.secrets['profile-1']?.password).toBe('secret');
    expect(localStorage.getItem(WEB_STORAGE_KEY)).toBeNull();
    expect(get(webStorageStatus)).toMatchObject({ error: true, operation: 'save' });
  });

  it('does not claim clearing succeeded when persistent deletion is blocked', () => {
    saveWebSnapshot(snapshot(true));
    vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => { throw new DOMException('blocked', 'SecurityError'); });
    expect(() => clearWebSnapshot()).toThrow('blocked');
    expect(get(webStorageStatus)).toMatchObject({ error: true, operation: 'clear' });
    expect(loadWebSnapshot().secrets).toEqual({});
    expect(localStorage.getItem(WEB_STORAGE_KEY)).not.toBeNull();
  });

  it('drops malformed analysis and avoids duplicating report bytes in localStorage', () => {
    localStorage.setItem(WEB_STORAGE_KEY, JSON.stringify({ profiles: [], analysis: { operationId: 'truncated' } }));
    expect(loadWebSnapshot().analysis).toBeNull();
    expect(JSON.parse(localStorage.getItem(WEB_STORAGE_KEY)!).analysis).toBeNull();
  });

  it('treats prototype-shaped imported dictionary keys as data', () => {
    const raw = snapshot(true);
    raw.articleNames = JSON.parse('{"__proto__":"商品名稱","123456":"維他命"}');
    const saved = saveWebSnapshot(raw);
    expect(Object.hasOwn(saved.articleNames, '__proto__')).toBe(true);
    expect(saved.articleNames['__proto__']).toBe('商品名稱');
    expect(Object.getPrototypeOf(saved.articleNames)).toBeNull();
    expect(Object.getPrototypeOf({})).toBe(Object.prototype);
  });

  it('clears persistent and cached memory state', () => {
    saveWebSnapshot(snapshot(true));
    clearWebSnapshot();
    expect(localStorage.getItem(WEB_STORAGE_KEY)).toBeNull();
    expect(loadWebSnapshot().profiles).toEqual([]);
    expect(loadWebSnapshot().secrets).toEqual({});
  });
});
