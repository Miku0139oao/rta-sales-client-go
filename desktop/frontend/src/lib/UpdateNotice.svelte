<script lang="ts">
  import { translator } from './i18n';
  $: t = translator(settings.locale);
  import { onMount } from 'svelte';
  import { isWebRuntime } from './runtime';
  import { modal } from './modal';
  import { updates, updateIsExclusive, updateFailureText, type UpdateStatus } from './updates';
  import type { AppSettings } from './types';

  export let settings: AppSettings;
  export let details = false;
  export let busy = false;
  export let onChange: (settings: AppSettings) => void;
  export let onBusyChange: (busy: boolean) => void = () => undefined;
  let status: UpdateStatus | undefined;
  let checking = false;
  let installing = false;
  let error = '';
  let alive = true;
  let polling = false;
  let confirmCandidate = '';
  $: en = settings.locale === 'en';
  $: exclusive = installing || updateIsExclusive(status?.phase);
  $: onBusyChange(exclusive || Boolean(confirmCandidate));
  $: cancellationClosed = status?.phase === 'committing' || status?.phase === 'committed';
  $: phaseText = stageText(status?.phase, en);
  $: failureText = updateFailureText(status, error || status?.error || '', en);

  onMount(() => {
    alive = true;
    if (!isWebRuntime()) void initialise();
    const timer = setInterval(() => { if (exclusive && !polling) void refresh(); }, 250);
    return () => { alive = false; clearInterval(timer); };
  });
  async function refresh() {
    if (polling) return;
    polling = true;
    try { const next = await updates.status(); if (alive) status = next; }
    catch { /* Keep the last known reservation; never assume failure means idle. */ }
    finally { polling = false; }
  }
  async function initialise() {
    try {
      const next = await updates.status();
      if (!alive) return;
      status = next;
      if (!updateIsExclusive(next.phase) && settings.autoCheckUpdates !== false) await check(true);
    } catch { /* Startup/offline failures must not interrupt the user. */ }
  }
  async function check(startup = false) {
    if (checking || exclusive || confirmCandidate) return;
    checking = true; error = '';
    if (status) status = { ...status, phase: 'checking', candidateId: '', availableVersion: '', releaseNotes: '', changelogVersion: '', changelogBody: '', error: '', errorCode: '', errorPath: '' };
    try { const next = await (startup ? updates.startup() : updates.check()); if (alive) status = next; }
    catch (cause) { if (alive) error = cause instanceof Error ? cause.message : String(cause); }
    finally { if (alive) checking = false; }
  }
  function requestInstall() {
    if (!status?.installSupported || !status.candidateId || exclusive || checking || busy) return;
    confirmCandidate = status.candidateId; // snapshot the exact checked candidate
  }
  async function installConfirmed() {
    if (!confirmCandidate || exclusive || busy) return;
    const candidateId = confirmCandidate;
    confirmCandidate = ''; installing = true; error = '';
    try { await updates.install({ candidateId, confirmed: true }); }
    catch (cause) { if (alive) error = cause instanceof Error ? cause.message : String(cause); }
    finally { await refresh(); if (alive) installing = false; }
  }
  async function cancelUpdate() {
    if (cancellationClosed) return;
    error = '';
    try { await updates.cancel(); }
    catch (cause) { error = cause instanceof Error ? cause.message : String(cause); }
    await refresh();
  }
  function stageText(phase: UpdateStatus['phase'] | undefined, english: boolean) {
    const stages: Partial<Record<UpdateStatus['phase'], [string, string]>> = {
      preparing: [t('update.stage.preparing'), t('update.stage.preparing')],
      'verifying-current': [t('update.stage.verifying-current'), t('update.stage.verifying-current')],
      downloading: [t('update.stage.downloading'), t('update.stage.downloading')],
      'starting-helper': [t('update.stage.starting-helper'), t('update.stage.starting-helper')],
      ready: [t('update.stage.ready'), t('update.stage.ready')],
      cancelling: [t('update.stage.cancelling'), t('update.stage.cancelling')],
      committing: [t('update.stage.committing'), t('update.stage.committing')],
      committed: [t('update.stage.committed'), t('update.stage.committed')],
      blocked: [t('update.stage.blocked'), t('update.stage.blocked')],
    };
    return phase && stages[phase] ? stages[phase]![english ? 0 : 1] : '';
  }
