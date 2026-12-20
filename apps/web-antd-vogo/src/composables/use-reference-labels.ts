import type { ReferenceApi } from '#/api/core/reference';

import { ref, watch } from 'vue';

import { preferences } from '@vben/preferences';

import { getReferenceOptionsApi } from '#/api/core/reference';
import { joinList } from '#/utils/list-text';

export function referenceLabel(item: ReferenceApi.Item) {
  return joinList(Object.values(item.fields).filter(Boolean)) || item.id;
}

export function referencePath(item: ReferenceApi.Item) {
  return item.path?.map(referenceLabel).join(' / ') || referenceLabel(item);
}

type ReferenceValue = null | string | string[] | undefined;
function ids(value: ReferenceValue) {
  return (Array.isArray(value) ? value : [value]).filter((id): id is string => !!id && id !== '0');
}

/** 列表按列批量回显。每个字段可包含多个 ID，不能逐行请求，也不能改变返回的字段顺序。 */
export function useReferenceLabels(
  table: string,
  values: () => ReferenceValue[],
  includePath = false,
) {
  const labels = ref(new Map<string, string>());
  watch(
    [() => preferences.app.locale, () => [...new Set(values().flatMap((value) => ids(value)))]],
    async ([, wanted], _, onCleanup) => {
      let active = true;
      onCleanup(() => {
        active = false;
      });
      // 刷新后即使 ID 不变，父表名称、数据权限或租户也可能已经变化。
      labels.value.clear();
      for (let i = 0; i < wanted.length; i += 100) {
        try {
          const data = await getReferenceOptionsApi({
            table,
            ids: wanted.slice(i, i + 100),
            ...(includePath ? { includePath } : {}),
          });
          if (!active) return;
          for (const item of data.items) {
            labels.value.set(item.id, includePath ? referencePath(item) : referenceLabel(item));
          }
        } catch {
          // 没有父表权限时请求层不提示，显示原始 ID；其他错误已提示。不再发出剩余批次。
          return;
        }
      }
    },
    { immediate: true },
  );
  return (value: ReferenceValue) => joinList(ids(value).map((id) => labels.value.get(id) || id));
}
