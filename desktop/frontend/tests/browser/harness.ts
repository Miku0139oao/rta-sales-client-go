import { mount } from 'svelte';
import App from '../../src/App.svelte';
import AccountsPage from '../../src/lib/pages/AccountsPage.svelte';
import SettingsPage from '../../src/lib/pages/SettingsPage.svelte';
import AnalysisPage from '../../src/lib/pages/AnalysisPage.svelte';
import AnalysisDataTable from '../../src/lib/pages/AnalysisDataTable.svelte';
import { configureBackend } from '../../src/lib/backend';
import { defaultSettings } from '../../src/lib/settings';
import { translator } from '../../src/lib/i18n';
import { exportFixtureResult } from '../../src/lib/sales-report-export-fixture';
import { installMaterialIcons } from '../../src/lib/icons';
import '@material/web/button/filled-button.js';
import '@material/web/button/filled-tonal-button.js';
import '@material/web/button/outlined-button.js';
import '@material/web/button/text-button.js';
import '@material/web/iconbutton/icon-button.js';
import '@material/web/switch/switch.js';
import '@material/web/checkbox/checkbox.js';
import '@material/web/progress/linear-progress.js';
import '@material/web/progress/circular-progress.js';
import '../../src/app.css';

const state = (window as any).__qa = { saves: 0, clearCalls: 0, settings: null };
const profiles: any[] = [];
const report = exportFixtureResult(); report.complete = true; report.issues = []; report.periods?.forEach(p => { p.complete=true; p.issues=[]; });
configureBackend({ methods: {
 // Return copies: handing the page the same array the mock mutates makes the
 // page's own list change under it, and its post-save append duplicates a key.
 ListProfiles: async () => profiles.map(profile => ({ ...profile })),
 // Each save needs its own id: the page keys its list by profile id, and a
 // duplicate key throws each_key_duplicate, leaving the dialog stuck saving.
 CreateOrUpdateProfile: async (request: any) => { state.saves++; const existing=profiles.find(p=>p.id===request.id); const saved={...request,id:existing?.id ?? 'qa-profile-'+(profiles.length+1),priority:existing?.priority ?? profiles.length+1,hasCredentials:true}; const index=profiles.findIndex(p=>p.id===saved.id); if(index>=0) profiles[index]=saved; else profiles.push(saved); return saved; },
 ListManCodeGroups: async () => [],
 LoadSalesAnalysisSnapshot: async () => ({ result: report, profileId: 'qa-profile', savedAt: '2026-08-17T00:00:00Z' }),
 ListSalesAnalysisStores: async () => report.stores,
 GetLatestArticleNames: async () => ({}),
 ClearLocalData: async () => { state.clearCalls++; },
 } });
const target=document.getElementById('app')!; const scenario=new URLSearchParams(location.search).get('scenario');
const t=translator('zh-TW'); const settings={...defaultSettings,theme:'light' as const};
if(scenario==='accounts') mount(AccountsPage,{target,props:{t,locale:'zh-TW'}});
else if(scenario==='settings') mount(SettingsPage,{target,props:{t,settings,onChange:(next:any)=>state.settings=next,onThemeChange:()=>{}}});
else if(scenario==='table') mount(AnalysisDataTable,{target,props:{t:translator('en'),locale:'en',onSort:()=>{},table:{id:'qa-large',name:'Long product report',columns:[{id:'product',label:'Product',format:'text'},{id:'sales',label:'Sales',format:'money'}],rows:Array.from({length:3000},(_,index)=>({cells:['Product '+index+' 非常長的商品名稱'.repeat(15),index],secondary:{0:'非常長的品牌說明'.repeat(10)},product:{column:0,code:String(index),name:'Product '+index}}))}}});
else if(scenario==='analysis') { profiles.push({id:'qa-profile',displayName:'QA account',enabled:true,priority:1,hasCredentials:true}); mount(AnalysisPage,{target,props:{t,settings,onGoToAccounts:()=>{}}}); }
else { localStorage.setItem('rta-web-privacy-ack-v3','1');localStorage.setItem('rta-sales-desktop-settings-v2',JSON.stringify(settings));mount(App,{target}); }
installMaterialIcons();
