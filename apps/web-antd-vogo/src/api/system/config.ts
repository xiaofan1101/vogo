import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace ConfigApi {
  /** 配置值来源：已自定义、继承平台、默认值。 */
  export type Source = 'custom' | 'default' | 'platform';
  export type Kind =
    | 'boolean'
    | 'color'
    | 'gallery-image'
    | 'image'
    | 'markdown'
    | 'number'
    | 'select'
    | 'string'
    | 'textarea';

  /** 一项配置；名称、类型与取值范围由服务端定义。 */
  export interface Setting {
    key: string;
    group: string;
    name: string;
    remark: string;
    kind: Kind;
    value: string;
    defaultValue: string;
    min: number;
    max: number;
    options: string[];
    /** 为 true 时租户没有设置会使用平台的值。 */
    inherit: boolean;
    source: Source;
    /** 平台对租户取值的约束：max 不高于平台、min 不低于平台、subset 只能从平台允许的后缀中选；没有约束时为空。 */
    limit: '' | 'max' | 'min' | 'subset';
    /** limit 依据的平台值。 */
    platformValue: string;
    /** 当前套餐不允许租户修改这一项（品牌设置），显示的是平台的值。 */
    locked: boolean;
  }

  /** 一次配置变更；oldValue 为 null 表示修改前使用默认值或平台值，newValue 为 null 表示恢复默认 */
  export interface Change extends AuditInfo {
    id: string;
    key: string;
    name: string;
    oldValue: null | string;
    newValue: null | string;
  }
  export interface SaveParams {
    values: Record<string, string>;
    /** 恢复继承或默认值的配置。 */
    reset: string[];
  }
}

/** 获取系统配置 */
export async function getConfigSettingsApi() {
  return requestClient.get<{ items: ConfigApi.Setting[] }>('/admin/config/settings');
}

/** 保存系统配置；任一项无效时整页都不保存 */
export async function saveConfigSettingsApi(data: ConfigApi.SaveParams) {
  return requestClient.post('/admin/config/settings', data);
}

/** 获取系统配置变更记录 */
export async function getConfigChangesApi(params: {
  key?: string;
  page: number;
  pageSize: number;
}) {
  return requestClient.get<{ items: ConfigApi.Change[]; total: number }>('/admin/config/changes', {
    params,
  });
}
