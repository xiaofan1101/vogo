import { effectScope, nextTick } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { useAntdDesignTokens } from '../use-design-tokens';

const state = await vi.hoisted(async () => {
  const { reactive, ref } = await import('vue');
  return {
    colors: new Map<string, string>(),
    isDark: ref(false),
    preferences: reactive({ theme: { mode: 'auto' } }),
  };
});

vi.mock('@vben/preferences', () => ({
  preferences: state.preferences,
  usePreferences: () => ({ isDark: state.isDark }),
}));

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('design tokens', () => {
  it('re-reads the colors when only the displayed light/dark changes', async () => {
    state.colors.set('--card', '0 0% 100%');
    vi.stubGlobal('getComputedStyle', () => ({
      getPropertyValue: (name: string) => state.colors.get(name) ?? '',
    }));
    const scope = effectScope();
    const { tokens } = scope.run(() => useAntdDesignTokens())!;
    expect(tokens.colorBgContainer).toBe('hsl(0 0% 100%)');

    // 太阳/月亮按钮临时切到深色：偏好设置不变，页面的配色变量已经换成深色。
    state.colors.set('--card', '240 6% 10%');
    state.isDark.value = true;
    await nextTick();

    expect(tokens.colorBgContainer).toBe('hsl(240 6% 10%)');
    scope.stop();
  });
});
