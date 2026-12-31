import { AppError } from './types';

export interface WorkerReply<T> { result: T; bytes?: Uint8Array }
interface Pending { resolve: (value: WorkerReply<unknown>) => void; reject: (reason: unknown) => void }
let worker: Worker | undefined;
let ready: Promise<void> | undefined;
let cancelStartup: ((reason: unknown) => void) | undefined;
let sequence = 0;
const pending = new Map<number, Pending>();
let listener: (name: string, value: unknown) => void = () => undefined;

function stop(error: unknown): void {
  const cancel = cancelStartup; cancelStartup = undefined; cancel?.(error);
  worker?.terminate(); worker = undefined; ready = undefined;
  for (const task of pending.values()) task.reject(error);
  pending.clear();
}
export function resetBrowserWorker(): void { stop(new AppError('cancelled', 'Browser worker stopped')); }
export function onBrowserWorkerEvent(next: typeof listener): void { listener = next; }

async function start(): Promise<void> {
  if (ready) return ready;
  ready = new Promise<void>((resolve, reject) => {
    if (typeof Worker === 'undefined') { reject(new AppError('backend_unavailable', 'WebAssembly workers are unavailable')); return; }
    const instance = new Worker(new URL('./rta.worker.ts', import.meta.url), { type: 'module', name: 'RTA analysis' });
    worker = instance;
    const timer = window.setTimeout(() => { const error = new AppError('web_timeout', 'Browser worker did not start'); if (worker === instance) stop(error); reject(error); }, 60_000);
    cancelStartup = (error) => { window.clearTimeout(timer); reject(error); };
    instance.onerror = () => { window.clearTimeout(timer); const error = new AppError('backend_unavailable', 'Browser worker failed'); stop(error); reject(error); };
    instance.onmessage = ({ data }) => {
      if (data.type === 'ready') { window.clearTimeout(timer); cancelStartup = undefined; resolve(); return; }
      if (data.type === 'event') { listener(String(data.name), data.payload); return; }
      if (data.type === 'startup-error') { window.clearTimeout(timer); const error = new AppError('backend_unavailable', data.message); stop(error); reject(error); return; }
      const task = pending.get(data.id); if (!task) return;
      pending.delete(data.id);
      if (data.error) task.reject(new AppError(data.error.code || 'backend_error', data.error.message || 'Browser operation failed'));
      else task.resolve({ result: data.result, bytes: data.bytes });
    };
    instance.postMessage({ type: 'initialize', origin: window.location.origin });
  }).catch((error) => { ready = undefined; throw error; });
  return ready;
}

export async function browserCall<T>(method: string, payload: unknown = {}, bytes?: Uint8Array): Promise<WorkerReply<T>> {
  await start();
  if (!worker) throw new AppError('backend_unavailable', 'Browser worker stopped');
  const id = ++sequence;
  return new Promise<WorkerReply<T>>((resolve, reject) => {
    pending.set(id, { resolve: resolve as Pending['resolve'], reject });
    try { worker!.postMessage({ id, method, payload, bytes }, bytes ? [bytes.buffer as ArrayBuffer] : []); }
    catch (error) { pending.delete(id); reject(error); }
  });
}
