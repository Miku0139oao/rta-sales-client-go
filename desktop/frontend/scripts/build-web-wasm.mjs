import { spawnSync } from 'node:child_process';
import { chmodSync, copyFileSync, existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { gzipSync } from 'node:zlib';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const frontend = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const root = resolve(frontend, '../..');
const output = resolve(frontend, '.web-assets');
mkdirSync(output, { recursive: true });

// Go's module cache marks wasm_exec.js read-only on Windows. The runtime is a
// generated artifact of this repository, so make it replaceable before copying
// instead of inheriting the cache's read-only attribute.
function removeReadOnly(path) {
  if (!existsSync(path)) return;
  try {
    chmodSync(path, 0o644);
  } catch {
    // Best effort: the copy below reports the real failure.
  }
  try {
    rmSync(path, { force: true });
  } catch {
    // Best effort: the copy below reports the real failure.
  }
}

const wasmPath = resolve(output, 'rta-browser.wasm');
const runtimePath = resolve(output, 'wasm_exec.js');
const gzipPath = `${wasmPath}.gz`;
for (const path of [wasmPath, runtimePath, gzipPath]) removeReadOnly(path);

const go = process.env.RTA_GO_BINARY || 'go';
const built = spawnSync(go, ['build', '-trimpath', '-ldflags=-s -w', '-o', wasmPath, './cmd/rta-browser'], {
  cwd: root, env: { ...process.env, GOOS: 'js', GOARCH: 'wasm', CGO_ENABLED: '0' }, stdio: 'inherit',
});
if (built.status !== 0) process.exit(built.status ?? 1);

const goroot = spawnSync(go, ['env', 'GOROOT'], { encoding: 'utf8' });
if (goroot.status !== 0) throw new Error('Unable to find the pinned Go runtime');
copyFileSync(resolve(goroot.stdout.trim(), 'lib/wasm/wasm_exec.js'), runtimePath);
// Windows CopyFileW inherits the source attributes, so drop the read-only flag
// that the Go module cache carries onto the checked-out build artifact.
chmodSync(runtimePath, 0o644);

// The server prefers this sidecar when the browser accepts gzip, which cuts the
// first-load transfer roughly in half. Both files are rebuilt together so the
// runtime, binary and compressed copy always come from the same Go toolchain.
writeFileSync(gzipPath, gzipSync(readFileSync(wasmPath), { level: 9 }));
console.log(`WebAssembly runtime written to ${output}`);
