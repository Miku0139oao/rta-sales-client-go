import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
const require=createRequire(import.meta.url);
const merge=require('deepmerge');
const poisoned=merge(JSON.parse('{"__proto__":{"polluted":true}}'),{});
if(Object.getPrototypeOf(poisoned)!==Object.prototype || poisoned.polluted!==undefined) throw new Error('deepmerge security patch is missing');
const pkg=JSON.parse(readFileSync(new URL('../package.json',import.meta.url)));
if(pkg.patchedDependencies?.['deepmerge@4.3.1']!=='patches/deepmerge@4.3.1.patch') throw new Error('deepmerge patch must stay tracked');
const audit=spawnSync('bun',['audit','--json'],{encoding:'utf8',shell:process.platform==='win32'});
const output=(audit.stdout||'')+'\n'+(audit.stderr||'');
let entries;
for(const line of output.split(/\r?\n/)){try{const data=JSON.parse(line);if(data && typeof data==='object')entries=data;}catch{}}
if(!entries){if(audit.status===0){console.log(output.trim());process.exit(0);}throw new Error('Dependency audit did not return a usable report: '+output);}
const failures=[];let patched=0;
for(const [name,advisories] of Object.entries(entries)) for(const item of advisories){if(name==='deepmerge' && item.url?.endsWith('/GHSA-gcqx-w48m-w2h4'))patched++;else failures.push({name,...item});}
if(failures.length){console.error(JSON.stringify(failures,null,2));process.exit(1);}
console.log('Dependency audit passed; '+patched+' deepmerge advisory covered by the tracked patch and runtime regression proof.');
