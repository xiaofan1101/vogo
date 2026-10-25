import { requestClient } from '#/api/request';

export namespace ConfigApi {
  /** 配置值来源：已自定义、继承平台、默认值。 */
  export type Source = 'custom' | 'default' | 'platform';
  export type Kind = 'boolean' | 'number' | 'select' | 'string' | 'textarea';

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
