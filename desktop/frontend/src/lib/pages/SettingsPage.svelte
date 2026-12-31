<script lang="ts">
  import ErrorText from '../ErrorText.svelte';
  import SubmitBridge from '../SubmitBridge.svelte';
  import { CONCURRENCY_CHOICES, defaultSettings, normalizeSettings } from '../settings';
  import { modal } from '../modal';
  import { backend } from '../backend';
  import { isWebRuntime } from '../runtime';
  import { errorMessage } from '../i18n';
  import type { Translator } from '../i18n';
  import type { AppSettings, ThemePreference } from '../types';

  export let t: Translator;
  export let settings: AppSettings;
  export let onChange: (settings: AppSettings) => void;
  export let onThemeChange: (theme: ThemePreference) => void;
  export let onDirtyChange: (dirty: boolean) => void = () => undefined;

  let draft: AppSettings = { ...settings };
  let saved = false;
  let browsing = false;
  let mappingError = '';
  let mappingFileName = '';
  let clearing = false;
  let clearConfirm = false;
  let clearError = '';

  // A persisted mapping handle survives a reload, so restore its display name
  // (and therefore its validity) without waiting for a fresh browse.
  $: if (isWebRuntime() && !mappingFileName && draft.mappingPath.startsWith('local:')) {
    const handle = draft.mappingPath;
    void backend.mappingFileName?.(handle).then((name) => {
      if (name && draft.mappingPath === handle) mappingFileName = name;
    }).catch(() => undefined);
  }

  async function clearData() {
    if (clearing) return;
    clearing = true;
    clearError = '';
    try { await backend.clearLocalData(); window.location.reload(); }
    catch (error) { clearError = errorMessage(settings.locale, error); }
    finally { clearing = false; }
  }

  $: if (
    settings.theme !== draft.theme
    || settings.autoCheckUpdates !== draft.autoCheckUpdates
    || settings.locale !== draft.locale
    || settings.rankingLimit !== draft.rankingLimit
  ) {
    draft = {
      ...draft,
      theme: settings.theme,
      autoCheckUpdates: settings.autoCheckUpdates,
      locale: settings.locale,
      rankingLimit: settings.rankingLimit,
    };
  }
  $: dirty = draft.maxJobs !== settings.maxJobs
    || draft.accountConcurrency !== settings.accountConcurrency
    || draft.useLocalMapping !== settings.useLocalMapping
    || draft.mappingPath !== settings.mappingPath
    || draft.simulateStoreCount !== settings.simulateStoreCount;
  $: onDirtyChange(dirty);

  function updateNumber(key: 'maxJobs' | 'accountConcurrency' | 'simulateStoreCount', event: Event) {
    draft = { ...draft, [key]: Number((event.currentTarget as HTMLInputElement | HTMLSelectElement).value) };
    saved = false;
  }

  function save() {
    if (!dirty) return;
    if (draft.useLocalMapping && !draft.mappingPath.trim()) {
      mappingError = t('settings.mappingRequired');
      return;
    }
    // The web build stores an opaque "local:..." handle rather than a path, so
    // its extension must be checked against the name remembered at pick time.
    // Validating the handle itself would reject every browser selection.
    const mappingName = isWebRuntime() ? mappingFileName : draft.mappingPath.trim();
    if (draft.useLocalMapping && !/\.(json|csv)$/i.test(mappingName)) {
      mappingError = t('settings.mappingInvalid');
      return;
    }
    mappingError = '';
    const next = normalizeSettings({
      ...settings,
      maxJobs: draft.maxJobs,
      accountConcurrency: draft.accountConcurrency,
      useLocalMapping: draft.useLocalMapping,
      mappingPath: draft.mappingPath,
      simulateStoreCount: draft.simulateStoreCount,
    });
    draft = next;
    onChange(next);
    saved = true;
  }

  let resetConfirm = false;

  function reset() {
    draft = { ...defaultSettings, locale: settings.locale, theme: settings.theme };
    onChange(draft);
    resetConfirm = false;
    mappingError = '';
    saved = true;
  }

  function changeTheme(theme: ThemePreference) {
    if (draft.theme === theme) return;
    draft = { ...draft, theme };
    onThemeChange(theme);
  }

  async function browseMapping() {
    browsing = true;
    mappingError = '';
    try {
      const path = await backend.openMappingFile();
      if (path) {
        draft = { ...draft, mappingPath: path };
        mappingFileName = isWebRuntime() ? await backend.mappingFileName?.(path) ?? '' : '';
      }
    } catch (error) {
      mappingError = errorMessage(settings.locale, error);
    } finally {
      browsing = false;
    }
  }
