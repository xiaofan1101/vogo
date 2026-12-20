import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';

import { requestClient } from '#/api/request';

export namespace ConfigApi {
  /** 配置值来源：已自定义、继承平台、默认值。 */
  export type Source = 'custom' | 'default' | 'platform';
  export type Kind =
    | 'boolean'
    | 'color'
    | 'extensions'
    | 'gallery-image'
    | 'image'
    | 'ip-allowlist'
    | 'ip-blocklist'
    | 'markdown'
    | 'multi-select'
    | 'number'
    | 'secret'
    | 'select'
    | 'storage-config'
    | 'string'
    | 'textarea'
    | 'timezone';

  /** 下拉、多选配置的一个选项；名称由服务端按界面语言翻译。 */
  export interface Option {
    value: string;
    label: string;
  }

  /** 配置页的一个分组；标题由服务端按界面语言翻译，按显示顺序返回。 */
  export interface Group {
    key: string;
    title: string;
  }

  /** 一项配置；类型与取值范围由服务端定义，名称、说明和选项名称由服务端按界面语言翻译。 */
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
    options: Option[];
    /** 为 true 时租户没有设置会使用平台的值。 */
    inherit: boolean;
    source: Source;
    /** 平台对租户取值的约束：max 不高于平台、min 不低于平台、subset 只能从平台允许的后缀中选；没有约束时为空。 */
    limit: '' | 'max' | 'min' | 'subset';
    /** limit 依据的平台值。 */
    platformValue: string;
    /** 当前套餐不允许租户修改这一项（品牌设置），显示的是平台的值。 */
    locked: boolean;
    /** 密文配置（kind 为 secret）是否已设置；密文配置的 value 总是空，不返回内容。 */
    secretSet: boolean;
  }

  /** 指标端点的实际状态；error 是最近一次按配置开启或换地址失败的原因，失败时保留原来的端点。 */
  export interface MetricsEndpointStatus {
    running: boolean;
    address: string;
    tokenRequired: boolean;
    error: string;
  }

  /** 链路追踪的实际状态；collector 只含上报地址的协议和主机。 */
  export interface TracingExportStatus {
    running: boolean;
    collector: string;
    samplePercent: number;
    error: string;
    /** 开启后最近一次发送失败的原因和时间（UTC，RFC 3339）；没有失败时都为空。 */
    lastExportError: string;
    lastExportErrorAt: string;
  }

  /** 处理本次请求的服务进程里，指标端点和链路追踪的实际状态；只返回给平台。 */
  export interface ObservabilityStatus {
    metrics: MetricsEndpointStatus;
    tracing: TracingExportStatus;
  }

  export interface SettingsResult {
    items: Setting[];
    groups: Group[];
    observability: null | ObservabilityStatus;
  }

  export type Section = 'ip-allowlist' | 'ip-blocklist' | 'login-policy' | 'network';

  export interface SecuritySettings {
    items: Setting[];
    clientIp?: string;
  }

  /** 一次配置变更；oldValue 为 null 表示修改前使用默认值或平台值，newValue 为 null 表示恢复默认 */
  export interface Change extends AuditInfo {
    id: string;
    key: string;
    name: string;
    oldValue: null | string;
    newValue: null | string;
    /** 密文配置：oldValue、newValue 为空串表示已设置，不记内容。 */
    secret: boolean;
  }
  export interface SaveParams {
    values: Record<string, string>;
    /** 恢复继承或默认值的配置。 */
    reset: string[];
  }
}

/** 获取系统配置 */
export async function getConfigSettingsApi() {
  return requestClient.get<ConfigApi.SettingsResult>('/admin/config/settings');
}

/** 保存系统配置；任一项无效时整页都不保存 */
export async function updateConfigSettingsApi(data: ConfigApi.SaveParams) {
  return requestClient.post('/admin/config/settings', data);
}

/** 获取系统配置变更记录 */
export async function getConfigChangesApi(
  params: ListOrder & {
    key?: string;
    section?: ConfigApi.Section;
    page: number;
    pageSize: number;
  },
) {
  return requestClient.get<{ items: ConfigApi.Change[]; total: number }>(
    params.section ? '/admin/config/security/changes' : '/admin/config/changes',
    {
      params,
    },
  );
}

export function getSecuritySettingsApi(section: ConfigApi.Section) {
  return requestClient.get<ConfigApi.SecuritySettings>('/admin/config/security/settings', {
    params: { section },
  });
}

export function updateSecuritySettingsApi(section: ConfigApi.Section, data: ConfigApi.SaveParams) {
  return requestClient.post('/admin/config/security/settings', { section, ...data });
}
