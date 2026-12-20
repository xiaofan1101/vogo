import { requestClient } from '#/api/request';

export namespace ReferenceApi {
  export interface Item {
    id: string;
    /** 后端只返回该资源登记的识别字段，编码值已按界面语言翻译。 */
    fields: Record<string, string>;
  }
  export interface OptionsParams {
    table: string;
    keyword?: string;
    ids?: string[];
    /** 树形父表的直接上级，根层传 '0'。 */
    pid?: string;
  }
}

export async function getReferenceOptionsApi(params: ReferenceApi.OptionsParams) {
  return requestClient.get<{ items: ReferenceApi.Item[] }>('/admin/reference/options', {
    params,
    paramsSerializer: 'brackets',
  });
}
