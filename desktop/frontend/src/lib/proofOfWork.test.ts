import { describe, expect, it, vi, afterEach } from 'vitest';
import { solveProofOfWork } from './proofOfWork';

// The solver runs in a Worker on the real page; under jsdom there is no Worker
// implementation, so these exercise the inline fallback and verify the exact
// hashing contract the Go server enforces (sha256(challenge + ':' + nonce)).
function leadingZeroBits(hash: Uint8Array): number {
  let bits = 0;
  for (const byte of hash) {
    if (byte === 0) { bits += 8; continue; }
    bits += Math.clz32(byte) - 24;
    break;
  }
  return bits;
}

async function solvedBits(challenge: string, nonce: string): Promise<number> {
  const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(challenge + ':' + nonce)));
  return leadingZeroBits(hash);
}

describe('solveProofOfWork', () => {
  afterEach(() => { vi.unstubAllGlobals(); });

  it('finds a nonce meeting the requested difficulty', async () => {
    const challenge = 'a'.repeat(32);
    const nonce = await solveProofOfWork(challenge, 10);
    expect(nonce).toMatch(/^[0-9a-z]+$/);
    expect(await solvedBits(challenge, nonce)).toBeGreaterThanOrEqual(10);
  });

  it('uses the inline path when Worker is unavailable', async () => {
    vi.stubGlobal('Worker', undefined);
    const challenge = 'b'.repeat(32);
    const nonce = await solveProofOfWork(challenge, 8);
    expect(await solvedBits(challenge, nonce)).toBeGreaterThanOrEqual(8);
  });

  it('refuses to run without Web Crypto', async () => {
    vi.stubGlobal('crypto', undefined);
    await expect(solveProofOfWork('c'.repeat(32), 8)).rejects.toThrow(/Web Crypto/);
  });

  it('produces a solution for difficulty 0 immediately', async () => {
    await expect(solveProofOfWork('d'.repeat(32), 0)).resolves.toBe('00000000');
  });
});
