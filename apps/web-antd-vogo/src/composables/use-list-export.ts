import { shallowRef } from 'vue';

import exportPermissions from '../../../server/internal/service/system/exporttask/permissions.json';

export { exportPermissions };

export type ExportType = keyof typeof exportPermissions;

/** 预检和创建任务都要求通用创建权限，以及清单中的每一项业务权限。 */
export function canCreateListExport(
  type: ExportType,
  hasAccessByCodes: (codes: string[]) => boolean,
) {
  const codes = exportPermissions[type];
  return (
    codes.length > 0 &&
    hasAccessByCodes(['system:export:create']) &&
    codes.every((code) => hasAccessByCodes([code]))
  );
}

export interface ListExport {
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
    const filters: Record<string, unknown> = {};
    const context: Record<string, unknown> = {};
    for (const [key, value] of Object.entries(params)) {
      if (
        ['exactTotal', 'page', 'pageSize'].includes(key) ||
        value === undefined ||
        value === null ||
        value === ''
      )
        continue;
      if (key === 'filters' && value === '{}') continue;
      (fixed.includes(key) ? context : filters)[key] = value;
    }
    listExport.value = {
      type,
      context,
      filters,
      total: result.totalCapped ? undefined : result.total,
    };
  }
  return { listExport, setListExport };
}
