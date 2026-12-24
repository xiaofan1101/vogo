import { readonly, ref } from 'vue';

export type Appearance = 'dark' | 'light';

const STORAGE_KEY = 'vogo.portal.appearance';

function savedAppearance(): Appearance | undefined {
  try {
    const value = localStorage.getItem(STORAGE_KEY);
    return value === 'dark' || value === 'light' ? value : undefined;
  } catch {
    // 浏览器禁用了本地存储：每次都跟随系统。
    return undefined;
  }
}

function systemAppearance(): Appearance {
  return matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

const appearance = ref<Appearance>('light');

function apply(value: Appearance): void {
  appearance.value = value;
  document.documentElement.dataset.theme = value;
}

/** 深浅外观：没有选过时跟随系统，选过后记在浏览器里。只有提供两种配色的模板显示切换按钮。 */
export function useAppearance() {
  return {
    appearance: readonly(appearance),
    init: () => apply(savedAppearance() ?? systemAppearance()),
    toggle(): void {
      const next = appearance.value === 'dark' ? 'light' : 'dark';
      apply(next);
      try {
        localStorage.setItem(STORAGE_KEY, next);
      } catch {
        // 存不下时只在本次访问生效。
      }
    },
  };
}
