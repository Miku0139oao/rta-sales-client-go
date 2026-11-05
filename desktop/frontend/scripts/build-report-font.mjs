import { readFileSync, writeFileSync, existsSync } from 'node:fs';
import { createHash } from 'node:crypto';
const asset = new URL('../src/lib/assets/',import.meta.url);
const source=readFileSync(new URL('NotoSansTC-Regular.ttf',asset));
const corpus=['i18n.ts','sales-report-pdf.ts','sales-report-export-fixture.ts'].map(name=>readFileSync(new URL('../src/lib/'+name,import.meta.url),'utf8')).join('')+Array.from({length:95},(_,i)=>String.fromCharCode(i+32)).join('');
const codes=[...new Set([...corpus].map(c=>c.codePointAt(0)))].filter(n=>n>=32).sort((a,b)=>a-b);
const hash=createHash('sha256').update(source).update(JSON.stringify(codes)).digest('hex');
const metadata=new URL('report-font-coverage.json',asset);
if(existsSync(metadata)&&existsSync(new URL('NotoSansTC-Common.ttf',asset))&&JSON.parse(readFileSync(metadata)).sourceHash===hash)process.exit(0);
const {instance}=await WebAssembly.instantiate(readFileSync(new URL('../node_modules/harfbuzzjs/dist/harfbuzz-subset.wasm',import.meta.url)));
const hb=instance.exports;const pointer=hb.malloc(source.length);new Uint8Array(hb.memory.buffer).set(source,pointer);
let blob=0,face=0,input=0,subset=0,result=0;
try {
 blob=hb.hb_blob_create(pointer,source.length,2,0,0);face=hb.hb_face_create(blob,0);input=hb.hb_subset_input_create_or_fail();
 hb.hb_subset_input_set_flags(input,1);hb.hb_subset_input_pin_all_axes_to_default(input);const set=hb.hb_subset_input_unicode_set(input);for(const code of codes)hb.hb_set_add(set,code);
 subset=hb.hb_subset_or_fail(face,input);if(!subset)throw Error('Common report font subset failed');
 result=hb.hb_face_reference_blob(subset);const length=hb.hb_blob_get_length(result),offset=hb.hb_blob_get_data(result,0);
 const bytes=new Uint8Array(length);bytes.set(new Uint8Array(hb.memory.buffer,offset,length));writeFileSync(new URL('NotoSansTC-Common.ttf',asset),bytes);
 writeFileSync(metadata,JSON.stringify({sourceHash:hash,codepoints:codes})+'\n');console.log('Common report font: '+length+' bytes, '+codes.length+' requested glyphs');
} finally {if(result)hb.hb_blob_destroy(result);if(subset)hb.hb_face_destroy(subset);if(input)hb.hb_subset_input_destroy(input);if(face)hb.hb_face_destroy(face);if(blob)hb.hb_blob_destroy(blob);hb.free(pointer);}
