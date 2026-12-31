// Only this application's keys are removed; other same-origin tools are untouched.
const prefixes = ['rta-sales-', 'rta-table-columns-', 'rta-web-privacy-ack-', 'rta-report-history-'];
const CHANNEL = 'rta-local-data';

/**
 * Asks other open tabs to drop their in-memory copy.
 *
 * Without this a tab that is merely saving a setting, or finishing an
 * analysis, writes its stale snapshot back over the cleared state — accounts,
 * remembered passwords and the report all reappear on reload.
 */
export function announceLocalDataCleared(): void {
  try {
    const channel = new BroadcastChannel(CHANNEL);
    channel.postMessage('clear');
    channel.close();
  } catch {
    // Older browsers fall back to the storage event below.
  }
}

/** Returns an unsubscribe function. */
export function onLocalDataCleared(handler: () => void): () => void {
  let channel: BroadcastChannel | undefined;
  try {
    channel = new BroadcastChannel(CHANNEL);
    channel.onmessage = (event) => {
      if (event.data === 'clear') handler();
    };
  } catch {
    channel = undefined;
  }
  const onStorage = (event: StorageEvent) => {
    // Another tab removed the snapshot key: treat it as a clear.
    if (event.key === null) handler();
  };
  window.addEventListener('storage', onStorage);
  return () => {
    channel?.close();
    window.removeEventListener('storage', onStorage);
  };
}

export async function clearLocalBrowserData(): Promise<void> {
  const keys = Array.from({ length: localStorage.length }, (_, i) => localStorage.key(i));
  for (const key of keys) if (key && prefixes.some(prefix => key.startsWith(prefix))) localStorage.removeItem(key);
  await new Promise<void>((resolve, reject) => {
    if (typeof indexedDB === 'undefined') { resolve(); return; }
    const request = indexedDB.deleteDatabase('rta-sales-report-history-v1');
    request.onsuccess = () => resolve();
    request.onerror = () => reject(request.error);
    request.onblocked = () => reject(new Error('History database is blocked; close other tabs and retry'));
  });
  announceLocalDataCleared();
}
