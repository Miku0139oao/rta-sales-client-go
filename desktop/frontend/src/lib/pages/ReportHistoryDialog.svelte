<script lang="ts">
  import ErrorText from '../ErrorText.svelte';
  import { numberFormatter } from '../formatters';
  import { onMount } from 'svelte';
  import { modal } from '../modal';
  import { compareHistory, listHistory, deleteHistory, saveHistory, type HistoryReport } from '../reportHistory';
  import { downloadText } from '../webDownloads';
  import { translator, errorMessage } from '../i18n';
  export let locale: string;
  export let current: HistoryReport | undefined;
  export let onClose: () => void;
  let reports: HistoryReport[] = [];
  let left = '__current',
    right = '';
  let busy = false,
    error = '',
    notice = '',
    deleting = '';
  $: t = translator(locale === 'en' ? 'en' : 'zh-TW');
  $: a = left === '__current' ? current : reports.find((report) => report.id === left);
  $: b = reports.find((report) => report.id === right);
  $: comparison = a && b ? compareHistory(a, b) : undefined;
  const money = (value: number) => numberFormatter(locale, { style: 'currency', currency: 'HKD' }).format(value);
  async function reload() {
    reports = await listHistory();
    if (!current && !reports.some((report) => report.id === left)) left = reports[0]?.id ?? '';
    if (!reports.some((report) => report.id === right)) right = reports.find((report) => report.id !== left)?.id ?? '';
  }
  async function action(task: () => Promise<void>) {
    if (busy) return;
    busy = true;
    error = '';
    notice = '';
    try {
      await task();
      await reload();
    } catch (cause) {
      error = errorMessage(locale === 'en' ? 'en' : 'zh-TW', cause);
    } finally {
      busy = false;
    }
  }
  async function save() {
    if (!current) return;
    await action(async () => {
      await saveHistory(current!);
      notice = t('history.saved');
    });
  }
  onMount(() => {
    void action(async () => {});
  });
</script>

