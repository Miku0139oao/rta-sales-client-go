import { test, expect } from '@playwright/test';
async function open(page: import('@playwright/test').Page, scenario: string) {
// Vite appends `?t=` after HMR/dependency re-optimisation, so match the path
// with any query string; a bare `**/src/main.ts` glob silently lets the real
// application boot instead of the QA harness.
await page.route(/\/src\/main\.ts(?:\?.*)?$/, route => route.fulfill({ contentType: 'text/javascript', body: 'import "/tests/browser/harness.ts";' }));
 await page.goto('/?scenario='+scenario);
}
test('Material click and Enter each submit once, and remember-password defaults off', async ({page}) => {
 await open(page,'accounts');
 await page.getByRole('button',{name:'新增帳號',exact:true}).first().click();
 await expect(page.getByRole('checkbox',{name:'在此瀏覽器記住密碼'})).not.toBeChecked();
 await page.getByLabel('顯示名稱',{exact:true}).fill('First');await page.getByLabel('帳號',{exact:true}).fill('account');await page.getByLabel('密碼',{exact:true}).fill('secret');
 await page.getByRole('button',{name:'儲存',exact:true}).click();await expect.poll(()=>page.evaluate(()=>(window as any).__qa.saves)).toBe(1);
 await page.getByRole('button',{name:'新增帳號',exact:true}).first().click();await page.getByLabel('顯示名稱',{exact:true}).fill('Second');await page.getByLabel('帳號',{exact:true}).fill('account');await page.getByLabel('密碼',{exact:true}).fill('secret');
 await page.getByLabel('密碼',{exact:true}).press('Enter');await expect.poll(()=>page.evaluate(()=>(window as any).__qa.saves)).toBe(2);
});
test('theme has one accessible button and one keyboard stop',async({page})=>{
 await open(page,'shell');const theme=page.getByRole('button',{name:'切換為深色主題',exact:true});await expect(theme).toHaveCount(1);
 await page.locator('.brand').focus();await page.keyboard.press('Tab');await expect(theme).toBeFocused();await page.keyboard.press('Tab');await expect(theme).not.toBeFocused();
 await theme.click();await expect(page.locator('html')).toHaveAttribute('data-theme','dark');
});
test('virtual rows stay aligned with long names at normal and 200% zoom',async({page})=>{
 await page.setViewportSize({width:1280,height:900});await open(page,'table');
 const rows=page.locator('tr.virtual-row');await expect(rows.first()).toBeVisible();expect(await rows.count()).toBeLessThan(40);
 for(const zoom of [1,2]) {await page.evaluate(value=>{document.body.style.zoom=String(value)},zoom);await page.waitForTimeout(100);const heights=await rows.evaluateAll(nodes=>nodes.map(node=>node.getBoundingClientRect().height));for(const height of heights) expect(Math.abs(height-64*zoom)).toBeLessThanOrEqual(2);}
 await page.locator('.table-scroll').evaluate(node=>node.scrollTop=node.scrollHeight);await expect(page.getByRole('button',{name:'View product details: Product 2999'})).toBeVisible();
});
test('390px report chips have finger-sized targets and every tab controls a panel',async({page})=>{
 await page.setViewportSize({width:390,height:844});await open(page,'analysis');await expect(page.locator('.analysis-search input')).toBeVisible();await page.locator('.analysis-search input').fill('0200001');const chip=page.locator('.filter-chip').first();await expect(chip).toBeVisible();expect((await chip.boundingBox())!.height).toBeGreaterThanOrEqual(44);
 for(const tab of await page.getByRole('tab').all()){const id=await tab.getAttribute('aria-controls');expect(id).toBeTruthy();await expect(page.locator('[id="'+id+'"]')).toHaveCount(1);}
 await page.screenshot({path:'test-results/mobile-report.png',fullPage:true});
});

test('real Go WebAssembly worker generates a workbook locally',async({page})=>{
 await open(page,'settings');const relayRequests:string[]=[];page.on('request',request=>{if(new URL(request.url()).pathname.startsWith('/api/'))relayRequests.push(request.url());});
 const result=await page.evaluate(async()=>{const worker=await import('/src/lib/browserWorker.ts');await worker.browserCall('Configure',{profiles:[],secrets:{}});const reply=await worker.browserCall('BuildSalesAnalysisWorkbook',{filename:'browser-smoke.xlsx',context:['Browser worker smoke'],sheets:[{name:'Local',columns:[{id:'name',label:'Product',format:'text'},{id:'sales',label:'Sales',format:'money'}],rows:[['範例商品',42]]}]});return {header:Array.from(reply.bytes!.slice(0,4)),length:reply.bytes!.length};});
 expect(result.header.slice(0,2)).toEqual([80,75]);expect(result.length).toBeGreaterThan(1000);expect(relayRequests).toEqual([]);
});
