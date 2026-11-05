/// <reference lib="webworker" />
declare const self: DedicatedWorkerGlobalScope;
type GoResult = { json: string; bytes?: Uint8Array };
type Runtime = typeof globalThis & {
  Go: new () => { importObject: WebAssembly.Imports; run: (instance: WebAssembly.Instance) => Promise<void> };
  rtaWasmCall: (method: string, json: string, bytes?: Uint8Array) => Promise<GoResult>;
  rtaWasmReady: () => void;
  rtaWasmEvent: (name: string, json: string) => void;
};
const runtime = globalThis as Runtime;
let initialized: Promise<void> | undefined;
function errorCode(message: string): string {
  return message.includes('web_session_expired') ? 'web_session_expired' : /cancel/i.test(message) ? 'cancelled' : /already running|operation is running|still stopping/i.test(message) ? 'operation_busy'
    : /credentials are required/i.test(message) ? 'credentials_required' : /no longer available/i.test(message) ? 'analysis_expired'
      : /429|rate limit/i.test(message) ? 'rta_rate_limit' : 'backend_error';
}
async function initialize(origin: string): Promise<void> {
  // Runtime and wasm are emitted together by the pinned Go toolchain build.
  const runtimeURL = new URL('/wasm/wasm_exec.js', origin).href;
  await import(/* @vite-ignore */ runtimeURL);
  const ready = new Promise<void>((resolve) => { runtime.rtaWasmReady = resolve; });
  runtime.rtaWasmEvent = (name, json) => self.postMessage({ type: 'event', name, payload: JSON.parse(json) });
  const go = new runtime.Go();
  const response = await fetch(new URL('/wasm/rta-browser.wasm', origin));
  if (!response.ok) throw new Error('Unable to load the browser engine');
  const instance = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
  void go.run(instance.instance).catch(() => self.postMessage({ type: 'startup-error', message: 'Browser engine stopped' }));
  await ready;
  await runtime.rtaWasmCall('Initialize', JSON.stringify({ origin }));
  self.postMessage({ type: 'ready' });
}
self.onmessage = async ({ data }) => {
  if (data.type === 'initialize') {
    initialized = initialize(data.origin).catch((error) => { self.postMessage({ type: 'startup-error', message: String(error.message || error) }); throw error; });
    void initialized.catch(() => undefined);
    return;
  }
  try {
    await initialized;
    const result = await runtime.rtaWasmCall(data.method, JSON.stringify(data.payload ?? {}), data.bytes);
    self.postMessage({ id: data.id, result: JSON.parse(result.json), bytes: result.bytes }, result.bytes ? [result.bytes.buffer as ArrayBuffer] : []);
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    self.postMessage({ id: data.id, error: { code: errorCode(message), message } });
  }
};
export {};