</script>

{#if !isWebRuntime() && (details || status?.availableVersion || exclusive)}
  <section class="surface-card settings-card update-card" class:compact={!details} class:settings-column={details} aria-label={t('ui.UpdateNotice.1')}>
    <div class="section-icon" aria-hidden="true"><span class="material-symbols-rounded">system_update_alt</span></div>
    <div class="settings-content update-content">
    <header class="update-heading">
      <div>
        {#if details}<span class="update-eyebrow">{t('ui.UpdateNotice.2')}</span>{/if}
    <h2>{t('ui.UpdateNotice.3')}</h2>
        {#if details}<p class="update-description">{t('ui.UpdateNotice.4')}</p>{/if}
      </div>
      <span class="version-badge">{t('ui.UpdateNotice.5')}: {status?.currentVersion ?? 'dev'}</span>
    </header>
    {#if details}
      <label class="setting-row update-preference">
        <span><strong>{t('ui.UpdateNotice.6')}</strong>
          <small id="update-startup-hint">{t('ui.UpdateNotice.7')}</small>
        </span>
        <input class="update-switch" type="checkbox" aria-label={t('ui.UpdateNotice.8')} aria-describedby="update-startup-hint" checked={settings.autoCheckUpdates !== false}
          onchange={(event) => onChange({ ...settings, autoCheckUpdates: event.currentTarget.checked })} />
      </label>
      {#if checking}<p class="update-status" role="status"><span class="material-symbols-rounded" aria-hidden="true">sync</span>{t('ui.UpdateNotice.9')}</p>
      {:else if !exclusive && status?.phase === 'current'}<p class="update-status current" role="status"><span class="material-symbols-rounded" aria-hidden="true">check_circle</span>{t('ui.UpdateNotice.10')}</p>{/if}
      {#if status && !status.installSupported}
        <p class="update-support">{t('ui.UpdateNotice.11')} {status.error ? '' : updateFailureText(status, status.unsupportedReason || '', en)}</p>
      {/if}
    {/if}
    {#if details && !checking && status?.changelogVersion}
      <details class="release-notes">
        <summary>{t('ui.UpdateNotice.12')} — {t('ui.UpdateNotice.13')} v{status.changelogVersion}</summary>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard users need to focus and scroll long changelogs.) -->
        <pre role="region" tabindex="0" aria-label={`${t('ui.UpdateNotice.14')} v${status.changelogVersion}`}>{status.changelogBody || (t('ui.UpdateNotice.15'))}</pre>
      </details>
    {/if}
    {#if status?.availableVersion}
      {#if !exclusive && !checking}<p class="update-status available" role="status"><span class="material-symbols-rounded" aria-hidden="true">new_releases</span>{t('ui.UpdateNotice.16')}: {status.availableVersion}</p>{/if}
      {#if !status.installSupported}
        <p>{t('ui.UpdateNotice.17')}</p>
        <a class="update-link" href="https://github.com/Miku0139oao/rta-sales-client-go/releases" target="_blank" rel="noreferrer">GitHub Releases <span class="material-symbols-rounded" aria-hidden="true">open_in_new</span></a>
      {/if}
    {/if}
    {#if exclusive}
      <p class="update-status" role="status"><span class="material-symbols-rounded" aria-hidden="true">sync</span>{phaseText}</p>
      {#if !cancellationClosed}<button class="update-button secondary" type="button" onclick={() => void cancelUpdate()}>{t('ui.UpdateNotice.18')}</button>{/if}
    {/if}
    {#if (details || exclusive) && failureText}<p class="dialog-error" role="status">{failureText}</p>{/if}
    <div class="form-actions update-actions">
      {#if details}<button class="update-button secondary" type="button" disabled={checking || exclusive || Boolean(confirmCandidate)} onclick={() => void check()}>
        <span class="material-symbols-rounded" aria-hidden="true">refresh</span>{checking ? (t('ui.UpdateNotice.19')) : (t('ui.UpdateNotice.20'))}
      </button>{/if}
      {#if status?.availableVersion && status.installSupported}<button class="update-button primary" type="button" disabled={exclusive || checking || busy} onclick={requestInstall}><span class="material-symbols-rounded" aria-hidden="true">download</span>{t('ui.UpdateNotice.21')}</button>{/if}
    </div>
    </div>
  </section>
{/if}

{#if confirmCandidate}
  <dialog class="app-dialog update-dialog" use:modal={{ onClose: () => { confirmCandidate = ''; } }} aria-labelledby="update-confirm-title" aria-describedby="update-confirm-warning update-confirm-preserved">
    <div class="update-dialog-body">
      <div class="dialog-header">
        <div class="section-icon" aria-hidden="true"><span class="material-symbols-rounded">system_update_alt</span></div>
        <div><h2 id="update-confirm-title">{t('ui.UpdateNotice.22')}</h2><p class="update-description">{t('ui.UpdateNotice.23')}</p></div>
      </div>
      <div class="version-transition" aria-label={t('ui.UpdateNotice.24')}><span>{status?.currentVersion ?? 'dev'}</span><span class="material-symbols-rounded" aria-hidden="true">arrow_forward</span><strong>{status?.availableVersion}</strong></div>
      {#if status?.releaseNotes}
        <details class="release-notes">
          <summary>{t('ui.UpdateNotice.25')} v{status.availableVersion}</summary>
          <!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard users need to scroll candidate notes.) -->
          <pre role="region" tabindex="0" aria-label={`${t('ui.UpdateNotice.26')} v${status.availableVersion}`}>{status.releaseNotes}</pre>
        </details>
      {/if}
      <div class="notice warning-notice" id="update-confirm-warning"><span class="material-symbols-rounded" aria-hidden="true">warning</span><p>{t('ui.UpdateNotice.27')}</p></div>
      <p class="update-preserved" id="update-confirm-preserved"><span class="material-symbols-rounded" aria-hidden="true">verified_user</span>{t('ui.UpdateNotice.28')}</p>
    </div>
    <div class="dialog-actions update-dialog-footer">
      <button class="update-button secondary" type="button" onclick={() => { confirmCandidate = ''; }}>{t('ui.UpdateNotice.29')}</button>
      <button class="update-button primary" type="button" disabled={busy} onclick={() => void installConfirmed()}>{t('ui.UpdateNotice.30')}</button>
    </div>
  </dialog>
{/if}

<style>
  .update-card { margin-bottom: 22px; }
  .compact { max-width: 960px; }
  .update-heading { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; }
  .update-content h2 { margin: 0; }
  .update-eyebrow { display: block; margin-bottom: 5px; font-size: 11px; font-weight: 700; letter-spacing: .1em; color: var(--md-sys-color-on-surface-variant); }
  .update-description { margin: 7px 0 0; color: var(--md-sys-color-on-surface-variant); font-size: 13px; line-height: 1.6; }
  .version-badge { flex-shrink: 0; padding: 6px 10px; border-radius: 8px; background: var(--md-sys-color-surface-container); color: var(--md-sys-color-on-surface-variant); font-size: 12px; font-variant-numeric: tabular-nums; }
  .update-preference { margin-top: 20px; padding: 16px 0; border-block: 1px solid var(--app-border-soft); cursor: pointer; }
  .update-preference strong { font-size: 13px; }
  .update-preference small { display: block; color: var(--md-sys-color-on-surface-variant); font-size: 12px; line-height: 1.6; }
  .update-switch { appearance: none; flex: 0 0 44px; width: 44px; height: 26px; padding: 3px; margin: 0; border: 2px solid var(--md-sys-color-outline); border-radius: 999px; background: var(--md-sys-color-surface-container-highest); cursor: pointer; }
  .update-switch::before { content: ''; display: block; width: 16px; height: 16px; border-radius: 50%; background: var(--md-sys-color-outline); }
  .update-switch:checked { background: var(--md-sys-color-primary); border-color: var(--md-sys-color-primary); }
  .update-switch:checked::before { transform: translateX(18px); background: var(--md-sys-color-on-primary); }
  .update-switch:hover { box-shadow: 0 0 0 4px var(--app-focus-ring); }
  .update-status, .update-preserved { display: flex; align-items: center; gap: 8px; font-size: 13px; line-height: 1.6; }
  .available, .current, .update-preserved { color: var(--md-sys-color-primary); }
  .update-status .material-symbols-rounded, .update-preserved .material-symbols-rounded { --icon-size: 20px; flex-shrink: 0; }
  .update-support { font-size: 13px; color: var(--md-sys-color-on-surface-variant); line-height: 1.6; overflow-wrap: anywhere; }
  .release-notes { border: 1px solid var(--app-border-soft); border-radius: 12px; background: var(--md-sys-color-surface-container-low); }
  summary { padding: 12px 14px; cursor: pointer; font-size: 13px; font-weight: 650; border-radius: 12px; }
  summary:hover { background: var(--md-sys-color-surface-container); }
  summary:focus-visible, .update-link:focus-visible { outline: 3px solid var(--app-focus-ring); outline-offset: 2px; }
  pre { max-height: 220px; overflow: auto; overscroll-behavior: contain; margin: 0; padding: 0 14px 14px; white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; font-size: 13px; line-height: 1.7; color: var(--md-sys-color-on-surface-variant); }
  .update-actions { flex-wrap: wrap; margin-top: 16px; }
  .update-button { display: inline-flex; min-height: 40px; align-items: center; justify-content: center; gap: 8px; padding: 9px 20px; border: 1px solid transparent; border-radius: 999px; font: inherit; font-size: 14px; font-weight: 600; cursor: pointer; }
  .update-button .material-symbols-rounded { --icon-size: 18px; }
  .primary { background: var(--md-sys-color-primary); color: var(--md-sys-color-on-primary); }
  .secondary { background: transparent; border-color: var(--md-sys-color-outline); color: var(--md-sys-color-primary); }
  .update-button:hover:not(:disabled) { box-shadow: inset 0 0 0 999px rgb(127 127 127 / .12); }
  .update-button:disabled { opacity: .4; cursor: not-allowed; }
  .update-link { display: inline-flex; align-items: center; gap: 6px; color: var(--md-sys-color-primary); font-size: 13px; }
  .update-link .material-symbols-rounded { --icon-size: 16px; }
  .compact { padding: 16px 20px; gap: 14px; }
  .compact h2 { font-size: 16px; }
  .compact .update-content { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 18px; }
  .compact .update-heading { flex: 1 1 240px; align-items: center; }
  .compact .update-status, .compact .update-actions { margin: 0; }
  .compact .version-badge { display: none; }
  .update-dialog { padding: 0; }
  .update-dialog-body { padding: 26px; }
  .update-dialog .dialog-header { justify-content: flex-start; gap: 16px; margin-bottom: 20px; }
  .version-transition { display: flex; align-items: center; justify-content: center; gap: 20px; padding: 16px; margin-bottom: 20px; border-radius: 14px; background: var(--md-sys-color-surface-container-low); font-size: 18px; font-variant-numeric: tabular-nums; }
  .version-transition strong { color: var(--md-sys-color-primary); }
  .update-dialog .notice { margin: 0; align-items: flex-start; }
  .update-dialog .notice p { margin: 0; font-size: 13px; line-height: 1.7; }
  .update-preserved { margin: 16px 0 0; }
  .update-dialog-footer { position: sticky; bottom: 0; flex-wrap: wrap; padding: 16px 26px; border-top: 1px solid var(--app-border-soft); background: var(--md-sys-color-surface-container-lowest); }
  @media (max-width: 600px) {
    .update-card { padding: 18px; gap: 12px; }
    .update-card > .section-icon { display: none; }
    .update-heading { flex-wrap: wrap; gap: 10px; }
    .update-actions { justify-content: flex-start; }
    .update-dialog-body { padding: 20px; }
    .update-dialog-footer { padding: 14px 20px; }
    .update-dialog-footer .update-button { flex: 1 1 auto; }
  }
  @media (prefers-reduced-motion: reduce) { .update-button { transition: none; } .update-button:active { transform: none; } }
</style>
