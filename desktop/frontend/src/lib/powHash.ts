/**
 * Single-block SHA-256 for the proof-of-work search loop.
 *
 * `crypto.subtle.digest` costs a promise round-trip per attempt, which caps the
 * search near 200k hashes/second — several seconds at difficulty 20. Every
 * message here is "prefix + fixed-width nonce" and always fits in one 64-byte
 * block, so the block, schedule and state buffers are reused and only the
 * compression function runs per attempt.
 */
const K = new Uint32Array([
  0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
  0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
  0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
  0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
  0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
  0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
  0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
  0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
]);
const IV = new Uint32Array([
  0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
]);

/** Nonce width in bytes. Fixed width keeps every message the same length. */
export const NONCE_BYTES = 8;
const DIGITS = '0123456789abcdefghijklmnopqrstuvwxyz';

export function encodeNonce(counter: number): string {
  let value = counter >>> 0;
  let out = '';
  for (let index = 0; index < NONCE_BYTES; index += 1) {
    out = DIGITS[value % 36] + out;
    value = Math.floor(value / 36);
  }
  return out;
}

function rotateRight(value: number, bits: number): number {
  return (value >>> bits) | (value << (32 - bits));
}
export interface POWSolution { nonce: string; counter: number }

/**
 * Prepares a reusable search over `prefix`. Throws when the prefix is too long
 * to leave room for the nonce and padding inside a single block.
 */
export function createSolver(prefix: string, difficulty: number) {
  const prefixBytes = new TextEncoder().encode(prefix);
  const total = prefixBytes.length + NONCE_BYTES;
  if (total > 55) throw new Error('proof-of-work prefix is too long');
  const block = new Uint8Array(64);
  block.set(prefixBytes, 0);
  // The padding byte sits immediately after the nonce, so it must be written
  // after each nonce is stored, not once at construction: `total` overlaps the
  // nonce region whenever the prefix is shorter than a full block.
  // SHA-256 appends a 64-bit big-endian bit length in the final 8 bytes, so
  // for any message shorter than 2^29 bits the low word lands in W[15] and the
  // high word in W[14]. Writing the length at byte 56 instead puts it in W[14]
  // and silently produces a different digest.
  const bitLength = total * 8;
  block[56] = 0;
  block[57] = 0;
  block[58] = 0;
  block[59] = 0;
  block[60] = (bitLength >>> 24) & 0xff;
  block[61] = (bitLength >>> 16) & 0xff;
  block[62] = (bitLength >>> 8) & 0xff;
  block[63] = bitLength & 0xff;
  const W = new Uint32Array(64);
  const state = new Uint32Array(8);

  function compress(): void {
    for (let index = 0; index < 16; index += 1) {
      W[index] = (block[index * 4]! << 24) | (block[index * 4 + 1]! << 16) | (block[index * 4 + 2]! << 8) | block[index * 4 + 3]!;
    }
    for (let index = 16; index < 64; index += 1) {
      const first = W[index - 15]!;
      const second = W[index - 2]!;
      const s0 = rotateRight(first, 7) ^ rotateRight(first, 18) ^ (first >>> 3);
      const s1 = rotateRight(second, 17) ^ rotateRight(second, 19) ^ (second >>> 10);
      W[index] = (W[index - 16]! + s0 + W[index - 7]! + s1) | 0;    }
    let a = IV[0]!, b = IV[1]!, c = IV[2]!, d = IV[3]!, e = IV[4]!, f = IV[5]!, g = IV[6]!, h = IV[7]!;
    for (let index = 0; index < 64; index += 1) {
      const sum1 = rotateRight(e, 6) ^ rotateRight(e, 11) ^ rotateRight(e, 25);
      const choice = (e & f) ^ (~e & g);
      const temp1 = (h + sum1 + choice + K[index]! + W[index]!) | 0;
      const sum0 = rotateRight(a, 2) ^ rotateRight(a, 13) ^ rotateRight(a, 22);
      const majority = (a & b) ^ (a & c) ^ (b & c);
      const temp2 = (sum0 + majority) | 0;
      h = g; g = f; f = e; e = (d + temp1) | 0;
      d = c; c = b; b = a; a = (temp1 + temp2) | 0;
    }
    state[0] = (IV[0]! + a) | 0; state[1] = (IV[1]! + b) | 0;
    state[2] = (IV[2]! + c) | 0; state[3] = (IV[3]! + d) | 0;
    state[4] = (IV[4]! + e) | 0; state[5] = (IV[5]! + f) | 0;
    state[6] = (IV[6]! + g) | 0; state[7] = (IV[7]! + h) | 0;
  }

  /** True when the first `difficulty` bits of the current digest are zero. */
  function meetsDifficulty(): boolean {
    const fullBytes = difficulty >> 3;
    for (let index = 0; index < fullBytes; index += 1) {
      const word = state[index >> 2]!;
      if (((word >>> (24 - (index & 3) * 8)) & 0xff) !== 0) return false;
    }
    const remainder = difficulty & 7;
    if (remainder === 0) return true;
    const word = state[fullBytes >> 2]!;
    const byte = (word >>> (24 - (fullBytes & 3) * 8)) & 0xff;
    return (byte & ((0xff << (8 - remainder)) & 0xff)) === 0;
  }

  function setNonce(counter: number): void {
    let value = counter >>> 0;
    for (let index = NONCE_BYTES - 1; index >= 0; index -= 1) {
      block[prefixBytes.length + index] = DIGITS.charCodeAt(value % 36);
      value = Math.floor(value / 36);
    }
    block[total] = 0x80;
  }

  return {
    /** Returns the first solution in [start, start+count), or null. */
    search(start: number, count: number): POWSolution | null {
      for (let offset = 0; offset < count; offset += 1) {
        const counter = start + offset;
        setNonce(counter);
        compress();
        if (meetsDifficulty()) return { nonce: encodeNonce(counter), counter };
      }
      return null;
    },
    /** Full digest of a nonce, for tests against Web Crypto. */
    digestOf(nonce: string): Uint8Array {
      const bytes = new TextEncoder().encode(nonce);
      if (bytes.length !== NONCE_BYTES) throw new Error('nonce must be exactly ' + NONCE_BYTES + ' bytes');
      block.set(bytes, prefixBytes.length);
      block[total] = 0x80;
      compress();
      const out = new Uint8Array(32);
      for (let index = 0; index < 8; index += 1) {
        const word = state[index]!;
        out[index * 4] = (word >>> 24) & 0xff;
        out[index * 4 + 1] = (word >>> 16) & 0xff;
        out[index * 4 + 2] = (word >>> 8) & 0xff;
        out[index * 4 + 3] = word & 0xff;
      }
      return out;
    },
  };
}
