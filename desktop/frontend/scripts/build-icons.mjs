import { readFileSync, writeFileSync } from 'node:fs';
const manifest=JSON.parse(readFileSync(new URL('../src/lib/assets/material-icons.json',import.meta.url)));
const base='.material-symbols-rounded { font-family: inherit; font-size: 0 !important; display: inline-block; width: var(--icon-size, 24px); height: var(--icon-size, 24px); line-height: 1; vertical-align: middle; flex-shrink: 0; overflow: hidden; }\n.material-symbols-rounded::before { content: ""; display: block; width: 100%; height: 100%; background: currentColor; mask: var(--material-icon) center / contain no-repeat; }\n';
const rules=Object.entries(manifest.icons).map(([name,svg])=>'.material-symbols-rounded[data-icon="'+name+'"] { --material-icon: url("data:image/svg+xml,'+encodeURIComponent(svg)+'"); }').join('\n');
writeFileSync(new URL('../src/lib/assets/material-icons.css',import.meta.url),base+rules+'\n');
