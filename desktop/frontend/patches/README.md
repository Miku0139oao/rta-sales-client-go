# deepmerge 4.3.1 security patch

The Svelte Vite plugin still depends on deepmerge 4.3.1. GHSA-gcqx-w48m-w2h4 has no published package fix. The tracked Bun patch changes both destination assignments to define own data properties, including in the distributed CommonJS/UMD entry points. This preserves normal merges without invoking the inherited __proto__ setter. The original MIT license remains in the package.

bun run audit:dependencies runs the upstream audit and a live reproduction against the installed module. It exempts only this exact advisory after verifying the patch is configured and the reproduction is safe. Every other advisory still fails CI. dependencySecurity.test.ts also covers the reproduction and normal compiler-option merging.
