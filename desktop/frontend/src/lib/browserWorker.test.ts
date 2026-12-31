import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { browserCall, resetBrowserWorker, onBrowserWorkerEvent } from './browserWorker';

class FakeWorker {
  static instances: FakeWorker[] = [];
  onmessage?: (event: { data: unknown }) => void;
  onerror?: () => void;
  postMessage = vi.fn();
  terminate = vi.fn();
  constructor() { FakeWorker.instances.push(this); }
  message(data: unknown) { this.onmessage?.({ data }); }
}
beforeEach(() => { FakeWorker.instances = []; vi.stubGlobal('Worker', FakeWorker); });
afterEach(() => { resetBrowserWorker(); vi.unstubAllGlobals(); vi.useRealTimers(); });
describe('browser worker lifecycle', () => {
  it('shares startup and correlates responses, events and transferable bytes', async () => {
    const event = vi.fn(); onBrowserWorkerEvent(event);
    const first = browserCall('ScanWorkbook', { inputPath: 'local:1' });
    const bytes = new Uint8Array([1,2]); const second = browserCall('PutFile', {}, bytes);
    expect(FakeWorker.instances).toHaveLength(1); const worker = FakeWorker.instances[0]!;
    worker.message({ type: 'ready' }); await vi.waitFor(() => expect(worker.postMessage).toHaveBeenCalledTimes(3));
    const a = worker.postMessage.mock.calls[1]![0], b = worker.postMessage.mock.calls[2]![0];
    worker.message({ type: 'event', name: 'progress', payload: { current: 1 } });
    worker.message({ id: b.id, result: 'put' }); worker.message({ id: a.id, result: 'scan' });
    expect((await first).result).toBe('scan'); expect((await second).result).toBe('put');
    expect(worker.postMessage.mock.calls[2]![1]).toEqual([bytes.buffer]); expect(event).toHaveBeenCalledWith('progress', { current: 1 });
  });
  it('rejects a pending startup immediately when reset and starts a new worker', async () => {
    const old = browserCall('Configure').catch(error => error);
    resetBrowserWorker(); expect((await old).code).toBe('cancelled');
    const next = browserCall('Configure'); const worker = FakeWorker.instances[1]!;
    worker.message({ type: 'ready' }); await vi.waitFor(() => expect(worker.postMessage).toHaveBeenCalledTimes(2));
    const request = worker.postMessage.mock.calls[1]![0]; worker.message({ id: request.id, result: null });
    await expect(next).resolves.toEqual({ result: null, bytes: undefined }); expect(worker.terminate).not.toHaveBeenCalled();
  });
  it('rejects in-flight requests after a runtime failure', async () => {
    const pending = browserCall('Analyze').catch(error => error); const worker = FakeWorker.instances[0]!;
    worker.message({ type: 'ready' }); await vi.waitFor(() => expect(worker.postMessage).toHaveBeenCalledTimes(2)); worker.onerror?.();
    expect((await pending).code).toBe('backend_unavailable'); expect(worker.terminate).toHaveBeenCalledTimes(1);
  });
});