</script>

<section class="page settings-page" aria-labelledby="settings-title">
  <div class="page-heading">
    <h1 id="settings-title">{t('settings.title')}</h1>
  </div>

  {#if dirty}
    <div class="notice warning-notice" role="status">
      <span class="material-symbols-rounded" aria-hidden="true">edit_note</span>
      <span>{t('settings.unsaved')}</span>
    </div>
  {:else if saved}
    <div class="notice success-notice" role="status">
      <span class="material-symbols-rounded" aria-hidden="true">check_circle</span>
      <span>{t('settings.saved')}</span>
    </div>
  {/if}

  <form class="settings-grid" onsubmit={(event) => { event.preventDefault(); save(); }}>
    <section class="surface-card settings-card" aria-labelledby="appearance-heading">
      <div class="section-icon" aria-hidden="true"><span class="material-symbols-rounded">palette</span></div>
      <div class="settings-content">
        <h2 id="appearance-heading">{t('settings.appearance')}</h2>
        <div class="appearance-fields">
          <div class="field-group">
            <span class="field-label" id="theme-label">{t('settings.theme')}</span>
            <div class="theme-options" role="radiogroup" aria-labelledby="theme-label">
              {#each [
                { value: 'system', icon: 'desktop_windows', label: 'theme.system' },
                { value: 'light', icon: 'light_mode', label: 'theme.light' },
                { value: 'dark', icon: 'dark_mode', label: 'theme.dark' },
              ] as option}
                <button
                  type="button"
                  class:active={draft.theme === option.value}
                  role="radio"
                  aria-checked={draft.theme === option.value}
                  onclick={() => changeTheme(option.value as ThemePreference)}
                >
                  <span class="material-symbols-rounded" aria-hidden="true">{option.icon}</span>
                  <span>{t(option.label)}</span>
                </button>
              {/each}
            </div>
          </div>
          <div class="field-group compact-field">
            <label for="locale">{t('settings.language')}</label>
            <select
              id="locale"
              value={draft.locale}
              onchange={(event) => {
                const locale = (event.currentTarget as HTMLSelectElement).value === 'en' ? 'en' : 'zh-TW';
                draft = { ...draft, locale };
                onChange({ ...settings, locale });
              }}
            >
              <option value="zh-TW">{t('settings.zhTW')}</option>
              <option value="en">{t('settings.english')}</option>
            </select>
          </div>
        </div>
      </div>
    </section>

    <section class="surface-card settings-card" aria-labelledby="performance-heading">
      <div class="section-icon" aria-hidden="true"><span class="material-symbols-rounded">speed</span></div>
      <div class="settings-content">
        <h2 id="performance-heading">{t('settings.performance')}</h2>
        <div class="settings-fields">
          <div class="field-group">
            <label for="max-jobs">{t('settings.maxJobs')}</label>
            <input
              id="max-jobs"
              type="number"
              min="1"
              max="2000"
              step="1"
              value={draft.maxJobs}
              oninput={(event) => updateNumber('maxJobs', event)}
            />
          </div>
          <div class="field-group">
            <label for="account-concurrency">{t('settings.concurrency')}</label>
            <select id="account-concurrency" value={String(draft.accountConcurrency)} onchange={(event) => updateNumber('accountConcurrency', event)}>
              {#each CONCURRENCY_CHOICES as choice}
                <option value={String(choice)}>{choice}</option>
              {/each}
            </select>
          </div>
        </div>
      </div>
    </section>

    <section class="surface-card settings-card" aria-labelledby="advanced-heading">
      <div class="section-icon" aria-hidden="true"><span class="material-symbols-rounded">tune</span></div>
      <div class="settings-content">
        <h2 id="advanced-heading">{t('settings.advanced')}</h2>
        <div class="field-group">
          <label for="simulate-stores">{t('settings.simulateStores')}</label>
          <select
            id="simulate-stores"
            value={String(draft.simulateStoreCount)}
            onchange={(event) => updateNumber('simulateStoreCount', event)}
          >
            <option value="0">{t('settings.simulateStoresOff')}</option>
            <option value="16">{t('settings.simulateStores16')}</option>
          </select>
          <small class="field-hint">{t('settings.simulateStoresHint')}</small>
        </div>
        <div class="setting-row">
          <strong>{t('settings.localMapping')}</strong>
          <md-switch
            aria-label={t('settings.localMapping')}
            selected={draft.useLocalMapping}
            onclick={() => { draft = { ...draft, useLocalMapping: !draft.useLocalMapping }; saved = false; }}
          ></md-switch>
        </div>
        {#if draft.useLocalMapping}
          <div class="field-group mapping-field">
            <label for="mapping-path">{t('settings.mappingFile')}</label>
            <div class="path-picker">
              <input
                id="mapping-path"
                value={isWebRuntime() ? (mappingFileName || draft.mappingPath) : draft.mappingPath}
                readonly={isWebRuntime()}
                oninput={(event) => { draft = { ...draft, mappingPath: (event.currentTarget as HTMLInputElement).value }; mappingError = ''; saved = false; }}
                aria-describedby={mappingError ? 'mapping-path-error' : undefined}
                aria-invalid={Boolean(mappingError)}
              />
              <md-outlined-button type="button" onclick={browseMapping} disabled={browsing}>
                <span class="material-symbols-rounded" slot="icon">folder_open</span>{t('settings.browse')}
              </md-outlined-button>
            </div>
            {#if mappingError}<div id="mapping-path-error" class="field-error"><ErrorText message={mappingError} {t} /></div>{/if}
          </div>
        {/if}
      </div>
    </section>

    <section class="surface-card settings-card">
      <div class="settings-content"><h2>{t('settings.clearAction')}</h2><p>{t('settings.clearHint')}</p>
        <md-outlined-button type="button" onclick={() => { clearConfirm = true; clearError = ''; }}>{t('settings.clearAction')}</md-outlined-button>
      </div>
    </section>
    <div class="form-actions sticky-actions">
      <md-text-button type="button" onclick={() => (resetConfirm = true)}>{t('settings.reset')}</md-text-button>
      <md-filled-button type="button" onclick={save} disabled={dirty ? undefined : true}><span class="material-symbols-rounded" slot="icon">save</span>{t('common.save')}</md-filled-button>
    </div>
  </form>
</section>

{#if resetConfirm}
  <dialog class="app-dialog compact-dialog" use:modal={{ onClose: () => { resetConfirm = false; } }} aria-labelledby="reset-title" aria-describedby="reset-body">
    <form onsubmit={(event) => { event.preventDefault(); reset(); }}>
      <SubmitBridge />
      <h2 id="reset-title">{t('settings.resetTitle')}</h2><p id="reset-body">{t('settings.resetBody')}</p>
      <div class="dialog-actions"><md-text-button type="button" data-autofocus onclick={() => { resetConfirm = false; }}>{t('common.cancel')}</md-text-button><md-filled-button type="submit">{t('settings.resetAction')}</md-filled-button></div>
    </form>
  </dialog>
{/if}
{#if clearConfirm}
  <dialog class="app-dialog compact-dialog" use:modal={{ busy: clearing, onClose: () => { clearConfirm = false; } }} aria-labelledby="clear-title" aria-describedby="clear-body">
    <form onsubmit={(event) => { event.preventDefault(); void clearData(); }}>
      <SubmitBridge />
      <h2 id="clear-title">{t('settings.clearTitle')}</h2><p id="clear-body">{t('settings.clearBody')}</p>
      {#if clearError}<div class="dialog-error" role="alert"><ErrorText message={clearError} {t} /></div>{/if}
      <div class="dialog-actions"><md-text-button type="button" data-autofocus disabled={clearing} onclick={() => { clearConfirm = false; }}>{t('common.cancel')}</md-text-button><md-filled-button class="danger-button" type="submit" disabled={clearing}>{t('settings.clearAction')}</md-filled-button></div>
    </form>
  </dialog>
{/if}
