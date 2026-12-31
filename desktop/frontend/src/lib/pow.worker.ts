/**
 * Runs inside a dedicated Worker. Kept as a real module file (not a blob URL)
 * so the site's `worker-src 'self'` CSP allows it.
 */
import { createSolver } from './powHash';

declare const self: DedicatedWorkerGlobalScope;

const BATCH = 100_000;

self.onmessage = ({ data }: MessageEvent<{ challenge: string; difficulty: number }>) => {
  const solver = createSolver(data.challenge + ':', data.difficulty);
  let counter = 0;
  for (;;) {
    const found = solver.search(counter, BATCH);
    if (found) {
      self.postMessage({ nonce: found.nonce });
      return;
    }
    counter += BATCH;
  }
};

export {};
