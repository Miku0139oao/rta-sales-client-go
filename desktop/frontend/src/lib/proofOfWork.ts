/**
 * Proof-of-work solver for relay session creation.
 *
 * The relay requires sha256(challenge + ":" + nonce) to have `difficulty`
 * leading zero bits. Searching runs in a dedicated Worker so the dialog stays
 * responsive; browsers that block Workers fall back to a yielding main-thread
 * loop. Both paths share the same single-block SHA-256 in powHash.ts.
 */
import { createSolver } from './powHash';

const INLINE_BATCH = 20_000;
const TIMEOUT_MS = 60_000;

export async function solveProofOfWork(challenge: string, difficulty: number): Promise<string> {
  if (typeof crypto === 'undefined' || !crypto.subtle) {
    throw new Error('Web Crypto is unavailable, so the browser cannot solve the challenge');
  }
  if (typeof Worker !== 'undefined') {
    try {
      return await solveInWorker(challenge, difficulty);
    } catch {
      // A blocked Worker (CSP, extension) must not stop the app from loading.
    }
  }
  return solveInline(challenge, difficulty);
}

function solveInWorker(challenge: string, difficulty: number): Promise<string> {
  return new Promise((resolve, reject) => {
    // A real module file rather than a blob URL, so the site's
    // `worker-src 'self'` CSP allows it from a single origin.
    const worker = new Worker(new URL('./pow.worker.ts', import.meta.url), { type: 'module', name: 'RTA proof of work' });
    let settled = false;
    const finish = (value?: string, error?: unknown) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      worker.terminate();
      if (error) reject(error); else resolve(value!);
    };
    const timer = setTimeout(() => finish(undefined, new Error('Proof of work timed out')), TIMEOUT_MS);
    worker.onerror = () => finish(undefined, new Error('Proof of work failed'));
    worker.onmessage = ({ data }) => {
      if (typeof data?.nonce === 'string') finish(data.nonce);
    };
    worker.postMessage({ challenge, difficulty });
  });
}

async function solveInline(challenge: string, difficulty: number): Promise<string> {
  const solver = createSolver(challenge + ':', difficulty);
  const started = Date.now();
  let counter = 0;
  for (;;) {
    const found = solver.search(counter, INLINE_BATCH);
    if (found) return found.nonce;
    counter += INLINE_BATCH;
    if (Date.now() - started > TIMEOUT_MS) throw new Error('Proof of work timed out');
    // Yield so the page keeps painting between batches.
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
