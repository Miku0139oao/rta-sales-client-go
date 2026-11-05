# Web build and validation

Use Go 1.26.10, Bun 1.3.14 and Node 22.23.4 (Node 22.14 is also supported locally). From desktop/frontend, run bun install --frozen-lockfile then bun run verify. Web builds generate the Go worker, its matching wasm_exec.js and a gzip sidecar for it, include only the fixed /wasm/ assets in the Web output, and leave desktop assets independent. The generator clears read-only attributes left by the Go module cache so repeated builds on Windows succeed. scripts/build-web.ps1 packages the static site and relay without deployment credentials.

For UI verification, run bunx playwright install chromium on Linux and bun run test:browser. Windows uses the installed Edge channel. Tests use real Material components and synthetic data; they cover click/Enter submission, theme keyboard focus, 390px touch targets, tab-panel references and virtual rows at 200% zoom. Failure traces and screenshots are in ignored test-results/.

The production relay serves the CSP and API security headers. It accepts only fixed RTA endpoint actions, not arbitrary URLs or workbook uploads. Host-specific reverse-proxy configuration and credentials stay outside this repository. Never log RTA login URLs, query strings, Cookie values or relay request bodies.

Application icons are official Material Symbols Rounded SVGs pinned to the revision in material-icons.json, with the upstream Apache license preserved. The PDF common font is reproducibly generated from interface/report/fixture text, with a coverage manifest; any missing requested character selects the complete font before final subsetting.

Dependency audit is part of verify and runs on pull requests. The only advisory exception is the proven, tracked deepmerge patch described in desktop/frontend/patches/README.md.
