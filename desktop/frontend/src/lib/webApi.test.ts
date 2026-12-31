import { afterEach,beforeEach,describe,expect,it,vi } from 'vitest';
import { ensureRelaySession,destroyRelaySession,invalidateRelaySession } from './webApi';
import { solveProofOfWork } from './proofOfWork';

const CHALLENGE = 'a'.repeat(32);
const PUZZLE = JSON.stringify({ challenge: CHALLENGE, difficulty: 8 });

// The relay now issues a one-shot puzzle before a session exists, so every
// bootstrap is a GET challenge followed by a POST carrying the solution.
function relayStub(options: { puzzle?: () => Response; solve?: boolean } = {}) {
  return vi.fn(async (url: string, init?: RequestInit) => {
    if (url === '/api/rta/challenge') return (options.puzzle ?? (() => new Response(PUZZLE, { status: 200 })))();
    return new Response('{}', { status: 200 });
  });
}

beforeEach(()=>invalidateRelaySession());afterEach(()=>vi.unstubAllGlobals());

describe('minimal relay session',()=>{
 it('shares bootstrap without transmitting account/report data',async()=>{
  let finish!:()=>void;const gate=new Promise<void>(r=>{finish=r});
  const f=vi.fn(async(url:string,init?:RequestInit)=>{if(url==='/api/rta/challenge')return new Response(PUZZLE,{status:200});await gate;return new Response('{}',{status:200})});
  vi.stubGlobal('fetch',f);
  const a=ensureRelaySession(),b=ensureRelaySession();
  // Both callers share one bootstrap, but it starts with the challenge fetch.
  await vi.waitFor(()=>expect(f.mock.calls.some(([u])=>u==='/api/rta/session')).toBe(true));
  expect(f.mock.calls.filter(([u])=>u==='/api/rta/challenge')).toHaveLength(1);
  const [,sessionInit]=f.mock.calls.find(([u])=>u==='/api/rta/session')!;
  expect(sessionInit).toMatchObject({method:'POST',credentials:'same-origin'});
  const sent=JSON.parse(String(sessionInit!.body));
  expect(sent.challenge).toBe(CHALLENGE);
  expect(sent).toEqual({challenge:CHALLENGE,nonce:expect.any(String)});
  // The solution actually satisfies the server's hashing contract.
  const hash=new Uint8Array(await crypto.subtle.digest('SHA-256',new TextEncoder().encode(CHALLENGE+':'+sent.nonce)));
  expect(hash[0]).toBe(0);
  finish();await Promise.all([a,b]);await ensureRelaySession();
  expect(f.mock.calls.filter(([u])=>u==='/api/rta/session')).toHaveLength(1);
 });
 it('retries failed bootstrap without displaying HTML',async()=>{
  vi.stubGlobal('fetch',vi.fn().mockResolvedValue(new Response('<html>diagnostic</html>',{status:524})));
  await expect(ensureRelaySession()).rejects.toMatchObject({code:'web_timeout',message:'HTTP 524'});
  vi.stubGlobal('fetch',relayStub());
  await expect(ensureRelaySession()).resolves.toBeUndefined();
 });
 it('identifies network and structured capacity errors',async()=>{
  vi.stubGlobal('fetch',vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
  await expect(ensureRelaySession()).rejects.toMatchObject({code:'web_network'});
  vi.stubGlobal('fetch',vi.fn().mockResolvedValue(new Response(JSON.stringify({error:{code:'web_capacity',message:'Try later'}}),{status:503})));
  await expect(ensureRelaySession()).rejects.toMatchObject({code:'web_capacity'});
 });
 it('reports a rejected solution rather than silently retrying',async()=>{
  vi.stubGlobal('fetch',vi.fn(async(url:string)=>url==='/api/rta/challenge'
    ? new Response(PUZZLE,{status:200})
    : new Response(JSON.stringify({error:{code:'web_proof_invalid',message:'Proof of work is incorrect'}}),{status:400})));
  await expect(ensureRelaySession()).rejects.toMatchObject({code:'web_proof_invalid'});
 });
 it('clears the session before another bootstrap',async()=>{
  const f=relayStub();vi.stubGlobal('fetch',f);
  await ensureRelaySession();await destroyRelaySession();await ensureRelaySession();
  expect(f.mock.calls.map(([u,o])=>u==='/api/rta/challenge'?'CHALLENGE':o?.method)).toEqual(['CHALLENGE','POST','DELETE','CHALLENGE','POST']);
 });
});
