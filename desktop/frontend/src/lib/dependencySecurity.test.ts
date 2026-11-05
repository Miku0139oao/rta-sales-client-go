import { describe, expect, it } from 'vitest';
import merge from 'deepmerge';
describe('patched build dependency', () => {
 it('copies own __proto__ keys without changing the returned object prototype', () => {
  const source = JSON.parse('{"__proto__":{"polluted":true}}');
  const result = merge(source, {});
  expect(Object.getPrototypeOf(result)).toBe(Object.prototype);
  expect((result as {polluted?: boolean}).polluted).toBeUndefined();
  expect(Object.prototype).not.toHaveProperty('polluted');
 });
 it('keeps normal nested compiler options and array merge behavior', () => {
  expect(merge({compilerOptions:{dev:true},extensions:['.svelte']},{compilerOptions:{css:'external'},extensions:['.svx']})).toEqual({compilerOptions:{dev:true,css:'external'},extensions:['.svelte','.svx']});
 });
});
