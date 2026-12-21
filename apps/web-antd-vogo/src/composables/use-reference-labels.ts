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

/** 引用选项接口一次最多按多少个编号查。 */
const REFERENCE_IDS_PER_REQUEST = 100;

/**
 * 按编号到引用选项接口查名称，给远程下拉（useRemoteOptions 的 resolveOptions）补上已选记录的名称。
 * label 把后端返回的识别字段拼成和下拉选项一样的文字。
 */
export function referenceOptionsResolver(
  table: string,
  label: (item: ReferenceApi.Item) => string = referenceLabel,
): (values: string[]) => Promise<{ label: string; value: string }[]> {
  return async (values) => {
    const options: { label: string; value: string }[] = [];
    for (let i = 0; i < values.length; i += REFERENCE_IDS_PER_REQUEST) {
      const data = await getReferenceOptionsApi({
        table,
        ids: values.slice(i, i + REFERENCE_IDS_PER_REQUEST),
      });
      options.push(...data.items.map((item) => ({ label: label(item), value: item.id })));
    }
    return options;
  };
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
