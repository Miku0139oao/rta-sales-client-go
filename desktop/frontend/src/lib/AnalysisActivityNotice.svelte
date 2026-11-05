<script lang="ts">
  import { translator } from './i18n';
  $: t = translator(locale === 'en' ? 'en' : 'zh-TW');
  import { analysisActivity } from './analysisActivity';
  export let locale: string;
  export let onOpen: () => void;
  export let onCancel: () => void;
  $: phases = Object.fromEntries(['authorizing','current','comparison','trend','export','workflow','error'].map(phase => [phase,t('activity.' + phase)]));
</script>

{#if $analysisActivity}
  <aside class="activity" aria-label={t('ui.AnalysisActivityNotice.1')}>
    <div class="copy">
      <strong
        >{phases[$analysisActivity.phase as keyof typeof phases] ?? (t('ui.AnalysisActivityNotice.2'))}</strong
      ><span>{$analysisActivity.scope}</span>{#if $analysisActivity.error}<span role="alert"
          >{$analysisActivity.error}</span
        >{/if}
    </div>
    {#if $analysisActivity.total > 0}<span>{$analysisActivity.current} / {$analysisActivity.total}</span><progress
        max={$analysisActivity.total}
        value={$analysisActivity.current}
        aria-label={t('ui.AnalysisActivityNotice.3')}
      ></progress>{:else if !$analysisActivity.error}<progress aria-label={t('ui.AnalysisActivityNotice.4')}
      ></progress>{/if}
    <button type="button" onclick={onOpen}>{t('ui.AnalysisActivityNotice.5')}</button>
    {#if !$analysisActivity.error && $analysisActivity.phase !== 'export'}<button type="button" onclick={onCancel}
        >{t('ui.AnalysisActivityNotice.6')}</button
      >{/if}
    {#if $analysisActivity.error}<button type="button" onclick={() => analysisActivity.set(undefined)}
        >{t('ui.AnalysisActivityNotice.7')}</button
      >{/if}
  </aside>
{/if}

<style>
  .activity {
    position: sticky;
    top: 0;
    z-index: 8;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    padding: 12px 18px;
    background: var(--md-sys-color-surface-container-high);
    border-bottom: 1px solid var(--md-sys-color-outline-variant);
  }
  .copy {
    display: grid;
    gap: 3px;
    flex: 1;
    min-width: 160px;
  }
  .copy span {
    font-size: 12px;
    color: var(--md-sys-color-on-surface-variant);
    overflow-wrap: anywhere;
  }
  button {
    min-height: 44px;
    border: 1px solid var(--md-sys-color-outline-variant);
    border-radius: 20px;
    padding: 8px 14px;
    color: var(--md-sys-color-primary);
    background: transparent;
    cursor: pointer;
  }
  progress {
    width: 100px;
    accent-color: var(--md-sys-color-primary);
  }
  @media (max-width: 760px) {
    .activity { position: static; gap: 8px; padding: 12px; border-radius: 12px; margin-bottom: 12px; }
    .copy { flex-basis: 100%; }
    progress { flex: 1; min-width: 48px; }
    button { padding-inline: 12px; }
  }
  @media (max-height: 540px) { .activity { position: static; } }
</style>
