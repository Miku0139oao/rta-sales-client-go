import { AppError } from './types';
import { solveProofOfWork } from './proofOfWork';

let session: Promise<void> | undefined;
let validatedAt = 0;

async function readError(response: Response, fallback: string): Promise<AppError> {
  let code = [408, 504, 524].includes(response.status) ? 'web_timeout'
    : response.status === 429 ? 'rta_rate_limit'
    : fallback;
  let message = 'HTTP ' + response.status;
  try {
    const body = await response.json();
    if (body.error?.code) code = body.error.code;
    if (body.error?.message) message = body.error.message;
  } catch { /* Never render a proxy HTML response. */ }
  return new AppError(code, message);
}

async function relayFetch(method: 'POST' | 'DELETE'): Promise<void> {
  let response: Response;
  if (method === 'DELETE') {
    try { response = await fetch('/api/rta/session', { method, credentials: 'same-origin' }); }
    catch { throw new AppError('web_network', ''); }
    if (response.ok) return;
    throw await readError(response, 'web_unavailable');
  }
  // A session needs a fresh proof-of-work solution: fetch a challenge, solve it
  // off the main thread, then redeem it. This is what stops the relay being
  // driven by a plain script.
  let challenge: Response;
  try { challenge = await fetch('/api/rta/challenge', { credentials: 'same-origin' }); }
  catch { throw new AppError('web_network', ''); }
  if (!challenge.ok) throw await readError(challenge, 'web_unavailable');
  const puzzle = await challenge.json() as { challenge: string; difficulty: number };
  const nonce = await solveProofOfWork(puzzle.challenge, puzzle.difficulty);
  try {
    response = await fetch('/api/rta/session', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ challenge: puzzle.challenge, nonce }),
    });
  } catch { throw new AppError('web_network', ''); }
  if (response.ok) return;
  throw await readError(response, 'web_unavailable');
}

export function ensureRelaySession(): Promise<void> {
  if (session && (validatedAt === 0 || Date.now() - validatedAt < 5 * 60_000)) return session;
  validatedAt = 0;
  session = relayFetch('POST').then(() => { validatedAt = Date.now(); }).catch(error => { session = undefined; throw error; });
  return session;
}
export function invalidateRelaySession(): void { session = undefined; validatedAt = 0; }
export async function destroyRelaySession(force = false): Promise<void> {
  const known = Boolean(session);
  session = undefined; validatedAt = 0;
  if (!known && !force) return;
  await relayFetch('DELETE');
}