<dialog class="app-dialog history-dialog" use:modal={{ busy, onClose }} aria-labelledby="history-title">
  <div class="dialog-header">
    <h2 id="history-title">{t('history.title')}</h2>
    <button type="button" disabled={busy} onclick={onClose}>{t('history.close')}</button>
  </div>
  <div class="body">
    <p>{t('history.intro')}</p>
    {#if error}<div class="notice error-notice" role="alert">
        <ErrorText message={error} {t} /><button type="button" onclick={() => void action(async () => {})}>{t('history.retry')}</button>
      </div>{/if}
    {#if notice}<p role="status">{notice}</p>{/if}
    <button
      type="button"
      disabled={busy || !current || reports.some((report) => report.id === current?.id)}
      onclick={() => void save()}>{t('history.saveCurrent')}</button
    >
    {#if !current}<p>{t('history.finishHint')}</p>{/if}
    <div class="selection">
      <label
        >{t('history.reportA')}<select bind:value={left} disabled={busy}
          >{#if current}<option value="__current"
              >{t('history.current')} · {current.from} — {current.to}</option
            >{/if}{#each reports as report}<option value={report.id}
              >{report.name} · {new Date(report.savedAt).toLocaleString(locale)}</option
            >{/each}</select
        ></label
      ><label
        >{t('history.reportB')}<select bind:value={right} disabled={busy}
          ><option value="">{t('history.choose')}</option>{#each reports as report}<option
              value={report.id}>{report.name} · {new Date(report.savedAt).toLocaleString(locale)}</option
            >{/each}</select
        ></label
      >
    </div>
    {#if a && b}
      <p>{a.from} — {a.to} / {b.from} — {b.to}</p>
      <p>{a.scopeLabel}</p>
      {#if comparison?.comparable}
        <div class="metrics">
          <span>A <strong>{money(a.totals.netSalesAmount)}</strong></span><span
            >B <strong>{money(b.totals.netSalesAmount)}</strong></span
          ><span>{t('history.difference')} <strong>{money(comparison.difference!)}</strong></span><span
            >{t('history.change')}
            <strong
              >{comparison.percent === undefined
                ? '—'
                : numberFormatter(locale, { style: 'percent', maximumFractionDigits: 2 }).format(
                    comparison.percent,
                  )}</strong
            ></span
          >
        </div>
        <p>{t('history.compareHint')}</p>
        <div class="table-scroll">
          <table>
            <thead
              ><tr><th>{t('history.store')}</th><th>A</th><th>B</th><th>{t('history.difference')}</th></tr></thead
            ><tbody
              >{#each a.stores as store}{@const prior = b.stores.find((row) => row.businessId === store.businessId)}<tr
                  ><td>{store.label}</td><td>{money(store.totals.netSalesAmount)}</td><td
                    >{prior ? money(prior.totals.netSalesAmount) : '—'}</td
                  ><td>{prior ? money(store.totals.netSalesAmount - prior.totals.netSalesAmount) : '—'}</td></tr
                >{/each}</tbody
            >
          </table>
        </div>
      {:else}<div class="notice warning-notice">{t('history.incomparable')}</div>{/if}
    {/if}
    <h3>{t('history.savedReports')} ({reports.length}/20)</h3>
    {#each reports as report}<div class="record">
        <div>
          <strong>{report.name}</strong><small
            >{report.scopeLabel} · {new Date(report.savedAt).toLocaleString(locale)}</small
          >
        </div>
        <button
          type="button"
          onclick={() => downloadText(`RTA-history-${report.from}-${report.id}.json`, JSON.stringify(report, null, 2))}
          >{t('history.exportBackup')}</button
        ><button type="button" disabled={busy} onclick={() => (deleting = report.id)}>{t('history.delete')}</button
        >{#if deleting === report.id}<span>{t('history.deleteConfirm')}</span><button
            type="button"
            disabled={busy}
            onclick={() =>
              void action(async () => {
                await deleteHistory(report.id);
                deleting = '';
              })}>{t('history.deleteConfirmAction')}</button
          ><button type="button" onclick={() => (deleting = '')}>{t('history.cancel')}</button>{/if}
      </div>{:else}<p>{t('history.empty')}</p>{/each}
  </div>
</dialog>

<style>
  .history-dialog {
    width: min(960px, calc(100vw - 32px));
  }
  .body {
    padding: 20px;
    max-height: 75vh;
    overflow: auto;
  }
  button,
  select {
    font: inherit;
    color: var(--md-sys-color-on-surface);
    background: var(--md-sys-color-surface-container);
    border: 1px solid var(--md-sys-color-outline-variant);
    border-radius: 12px;
    padding: 9px 12px;
    cursor: pointer;
  }
  button:disabled {
    opacity: 0.45;
    cursor: default;
  }
  .selection,
  .metrics {
    display: flex;
    gap: 16px;
    flex-wrap: wrap;
    margin: 20px 0;
  }
  label {
    display: grid;
    gap: 8px;
    flex: 1 1 240px;
    min-width: 0;
    max-width: 100%;
  }
  select {
    width: 100%;
    min-width: 0;
    max-width: 100%;
  }
  .metrics span {
    display: grid;
    gap: 8px;
    flex: 1;
  }
  .record {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    border-top: 1px solid var(--md-sys-color-outline-variant);
    padding: 14px 0;
  }
  .record div {
    flex: 1 1 200px;
    min-width: 0;
  }
  small {
    display: block;
    margin-top: 6px;
    overflow-wrap: anywhere;
  }
  .table-scroll {
    overflow: auto;
  }
  table {
    border-collapse: collapse;
    width: 100%;
  }
  th,
  td {
    padding: 12px;
    border-bottom: 1px solid var(--md-sys-color-outline-variant);
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  th:first-child,
  td:first-child {
    text-align: left;
  }
  button:focus-visible,
  select:focus-visible {
    outline: 2px solid var(--md-sys-color-primary);
    outline-offset: 3px;
  }
</style>
