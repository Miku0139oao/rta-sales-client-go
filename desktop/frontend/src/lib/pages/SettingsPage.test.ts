import { cleanup, fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';

// The page branches on the runtime; keep this file on the desktop path by
// default so existing assertions are unaffected.
vi.mock('../runtime', () => ({ isWebRuntime: vi.fn(() => false) }));

import { translator } from '../i18n';
import { defaultSettings } from '../settings';
import { isWebRuntime } from '../runtime';
import SettingsPage from './SettingsPage.svelte';

afterEach(cleanup);

describe('settings unsaved changes', () => {
  it('disables save until a persistable field changes', async () => {
    const onChange = vi.fn();
    const onDirtyChange = vi.fn();
    const view = render(SettingsPage, {
      props: {
        t: translator('zh-TW'),
        settings: defaultSettings,
        onChange,
        onThemeChange: vi.fn(),
        onDirtyChange,
      },
    });
    const save = [...view.container.querySelectorAll('md-filled-button')].find((button) => button.textContent?.includes('儲存'));
    expect(save).toHaveAttribute('disabled');
    expect(screen.queryByText('有尚未儲存的變更')).not.toBeInTheDocument();

    await fireEvent.input(screen.getByRole('spinbutton', { name: '每次最多查詢工作' }), { target: { value: '17' } });
    expect(screen.getByText('有尚未儲存的變更')).toBeInTheDocument();
    expect(save).not.toHaveAttribute('disabled');
    expect(onDirtyChange).toHaveBeenCalledWith(true);

    await fireEvent.click(save!);
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ maxJobs: 17, rankingLimit: defaultSettings.rankingLimit }));
    await view.rerender({
      t: translator('zh-TW'),
      settings: onChange.mock.calls[0][0],
      onChange,
      onThemeChange: vi.fn(),
      onDirtyChange,
    });
    expect(screen.getByText('設定已儲存')).toBeInTheDocument();
    expect(save).toHaveAttribute('disabled');
  });
});

it('requires confirmation before resetting and preserves language and theme', async () => {
 const onChange=vi.fn(); const view=render(SettingsPage,{props:{t:translator('en'),settings:{...defaultSettings,locale:'en',theme:'dark',rankingLimit:88,maxJobs:17},onChange,onThemeChange:vi.fn()}});
 await fireEvent.click(view.container.querySelector('.sticky-actions md-text-button')!);expect(onChange).not.toHaveBeenCalled();
 await fireEvent.click(screen.getByText('Cancel'));expect(view.container.querySelector('dialog')).not.toBeInTheDocument();expect(onChange).not.toHaveBeenCalled();
 await fireEvent.click(view.container.querySelector('.sticky-actions md-text-button')!);await fireEvent.submit(view.container.querySelector('dialog form')!);
 expect(onChange).toHaveBeenCalledOnce();expect(onChange).toHaveBeenCalledWith(expect.objectContaining({locale:'en',theme:'dark',rankingLimit:24,maxJobs:2000}));expect(view.container.querySelector('dialog')).not.toBeInTheDocument();
});

describe('web mapping file selection', () => {
  it('accepts an opaque local handle by validating the picked file name', async () => {
    vi.mocked(isWebRuntime).mockReturnValue(true);
    const onChange = vi.fn();
    const { configureBackend } = await import('../backend');
    configureBackend({
      methods: {
        OpenMappingFile: vi.fn(async () => 'local:file-abc'),
        mappingFileName: vi.fn(async () => 'store-map.csv'),
      },
    });
    try {
      const view = render(SettingsPage, {
        props: {
          t: translator('zh-TW'),
          settings: { ...defaultSettings, useLocalMapping: true },
          onChange,
          onThemeChange: vi.fn(),
        },
      });
      const browse = [...view.container.querySelectorAll('md-outlined-button')]
        .find((button) => button.textContent?.includes('瀏覽'));
      await fireEvent.click(browse!);
      // The real name is shown rather than the opaque handle.
      await vi.waitFor(() => expect(screen.getByLabelText('本機對照檔案')).toHaveValue('store-map.csv'));
      const save = [...view.container.querySelectorAll('md-filled-button')]
        .find((button) => button.textContent?.includes('儲存'));
      await fireEvent.click(save!);
      expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ mappingPath: 'local:file-abc' }));
    } finally {
      vi.mocked(isWebRuntime).mockReturnValue(false);
      configureBackend(undefined);
    }
  });
});
