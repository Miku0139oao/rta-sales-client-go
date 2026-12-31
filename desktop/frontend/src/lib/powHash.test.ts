import { describe, expect, it } from 'vitest';
import { createSolver, encodeNonce, NONCE_BYTES } from './powHash';

// The relay verifies with crypto/sha256 on the server, so this implementation
// must agree with Web Crypto byte for byte.
async function webCryptoDigest(input: string): Promise<Uint8Array> {
  return new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(input)));
}

describe('powHash', () => {
  it('matches Web Crypto for many prefixes and nonces', async () => {
    const prefixes = ['a'.repeat(32) + ':', 'b'.repeat(44), '', 'x:y:z:', '0123456789abcdef0123456789abcdef:'];
    for (const prefix of prefixes) {
      const solver = createSolver(prefix, 8);
      for (const counter of [0, 1, 7, 36, 1295, 45678, 987654]) {
        const nonce = encodeNonce(counter);
        expect(solver.digestOf(nonce)).toEqual(await webCryptoDigest(prefix + nonce));
      }
    }
  });

  it('encodes fixed-width base36 nonces', () => {
    for (const counter of [0, 1, 35, 36, 100000]) {
      expect(encodeNonce(counter)).toHaveLength(NONCE_BYTES);
      expect(encodeNonce(counter)).toMatch(/^[0-9a-z]+$/);
    }
    expect(encodeNonce(0)).toBe('00000000');
    expect(encodeNonce(35)).toBe('0000000z');
    expect(encodeNonce(36)).toBe('00000010');
  });

  it('finds a solution meeting the difficulty', async () => {
    const prefix = 'c'.repeat(32) + ':';
    const solver = createSolver(prefix, 12);
    const found = solver.search(0, 5_000_000);
    expect(found).not.toBeNull();
    const hash = await webCryptoDigest(prefix + found!.nonce);
    expect(hash[0]).toBe(0);
    expect(hash[1]! >> 4).toBe(0);
  });

  it('returns null when the searched range has no solution', () => {
    const solver = createSolver('d'.repeat(32) + ':', 30);
    expect(solver.search(0, 64)).toBeNull();
  });

  it('rejects prefixes that no longer fit in one block', () => {
    // prefix + 8-byte nonce + 0x80 must fit before the length field at byte 56.
    expect(() => createSolver('e'.repeat(48), 8)).toThrow(/too long/);
    expect(() => createSolver('e'.repeat(47), 8)).not.toThrow();
  });
});
