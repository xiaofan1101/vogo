import type { PreferencesExtension } from '../src/types';

import {
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from 'vitest';

import { defaultPreferences } from '../src/config';
import { isDarkTheme } from '../src/update-css-variables';

describe('preferences', () => {
  let PreferenceManager: typeof import('../src/preferences').PreferenceManager;
  let preferenceManager: InstanceType<
    typeof import('../src/preferences').PreferenceManager
  >;

  // 持有 stub 的 mock 引用：断言与重置都走 mock 本体，
  // 避免经由全局 Storage 类型读取方法引用（unbound-method 误报）。
  const createStorageMock = () => ({
    clear: vi.fn(),
    getItem: vi.fn((_key: string): null | string => null),
    key: vi.fn((_index: number): null | string => null),
    length: 0,
    removeItem: vi.fn(),
    setItem: vi.fn(),
  });

  const localStorageMock = createStorageMock();

  const sessionStorageMock = createStorageMock();

  vi.stubGlobal('localStorage', localStorageMock);

  vi.stubGlobal('sessionStorage', sessionStorageMock);

  beforeAll(async () => {
    ({ PreferenceManager } = await import('../src/preferences'));
  });

  beforeEach(() => {
    vi.stubGlobal(
      'matchMedia',
      vi.fn((query) => ({
        addEventListener: vi.fn(),
        addListener: vi.fn(), // Deprecated
        dispatchEvent: vi.fn(),
        matches: query === '(prefers-color-scheme: dark)',
        media: query,
        onchange: null,
        removeEventListener: vi.fn(),
        removeListener: vi.fn(), // Deprecated
      })),
    );
    localStorageMock.getItem.mockImplementation(() => null);
    localStorageMock.removeItem.mockReset();
    localStorageMock.setItem.mockReset();
    sessionStorageMock.getItem.mockImplementation(() => null);
    sessionStorageMock.removeItem.mockReset();
    sessionStorageMock.setItem.mockReset();
    preferenceManager = new PreferenceManager();
  });

  it('loads default preferences if no saved preferences found', () => {
    const preferences = preferenceManager.getPreferences();
    expect(preferences).toEqual(defaultPreferences);
  });

  it('uses memory storage until preferences are initialized', async () => {
    const warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {});
    vi.useFakeTimers();

    try {
      const manager = new PreferenceManager();
      manager.updatePreferences({ app: { locale: 'en-US' } });
      await vi.advanceTimersByTimeAsync(151);

      expect(localStorageMock.setItem).not.toHaveBeenCalled();

      await manager.initPreferences({
        namespace: 'testNamespace',
      });
      localStorageMock.setItem.mockClear();

      manager.updatePreferences({ app: { locale: 'en-US' } });
      await vi.advanceTimersByTimeAsync(151);

      expect(localStorageMock.setItem).toHaveBeenCalledWith(
        'testNamespace-preferences',
        expect.any(String),
      );
      expect(
        localStorageMock.setItem.mock.calls.every(([key]) =>
          key.startsWith('testNamespace-'),
        ),
      ).toBe(true);
      expect(warnSpy).not.toHaveBeenCalledWith(
        expect.stringContaining('empty prefix'),
      );
    } finally {
      vi.clearAllTimers();
      warnSpy.mockRestore();
      vi.useRealTimers();
    }
  });

  it('initializes preferences with overrides', async () => {
    const overrides: any = {
      app: {
        locale: 'en-US',
      },
    };
    await preferenceManager.initPreferences({
      namespace: 'testNamespace',
      overrides,
    });

    // 等待防抖动操作完成
    // await new Promise((resolve) => setTimeout(resolve, 300)); // 等待100毫秒

    const expected = {
      ...defaultPreferences,
      app: {
        ...defaultPreferences.app,
        ...overrides.app,
      },
    };

    expect(preferenceManager.getPreferences()).toEqual(expected);
  });

  it('updates theme mode correctly', () => {
    preferenceManager.updatePreferences({
      theme: {
        mode: 'light',
      },
    });

    expect(preferenceManager.getPreferences().theme.mode).toBe('light');
  });

  it.each([false, true])(
    'follows system changes in auto mode (initial dark: %s)',
    async (initialDark) => {
      let systemDark = initialDark;
      const systemEvents = new EventTarget();
      const mediaMock = vi
        .spyOn(window, 'matchMedia')
        .mockImplementation((query) => {
          const isSystemTheme = query === '(prefers-color-scheme: dark)';
          const events = isSystemTheme ? systemEvents : new EventTarget();
          return {
            addEventListener: events.addEventListener.bind(events),
            addListener: vi.fn(),
            dispatchEvent: events.dispatchEvent.bind(events),
            matches: isSystemTheme && systemDark,
            media: query,
            onchange: null,
            removeEventListener: events.removeEventListener.bind(events),
            removeListener: vi.fn(),
          };
        });

      try {
        await preferenceManager.initPreferences({
          namespace: `system-theme-${initialDark}`,
          overrides: { theme: { mode: 'auto' } },
        });
        expect(document.documentElement.classList.contains('dark')).toBe(
          initialDark,
        );

        for (const dark of [!initialDark, initialDark, !initialDark]) {
          systemDark = dark;
          systemEvents.dispatchEvent(
            Object.assign(new Event('change'), { matches: dark }),
          );
          expect(document.documentElement.classList.contains('dark')).toBe(
            dark,
          );
          expect(preferenceManager.getPreferences().theme.mode).toBe('auto');
        }

        const manualMode = initialDark ? 'dark' : 'light';
        preferenceManager.updatePreferences({ theme: { mode: manualMode } });
        systemDark = !initialDark;
        systemEvents.dispatchEvent(
          Object.assign(new Event('change'), { matches: systemDark }),
        );
        expect(document.documentElement.classList.contains('dark')).toBe(
          initialDark,
        );
        expect(preferenceManager.getPreferences().theme.mode).toBe(manualMode);
      } finally {
        mediaMock.mockRestore();
      }
    },
  );

  describe('temporary theme switch', () => {
    const NAMESPACE = 'temporary-theme';
    const TEMPORARY_KEY = `${NAMESPACE}-preferences-theme-temporary`;
    const root = document.documentElement;
    let stored: Map<string, string>;
    let systemDark: boolean;
    let systemEvents: EventTarget;
    let mediaMock: ReturnType<typeof vi.spyOn>;

    // 保存偏好设置有 150ms 防抖，等它结束再观察。
    const waitForSave = () =>
      new Promise((resolve) => setTimeout(resolve, 200));

    const changeSystem = (dark: boolean) => {
      systemDark = dark;
      systemEvents.dispatchEvent(
        Object.assign(new Event('change'), { matches: dark }),
      );
    };

    // 模拟打开（或刷新）页面：新建一个偏好设置实例并从本浏览器的存储加载，外观默认跟随系统。
    const openPage = async () => {
      const manager = new PreferenceManager();
      await manager.initPreferences({
        namespace: NAMESPACE,
        overrides: { theme: { mode: 'auto' } },
      });
      await waitForSave();
      return manager;
    };

    beforeEach(() => {
      stored = new Map();
      localStorageMock.getItem.mockImplementation(
        (key: string) => stored.get(key) ?? null,
      );
      localStorageMock.setItem.mockImplementation(
        (key: string, value: string) => {
          stored.set(key, value);
        },
      );
      localStorageMock.removeItem.mockImplementation((key: string) => {
        stored.delete(key);
      });
      systemDark = false;
      systemEvents = new EventTarget();
      mediaMock = vi
        .spyOn(window, 'matchMedia')
        .mockImplementation((query) => ({
          addEventListener: systemEvents.addEventListener.bind(systemEvents),
          addListener: vi.fn(),
          dispatchEvent: systemEvents.dispatchEvent.bind(systemEvents),
          matches: query === '(prefers-color-scheme: dark)' && systemDark,
          media: query,
          onchange: null,
          removeEventListener:
            systemEvents.removeEventListener.bind(systemEvents),
          removeListener: vi.fn(),
        }));
    });

    afterEach(() => {
      mediaMock.mockRestore();
    });

    it('keeps the switch after reloading without touching the theme preference', async () => {
      const page = await openPage();

      page.setTemporaryThemeMode('dark');
      await waitForSave();
      const reloaded = await openPage();

      expect(reloaded.isDarkMode()).toBe(true);
      expect(root.classList.contains('dark')).toBe(true);
      expect(reloaded.getPreferences().theme.mode).toBe('auto');
      expect(
        JSON.parse(stored.get(`${NAMESPACE}-preferences-theme`)!).value,
      ).toBe('auto');
    });

    it('ends at the next system change while the page is open', async () => {
      const page = await openPage();
      page.setTemporaryThemeMode('dark');

      changeSystem(true);
      changeSystem(false);

      expect(page.isDarkMode()).toBe(false);
      expect(stored.has(TEMPORARY_KEY)).toBe(false);
    });

    it('ends when the system changed while the page was closed', async () => {
      const page = await openPage();
      page.updatePreferences({ theme: { mode: 'light' } });
      page.setTemporaryThemeMode('dark');
      await waitForSave();

      systemDark = true;
      const reopened = await openPage();

      expect(reopened.isDarkMode()).toBe(false);
      expect(stored.has(TEMPORARY_KEY)).toBe(false);
    });

    it('ends when switched back to what the preferences show', async () => {
      const page = await openPage();
      page.setTemporaryThemeMode('dark');

      page.setTemporaryThemeMode('light');

      expect(page.isDarkMode()).toBe(false);
      expect(stored.has(TEMPORARY_KEY)).toBe(false);
    });

    it('survives re-applying the same appearance but ends when it changes', async () => {
      const page = await openPage();
      page.setTemporaryThemeMode('dark');

      page.updatePreferences({ theme: { mode: 'auto' } });
      expect(page.isDarkMode()).toBe(true);

      page.updatePreferences({ theme: { mode: 'light' } });
      expect(page.isDarkMode()).toBe(false);
      expect(root.classList.contains('dark')).toBe(false);
      expect(stored.has(TEMPORARY_KEY)).toBe(false);
    });

    it('follows a switch made in another tab of the same browser', async () => {
      const otherTab = await openPage();
      const page = await openPage();

      page.setTemporaryThemeMode('dark');
      await waitForSave();
      window.dispatchEvent(new StorageEvent('storage', { key: TEMPORARY_KEY }));
      await waitForSave();

      expect(otherTab.isDarkMode()).toBe(true);
    });
  });

  it('updates color modes correctly', () => {
    preferenceManager.updatePreferences({
      app: { colorGrayMode: true, colorWeakMode: true },
    });

    expect(preferenceManager.getPreferences().app.colorGrayMode).toBe(true);
    expect(preferenceManager.getPreferences().app.colorWeakMode).toBe(true);
  });

  it('marks the page while compact mode is on', () => {
    const root = document.documentElement;

    preferenceManager.updatePreferences({ app: { compact: true } });
    expect(root.classList.contains('compact-mode')).toBe(true);

    preferenceManager.updatePreferences({ app: { compact: false } });
    expect(root.classList.contains('compact-mode')).toBe(false);
  });

  it('resets preferences to default', async () => {
    // 先更新一些偏好设置
    preferenceManager.updatePreferences({
      theme: {
        mode: 'light',
      },
    });

    // 然后重置偏好设置
    await preferenceManager.resetPreferences();

    expect(preferenceManager.getPreferences()).toEqual(defaultPreferences);
  });

  it('applies reset side effects before persisting preferences', async () => {
    preferenceManager.updatePreferences({
      theme: {
        mode: 'light',
      },
    });
    expect(document.documentElement.classList.contains('dark')).toBe(false);

    const resetPromise = preferenceManager.resetPreferences();

    expect(preferenceManager.getPreferences().theme.mode).toBe(
      defaultPreferences.theme.mode,
    );
    expect(document.documentElement.classList.contains('dark')).toBe(true);

    await resetPromise;
  });

  it('updates isMobile correctly', () => {
    // 模拟移动端状态
    vi.stubGlobal(
      'matchMedia',
      vi.fn().mockImplementation((query) => ({
        addEventListener: vi.fn(),
        addListener: vi.fn(),
        dispatchEvent: vi.fn(),
        matches: query === '(max-width: 768px)',
        media: query,
        onchange: null,
        removeEventListener: vi.fn(),
        removeListener: vi.fn(),
      })),
    );

    preferenceManager.updatePreferences({
      app: { isMobile: true },
    });

    expect(preferenceManager.getPreferences().app.isMobile).toBe(true);
  });

  it('updates the locale preference correctly', () => {
    preferenceManager.updatePreferences({
      app: { locale: 'en-US' },
    });

    expect(preferenceManager.getPreferences().app.locale).toBe('en-US');
  });

  it('updates the sidebar width correctly', () => {
    preferenceManager.updatePreferences({
      sidebar: { width: 200 },
    });

    expect(preferenceManager.getPreferences().sidebar.width).toBe(200);
  });
  it('updates the sidebar collapse state correctly', () => {
    preferenceManager.updatePreferences({
      sidebar: { collapsed: true },
    });

    expect(preferenceManager.getPreferences().sidebar.collapsed).toBe(true);
  });
  it('updates the navigation style type correctly', () => {
    preferenceManager.updatePreferences({
      navigation: { styleType: 'flat' },
    } as any);

    expect(preferenceManager.getPreferences().navigation.styleType).toBe(
      'flat',
    );
  });

  it('resets preferences to default correctly', async () => {
    // 先更新一些偏好设置
    preferenceManager.updatePreferences({
      app: { locale: 'en-US' },
      sidebar: { collapsed: true, width: 200 },
      theme: {
        mode: 'light',
      },
    });

    // 然后重置偏好设置
    await preferenceManager.resetPreferences();

    expect(preferenceManager.getPreferences()).toEqual(defaultPreferences);
  });

  it('does not update undefined preferences', () => {
    const originalPreferences = preferenceManager.getPreferences();

    preferenceManager.updatePreferences({
      app: { nonexistentField: 'value' },
    } as any);

    expect(preferenceManager.getPreferences()).toEqual(originalPreferences);
  });

  it('reverts to default when a preference field is deleted', () => {
    preferenceManager.updatePreferences({
      app: { locale: 'en-US' },
    });

    preferenceManager.updatePreferences({
      app: { locale: undefined },
    });

    expect(preferenceManager.getPreferences().app.locale).toBe('en-US');
  });

  it('ignores updates with invalid preference value types', () => {
    const originalPreferences = preferenceManager.getPreferences();

    preferenceManager.updatePreferences({
      app: { isMobile: 'true' as unknown as boolean }, // 错误类型
    });

    expect(preferenceManager.getPreferences()).toEqual(originalPreferences);
  });

  it('merges nested preference objects correctly', () => {
    preferenceManager.updatePreferences({
      app: { name: 'New App Name' },
    });

    const expected = {
      ...defaultPreferences,
      app: {
        ...defaultPreferences.app,
        name: 'New App Name',
      },
    };

    expect(preferenceManager.getPreferences()).toEqual(expected);
  });

  it('applies updates immediately after initialization', async () => {
    const overrides: any = {
      app: {
        locale: 'en-US',
      },
    };

    await preferenceManager.initPreferences({
      namespace: 'apply-updates',
      overrides,
    });

    preferenceManager.updatePreferences({
      theme: { mode: 'light' },
    });

    expect(preferenceManager.getPreferences().theme.mode).toBe('light');
  });

  it('initializes custom preferences extension with default values', async () => {
    const extension: PreferencesExtension = {
      fields: [
        {
          component: 'switch',
          defaultValue: true,
          key: 'enableWorkbench',
          label: '启用工作台',
        },
        {
          component: 'select',
          defaultValue: 'single',
          key: 'tenantMode',
          label: '租户模式',
          options: [
            { label: '单租户', value: 'single' },
            { label: '多租户', value: 'multi' },
          ],
        },
      ],
      tabLabel: '扩展',
      title: '业务偏好',
    };

    await preferenceManager.initPreferences({
      extension,
      namespace: 'custom-defaults',
    });

    expect(preferenceManager.getPreferencesExtension()).toEqual(extension);
    expect(preferenceManager.getCustomPreferences()).toEqual({
      enableWorkbench: true,
      tenantMode: 'single',
    });
  });

  it('does not expose mutable custom preference baselines or extension schema', async () => {
    const extension: PreferencesExtension = {
      fields: [
        {
          component: 'number',
          componentProps: {
            max: 10,
            min: 2,
            step: 2,
          },
          defaultValue: 4,
          key: 'pageSize',
          label: '分页大小',
        },
      ],
      tabLabel: '扩展',
      title: '业务偏好',
    };

    await preferenceManager.initPreferences({
      extension,
      namespace: 'custom-readonly',
    });

    const initialCustomPreferences =
      preferenceManager.getInitialCustomPreferences<{
        pageSize: number;
      }>() as { pageSize: number };
    const preferencesExtension = preferenceManager.getPreferencesExtension<{
      pageSize: number;
    }>() as {
      fields: Array<{ componentProps?: { max?: number }; label: string }>;
    };
    const [firstField] = preferencesExtension.fields;

    initialCustomPreferences.pageSize = 8;
    expect(firstField).toBeDefined();
    expect(firstField?.componentProps).toBeDefined();

    if (!firstField || !firstField.componentProps) {
      return;
    }

    firstField.label = '已修改';
    firstField.componentProps.max = 20;

    expect(preferenceManager.getInitialCustomPreferences()).toEqual({
      pageSize: 4,
    });
    expect(preferenceManager.getPreferencesExtension()).toEqual(extension);
  });

  it('updates and resets custom preferences correctly', async () => {
    await preferenceManager.initPreferences({
      extension: {
        fields: [
          {
            component: 'number',
            defaultValue: 20,
            key: 'pageSize',
            label: '分页大小',
          },
          {
            component: 'input',
            defaultValue: '日报',
            key: 'reportTitle',
            label: '报表标题',
          },
        ],
        tabLabel: '扩展',
      },
      namespace: 'custom-reset',
    });

    preferenceManager.updateCustomPreferences({
      pageSize: 50,
      reportTitle: '月报',
    });

    expect(preferenceManager.getCustomPreferences()).toEqual({
      pageSize: 50,
      reportTitle: '月报',
    });

    await preferenceManager.resetPreferences();

    expect(preferenceManager.getCustomPreferences()).toEqual({
      pageSize: 20,
      reportTitle: '日报',
    });
  });

  it('ignores invalid custom preferences updates', async () => {
    await preferenceManager.initPreferences({
      extension: {
        fields: [
          {
            component: 'switch',
            defaultValue: true,
            key: 'enableWorkbench',
            label: '启用工作台',
          },
          {
            component: 'select',
            defaultValue: 'single',
            key: 'tenantMode',
            label: '租户模式',
            options: [
              { label: '单租户', value: 'single' },
              { label: '多租户', value: 'multi' },
            ],
          },
        ],
        tabLabel: '扩展',
      },
      namespace: 'custom-invalid',
    });

    const originalCustomPreferences = preferenceManager.getCustomPreferences();

    preferenceManager.updateCustomPreferences({
      enableWorkbench: 'true' as unknown as boolean,
      tenantMode: 'unknown',
      unknownField: 'value',
    } as any);

    expect(preferenceManager.getCustomPreferences()).toEqual(
      originalCustomPreferences,
    );
  });

  it('enforces custom number field min max and step constraints', async () => {
    await preferenceManager.initPreferences({
      extension: {
        fields: [
          {
            component: 'number',
            componentProps: {
              max: 10,
              min: 2,
              step: 2,
            },
            defaultValue: 4,
            key: 'pageSize',
            label: '分页大小',
          },
        ],
        tabLabel: '扩展',
      },
      namespace: 'custom-number-constraints',
    });

    preferenceManager.updateCustomPreferences({
      pageSize: 8,
    });

    expect(preferenceManager.getCustomPreferences()).toEqual({
      pageSize: 8,
    });

    preferenceManager.updateCustomPreferences({
      pageSize: 1,
    });

    expect(preferenceManager.getCustomPreferences()).toEqual({
      pageSize: 8,
    });

    preferenceManager.updateCustomPreferences({
      pageSize: 12,
    });

    expect(preferenceManager.getCustomPreferences()).toEqual({
      pageSize: 8,
    });

    preferenceManager.updateCustomPreferences({
      pageSize: 5,
    });

    expect(preferenceManager.getCustomPreferences()).toEqual({
      pageSize: 8,
    });
  });

  it('filters cached custom number values that violate field constraints', async () => {
    localStorageMock.getItem.mockImplementation((key) => {
      if (key.endsWith('cache-preferences-custom')) {
        return JSON.stringify({
          value: {
            pageSize: 5,
          },
        });
      }

      return null;
    });

    await preferenceManager.initPreferences({
      extension: {
        fields: [
          {
            component: 'number',
            componentProps: {
              max: 10,
              min: 2,
              step: 2,
            },
            defaultValue: 4,
            key: 'pageSize',
            label: '分页大小',
          },
        ],
        tabLabel: '扩展',
      },
      namespace: 'custom-number-cache',
    });

    expect(preferenceManager.getCustomPreferences()).toEqual({
      pageSize: 4,
    });
  });
});

describe('isDarkTheme', () => {
  it('should return true for dark theme', () => {
    expect(isDarkTheme('dark')).toBe(true);
  });

  it('should return false for light theme', () => {
    expect(isDarkTheme('light')).toBe(false);
  });

  it('should return system preference for auto theme', () => {
    vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({
      addEventListener: vi.fn(),
      addListener: vi.fn(), // Deprecated
      dispatchEvent: vi.fn(),
      matches: query === '(prefers-color-scheme: dark)',
      media: query,
      onchange: null,
      removeEventListener: vi.fn(),
      removeListener: vi.fn(), // Deprecated
    }));

    expect(isDarkTheme('auto')).toBe(true);
    expect(window.matchMedia).toHaveBeenCalledWith(
      '(prefers-color-scheme: dark)',
    );
  });
});
