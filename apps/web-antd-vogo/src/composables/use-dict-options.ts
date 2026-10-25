import { ref, watch } from 'vue';

import { type DictDataApi, getDictOptionsApi } from '#/api/system/dict-data';
import { $t, $te } from '#/locales';

/** 内置字典的标签是以 dict. 开头的多语言键，管理员自己填写的标签原样显示。 */
const BUILT_IN_LABEL_PREFIX = 'dict.';
const CACHE_TTL_MS = 5 * 60 * 1000;

const cache = new Map<string, { expiresAt: number; options: Promise<DictDataApi.DictOption[]> }>();

export function dictLabel(label: string): string {
  return label.startsWith(BUILT_IN_LABEL_PREFIX) && $te(label) ? $t(label) : label;
}

/** 按类型读取字典选项；同一类型在缓存期内只请求一次，失败的请求不缓存。 */
export function loadDictOptions(type: string): Promise<DictDataApi.DictOption[]> {
  const cached = cache.get(type);
  if (cached && cached.expiresAt > Date.now()) return cached.options;
  const options = getDictOptionsApi([type]).then((data) => data.items[type] ?? []);
  cache.set(type, { expiresAt: Date.now() + CACHE_TTL_MS, options });
  options.catch(() => {
    if (cache.get(type)?.options === options) cache.delete(type);
  });
  return options;
}

/** 字典被修改后清空缓存，下次使用时重新读取。 */
export function invalidateDictOptions(): void {
  cache.clear();
}

/** 组件内使用：随类型变化加载选项，读取失败时为空列表（错误由请求层提示）。 */
export function useDictOptions(type: () => string) {
  const options = ref<DictDataApi.DictOption[]>([]);
  let sequence = 0;
  watch(
    type,
    async (value) => {
      const current = ++sequence;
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
