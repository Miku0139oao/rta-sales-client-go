<script lang="ts">
 import type { Translator } from './i18n';
 export let message: string; export let t: Translator;
 $: lines=message.split('\n');
 $: summary=lines[0] ?? '';
 $: details=lines.slice(1).join('\n').trim();
</script>
<span>{summary}</span>
{#if details}<details class="technical-error"><summary>{t('error.details')}</summary><pre>{details}</pre></details>{/if}
<style>.technical-error { margin-top: 6px; font-size: 12px; } summary { cursor: pointer; } pre { white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; margin: 8px 0 0; max-height: 180px; overflow: auto; }</style>
