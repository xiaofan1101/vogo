import { shallowRef } from 'vue';

import generatedRegistry from '../../../../../server/internal/service/system/exporttask/generated-permissions.json';
import builtinPermissions from '../../../../../server/internal/service/system/exporttask/permissions.json';

const generatedExports: Record<string, { permissions: string[]; titleKey: string }> =
  generatedRegistry;
export const exportPermissions = {
  ...builtinPermissions,
  ...Object.fromEntries(
    Object.entries(generatedExports).map(([type, entry]) => [type, entry.permissions]),
  ),
};

export function exportTitleKey(type: string) {
  return generatedExports[type]?.titleKey ?? `operations.export.types.${type}`;
}

export type ExportType = `gen_${string}` | keyof typeof builtinPermissions;

/** 预检和创建任务都要求通用创建权限，以及清单中的每一项业务权限。 */
export function canCreateListExport(
  type: ExportType,
  hasAccessByCodes: (codes: string[]) => boolean,
) {
  // 预览和测试生成的页面还没有登记导出类型，缺少权限清单时不允许创建任务。
  if (!Object.hasOwn(exportPermissions, type)) return false;
  const codes = exportPermissions[type as keyof typeof exportPermissions];
  return (
    codes.length > 0 &&
    hasAccessByCodes(['system:export:create']) &&
    codes.every((code) => hasAccessByCodes([code]))
  );
}

export interface ListExport {
  order?: Record<string, string>;
  type: ExportType;
  total?: number;
  filters: Record<string, unknown>;
  context: Record<string, unknown>;
}

// 在列表请求成功后保存相同的查询。翻页参数不参与导出，固定的父级范围对两种全量导出都有效。
export function useListExport() {
  const listExport = shallowRef<ListExport>();
  function setListExport(
    type: ExportType,
    params: object,
    result: { total: number; totalCapped?: boolean },
    fixed: string[] = [],
  ) {
    const order: Record<string, string> = {};
    const filters: Record<string, unknown> = {};
    const context: Record<string, unknown> = {};
    for (const [key, value] of Object.entries(params)) {
      if (
        ['exactTotal', 'page', 'pageSize'].includes(key) ||
        value === undefined ||
        value === null ||
        value === '' ||
        (Array.isArray(value) && value.length === 0 && key !== 'selectedIds')
      )
        continue;
      if (key === 'sortBy' || key === 'sortDirection') {
        order[key] = String(value);
        continue;
      }
      if (key === 'filters' && value === '{}') continue;
      (fixed.includes(key) ? context : filters)[key] = value;
    }
    listExport.value = {
      type,
      context,
      filters,
      ...(Object.keys(order).length > 0 ? { order } : {}),
      total: result.totalCapped ? undefined : result.total,
    };
  }
  return { listExport, setListExport };
}
