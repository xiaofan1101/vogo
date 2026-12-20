import type { DictDataApi } from '#/api/system/dict-data';

import { computed, ref, watch } from 'vue';

import { preferences } from '@vben/preferences';

import { getDictOptionsApi } from '#/api/system/dict-data';
const CACHE_TTL_MS = 5 * 60 * 1000;

const cache = new Map<string, { expiresAt: number; options: Promise<DictDataApi.DictOption[]> }>();

/**
 * 按类型读取字典选项；同一类型在缓存期内只请求一次，失败的请求不缓存。
 * 内置字典的标签由后端按界面语言返回，缓存按语言分开，切换语言后重新读取。
 */
export function loadDictOptions(type: string): Promise<DictDataApi.DictOption[]> {
  const key = `${preferences.app.locale}:${type}`;
  const cached = cache.get(key);
  if (cached && cached.expiresAt > Date.now()) return cached.options;
  const options = getDictOptionsApi([type]).then((data) => data.items[type] ?? []);
  cache.set(key, { expiresAt: Date.now() + CACHE_TTL_MS, options });
  options.catch(() => {
    if (cache.get(key)?.options === options) cache.delete(key);
  });
  return options;
}

/** 字典被修改后清空缓存，下次使用时重新读取。 */
export function invalidateDictOptions(): void {
  cache.clear();
}

/** 组件内使用：随类型和界面语言变化加载选项，读取失败时为空列表（错误由请求层提示）。 */
export function useDictOptions(type: () => string) {
  const options = ref<DictDataApi.DictOption[]>([]);
  let sequence = 0;
  watch(
    [type, () => preferences.app.locale],
    async ([value]) => {
      const current = ++sequence;
      options.value = [];
      try {
        const loaded = await loadDictOptions(value);
        if (current === sequence) options.value = loaded;
      } catch {
        if (current === sequence) options.value = [];
      }
    },
    { immediate: true },
  );
  return options;
}

/** 单值整数字段才转换为数字，多选字段的 jsonb 始终保存字符串数组。 */
export function useDictChoices(type: () => string, numeric?: () => boolean) {
  const options = useDictOptions(type);
  return computed(() =>
    options.value.map(({ label, value }) => ({
      label,
      value: numeric?.() ? Number(value) : value,
    })),
  );
}
