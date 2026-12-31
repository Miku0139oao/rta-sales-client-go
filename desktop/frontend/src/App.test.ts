import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App.svelte';
import { configureBackend } from './lib/backend';
import type { ProfileTestResult } from './lib/types';

beforeEach(() => {
  localStorage.clear();
  configureBackend(undefined);
});

afterEach(() => {
  cleanup();
  configureBackend(undefined);
});

describe('desktop application shell', () => {
  it('keeps one startup check across navigation and locks navigation during update confirmation', async () => {
    const status = { currentVersion: '0.4.5', phase: 'available', candidateId: 'checked', availableVersion: '0.5.0', releaseNotes: 'release notes', installSupported: true, error: '' };
    const check = vi.fn(async () => status);
    const install = vi.fn();
    configureBackend({ methods: { GetUpdateStatus: async () => status, CheckForUpdate: check, CheckForUpdateStartup: check, InstallUpdate: install } });
    render(App);
    await waitFor(() => expect(check).toHaveBeenCalledTimes(1));
    await fireEvent.click(screen.getAllByRole('button', { name: /設定/ })[0]);
    await screen.findByText('目前版本: 0.4.5');
    expect(check).toHaveBeenCalledTimes(1);
    await fireEvent.click(screen.getByRole('button', { name: '下載並重啟…' }));
    expect(screen.getByRole('dialog')).toHaveTextContent('未儲存的報表與預覽將遺失');
    expect(screen.getAllByRole('button', { name: /帳號/ })[0]).toBeDisabled();
    await fireEvent.click(screen.getByRole('button', { name: '暫時不要' }));
    expect(install).not.toHaveBeenCalled();
    await fireEvent.click(screen.getAllByRole('button', { name: /帳號/ })[0]);
    expect(check).toHaveBeenCalledTimes(1);
  });
  it('starts in Traditional Chinese with the five primary destinations', () => {
    const { container } = render(App);
    expect(screen.getByRole('heading', { name: '銷售分析' })).toBeInTheDocument();
    expect(screen.getAllByText('Excel 填入').length).toBeGreaterThan(0);
    expect(screen.getAllByText('帳號').length).toBeGreaterThan(0);
    expect(screen.getAllByText('商品代碼').length).toBeGreaterThan(0);
    expect(screen.getAllByText('設定').length).toBeGreaterThan(0);
    const itemCodeNavigation = screen.getAllByRole('button', { name: /商品代碼/ });
    expect(itemCodeNavigation).toHaveLength(2);
    itemCodeNavigation.forEach((entry) => {
      expect(entry.querySelector('.material-symbols-rounded')).toHaveTextContent('tag');
      expect(entry.querySelector('.material-symbols-rounded')).not.toHaveTextContent('barcode');
      expect(entry.querySelector('.material-symbols-rounded')).not.toHaveTextContent('qr_code_2');
    });
    expect(container.querySelector('.bottom-navigation')).toHaveTextContent('分析');
    expect(container.querySelector('.bottom-navigation')).toHaveTextContent('代碼');
    expect(container.querySelector('.bottom-navigation')).not.toHaveTextContent('商品代碼');
    expect(container.querySelector('.navigation-rail')).toHaveTextContent('商品代碼');
    expect(container).not.toHaveTextContent('qr_code_2');
    expect(container).not.toHaveTextContent('barcode');
  });

  it('opens the ItemCode page from the nav and lists the mock groups', async () => {
    render(App);
    await fireEvent.click(screen.getAllByRole('button', { name: /商品代碼/ })[0]);
    await waitFor(() => expect(screen.getByRole('heading', { name: '商品代碼' })).toBeInTheDocument());
    await screen.findByText('保健');
    expect(screen.getByText('護膚')).toBeInTheDocument();
  });

  it('opens and scans an xlsx workbook with the file range selected', async () => {
    const { container } = render(App);
    await fireEvent.click(screen.getAllByRole('button', { name: /Excel 填入/ })[0]);
    await waitFor(() => expect(screen.getByRole('heading', { name: '從活頁簿開始' })).toBeInTheDocument());
    const openButton = container.querySelector('.file-drop-card md-filled-button');
    expect(openButton).not.toBeNull();
    await fireEvent.click(openButton!);

    await waitFor(() => expect(screen.getByText('掃描摘要')).toBeInTheDocument());
    expect((container.querySelector('#from-date') as HTMLInputElement).value).toBe('2026-08-01');
    expect((container.querySelector('#to-date') as HTMLInputElement).value).toBe('2026-08-14');
    expect(screen.queryByText('來源檔案永遠不會被覆蓋。')).not.toBeInTheDocument();
  });

  it('never fills a stored password back into the edit form', async () => {
    const { container } = render(App);
    const accountsNav = screen.getAllByRole('button', { name: /帳號/ })[0];
    await fireEvent.click(accountsNav);
    await waitFor(() => expect(screen.getByText('主要帳號')).toBeInTheDocument());

    await waitFor(() => expect(container.querySelector('[aria-label^="編輯"]')).not.toBeNull());
    const editButton = container.querySelector('[aria-label^="編輯"]');
    expect(editButton).not.toBeNull();
    await fireEvent.click(editButton!);

    const password = container.querySelector('#profile-password') as HTMLInputElement;
    expect(password.value).toBe('');
  });

  it('keeps an account test running while navigating away and back', async () => {
    let resolveTest!: (result: ProfileTestResult) => void;
    configureBackend({ methods: {
      ListProfiles: async () => [{
        id: 'profile-1', displayName: 'Primary', enabled: false, priority: 1, hasCredentials: true,
      }],
      TestProfile: (_request: unknown) => new Promise<ProfileTestResult>((resolve) => { resolveTest = resolve; }),
    } });
    const { container } = render(App);
    await fireEvent.click(screen.getAllByRole('button', { name: /帳號/ })[0]);
    await waitFor(() => expect(screen.getByText('Primary')).toBeInTheDocument());
    await fireEvent.click(container.querySelector('.profile-actions md-outlined-button')!);

    const excelNavigation = screen.getAllByRole('button', { name: /Excel 填入/ });
    await waitFor(() => excelNavigation.forEach((button) => {
      expect(button).not.toBeDisabled();
    }));
    await fireEvent.click(screen.getAllByRole('button', { name: /設定/ })[0]);
    expect(await screen.findByRole('combobox', { name: '介面語言' })).toBeInTheDocument();
    resolveTest({ success: true });
    await fireEvent.click(screen.getAllByRole('button', { name: /帳號/ })[0]);
    await waitFor(() => expect(screen.getByText('Primary')).toBeVisible());
    await waitFor(() => excelNavigation.forEach((button) => expect(button).not.toBeDisabled()));
  });

  it('switches every visible setting label to English after saving', async () => {
    const { container } = render(App);
    await fireEvent.click(screen.getAllByRole('button', { name: /設定/ })[0]);
    const language = await screen.findByRole('combobox', { name: '介面語言' }) as HTMLSelectElement;
    await fireEvent.change(language, { target: { value: 'en' } });
    await fireEvent.submit(container.querySelector('.settings-grid')!);

    expect(screen.getByRole('heading', { name: 'Settings' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Workload' })).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('en');
  });

  it('toggles the effective theme from the top bar and persists the choice', async () => {
    render(App);
    expect(document.documentElement.dataset.theme).toBe('light');
    await fireEvent.click(document.querySelector('md-icon-button[aria-label="切換為深色主題"]')!);

    expect(document.documentElement.dataset.theme).toBe('dark');
    expect(JSON.parse(localStorage.getItem('rta-sales-desktop-settings-v2') ?? '{}')).toMatchObject({ theme: 'dark' });
    expect(document.querySelector('md-icon-button[aria-label="切換為亮色主題"]')!).toBeInTheDocument();
  });

  it('follows live system theme changes until the quick toggle pins a preference', async () => {
    let change: ((event: MediaQueryListEvent) => void) | undefined;
    const descriptor = Object.getOwnPropertyDescriptor(window, 'matchMedia');
    const media = {
      matches: false,
      addEventListener: (_name: string, listener: (event: MediaQueryListEvent) => void) => { change = listener; },
      removeEventListener: vi.fn(),
    } as unknown as MediaQueryList;
    Object.defineProperty(window, 'matchMedia', { configurable: true, value: () => media });
    try {
      render(App);
      change?.({ matches: true } as MediaQueryListEvent);
      await waitFor(() => expect(document.documentElement.dataset.theme).toBe('dark'));

      await fireEvent.click(document.querySelector('md-icon-button[aria-label="切換為亮色主題"]')!);
      expect(JSON.parse(localStorage.getItem('rta-sales-desktop-settings-v2') ?? '{}')).toMatchObject({ theme: 'light' });
      change?.({ matches: true } as MediaQueryListEvent);
      expect(document.documentElement.dataset.theme).toBe('light');
    } finally {
      if (descriptor) Object.defineProperty(window, 'matchMedia', descriptor);
      else Reflect.deleteProperty(window, 'matchMedia');
    }
  });

  it('applies a settings-page theme immediately without saving unrelated draft values', async () => {
    render(App);
    await fireEvent.click(screen.getAllByRole('button', { name: /設定/ })[0]);
    const maxJobs = await screen.findByRole('spinbutton', { name: '每次最多查詢工作' }) as HTMLInputElement;
    await fireEvent.input(maxJobs, { target: { value: '17' } });
    await fireEvent.click(screen.getByRole('radio', { name: '深色' }));

    const saved = JSON.parse(localStorage.getItem('rta-sales-desktop-settings-v2') ?? '{}');
    expect(saved).toMatchObject({ theme: 'dark', maxJobs: 2000 });
    expect(maxJobs.value).toBe('17');
    expect(document.documentElement.dataset.theme).toBe('dark');
  });

  it('moves focus and scroll position immediately after page navigation', async () => {
    render(App);
    const main = document.querySelector('#main-content') as HTMLElement;
    main.scrollTop = 240;
    document.documentElement.scrollTop = 240;
    await fireEvent.click(screen.getAllByRole('button', { name: /帳號/ })[0]);
    await waitFor(() => expect(screen.getByRole('heading', { name: '帳號設定檔' })).toBeInTheDocument());

    expect(main.scrollTop).toBe(0);
    expect(document.documentElement.scrollTop).toBe(0);
    expect(document.activeElement).toBe(main);
  });

  it('finishes a background analysis after navigating to settings', async () => {
    let finishQuery!: () => void;
    const queryGate = new Promise<void>((resolve) => { finishQuery = resolve; });
    const listStores = vi.fn(async () => [{ businessId: '107', label: '107 - Central' }]);
    const totals = { saleQuantity: 2, saleAmount: 20, returnQuantity: 0, returnAmount: 0, netQuantity: 2, netSalesAmount: 20 };
    configureBackend({ methods: {
      ListProfiles: vi.fn(async () => [{ id: 'profile-1', displayName: 'Production', enabled: true, priority: 1, hasCredentials: true }]),
      ListSalesAnalysisStores: listStores,
      ListManCodeGroups: vi.fn(async () => []),
      RunSalesAnalysis: vi.fn(async () => { await queryGate; return ({
        operationId: 'keep-1', from: '2026-08-01', to: '2026-08-31', complete: false, pending: true,
        selectedStores: 1, successfulStores: 1, totals,
        stores: [{ businessId: '107', label: '107 - Central', totals }],
        periods: [{
          key: 'current', label: '本期', from: '2026-08-01', to: '2026-08-31', complete: true, successfulStores: 1, totals,
          stores: [{ businessId: '107', label: '107 - Central', totals }],
          items: [{
            storeId: '107', storeLabel: '107 - Central', articleCode: '552646', articleName: 'Mask',
            category1: 'A', category2: 'B', category2Code: 'A02', category3: 'C', category4: 'D', category5: 'E',
            transactionCount: 1, saleQuantity: 2, saleAmount: 20, returnQuantity: 0, returnTransactionCount: 0, returnAmount: 0, netQuantity: 2, netSalesAmount: 20,
          }],
        }],
        weeks: [], queryDurationMs: 10,
      }); }),
      GetSalesAnalysisItems: vi.fn(async () => ({ periodKey: 'current', dict: [''], rows: [] })),
      ClearSalesAnalysis: vi.fn(async () => undefined),
    } });
    render(App);
    await waitFor(() => expect(screen.getByText('107 - Central')).toBeInTheDocument());
    await fireEvent.click(screen.getByText('開始分析'));
    await fireEvent.click(screen.getAllByRole('button', { name: /設定/ })[0]);
    await waitFor(() => expect(screen.getByRole('heading', { name: '設定' })).toBeInTheDocument());
    expect(screen.queryByRole('heading', { name: '銷售額 Top 24' })).not.toBeInTheDocument();
    finishQuery();
    await fireEvent.click(screen.getAllByRole('button', { name: /銷售分析/ })[0]);
    await waitFor(() => expect(screen.getByRole('heading', { name: '銷售額 Top 24' })).toBeInTheDocument());
    await fireEvent.click(screen.getAllByRole('button', { name: /^帳號$/ })[0]);
    await screen.findByRole('heading', { name: '帳號設定檔' });
    await fireEvent.click(screen.getAllByRole('button', { name: /銷售分析/ })[0]);
    await waitFor(() => expect(screen.getByRole('heading', { name: '銷售額 Top 24' })).toBeVisible());
    expect(listStores).toHaveBeenCalledTimes(1);
  });

  it('keeps a workbook scan after visiting accounts and asks to scan again', async () => {
    const { container } = render(App);
    await fireEvent.click(screen.getAllByRole('button', { name: /Excel 填入/ })[0]);
    await waitFor(() => expect(screen.getByRole('heading', { name: '從活頁簿開始' })).toBeInTheDocument());
    await fireEvent.click(container.querySelector('.file-drop-card md-filled-button')!);
    await waitFor(() => expect(screen.getByRole('heading', { name: '掃描摘要' })).toBeInTheDocument());
    expect((container.querySelector('#from-date') as HTMLInputElement).value).toBe('2026-08-01');
    await fireEvent.click(screen.getAllByRole('button', { name: /^帳號$/ })[0]);
    await waitFor(() => expect(screen.getByRole('heading', { name: '帳號設定檔' })).toBeInTheDocument());
    await fireEvent.click(screen.getAllByRole('button', { name: /Excel 填入/ })[0]);
    await waitFor(() => expect(screen.getByRole('heading', { name: '掃描摘要' })).toBeInTheDocument());
    expect((container.querySelector('#from-date') as HTMLInputElement).value).toBe('2026-08-01');
    expect(screen.getByText('若剛新增或啟用帳號，請重新掃描活頁簿。')).toBeInTheDocument();
  });

  it('keeps unsaved workload settings while switching pages', async () => {
    render(App);
    await fireEvent.click(screen.getAllByRole('button', { name: /設定/ })[0]);
    const maxJobs = await screen.findByRole('spinbutton', { name: '每次最多查詢工作' }) as HTMLInputElement;
    await fireEvent.input(maxJobs, { target: { value: '17' } });
    expect(screen.getByText('有尚未儲存的變更')).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: '設定（有尚未儲存的變更）' }).length).toBeGreaterThan(0);
    await fireEvent.click(screen.getAllByRole('button', { name: /銷售分析/ })[0]);
    await waitFor(() => expect(screen.getByRole('heading', { name: '銷售分析' })).toBeInTheDocument());
    await fireEvent.click(screen.getAllByRole('button', { name: '設定（有尚未儲存的變更）' })[0]);
    expect((screen.getByRole('spinbutton', { name: '每次最多查詢工作' }) as HTMLInputElement).value).toBe('17');
  });

});
