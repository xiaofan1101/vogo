import { requestClient } from '#/api/request';

export namespace GenApi {
  export interface TableItem {
    tableName: string;
    tableComment: string;
  }
  export interface ColumnItem {
    name: string;
    type: string;
    goType: string;
    tsType: string;
    comment: string;
    isNullable: boolean;
    isPrimary: boolean;
  }
  export interface CodesItem {
    id: number;
    tableName: string;
    tableComment: string;
    moduleName: string;
    businessName: string;
    schemaName: string;
    genType: number;
    genTemplate: string;
    status: number;
    createdAt: string;
  }
  export interface EditParams {
    id?: number;
    tableName: string;
    tableComment?: string;
    moduleName: string;
    businessName: string;
    schemaName?: string;
    genType?: number;
    genTemplate?: string;
    options?: string;
    masterColumns?: string;
    remark?: string;
  }
  export interface PreviewFile {
    name: string;
    path: string;
    content: string;
  }
}

export async function getGenTableListApi(tableName?: string) {
  return requestClient.get<GenApi.TableItem[]>('/admin/gen/table/list', {
    params: { tableName },
  });
}

export async function getGenColumnListApi(
  tableName: string,
  schema = 'shared',
) {
  return requestClient.get<GenApi.ColumnItem[]>('/admin/gen/column/list', {
    params: { tableName, schema },
  });
}

export async function getGenCodesListApi(params: {
  page?: number;
  pageSize?: number;
  tableName?: string;
}) {
  return requestClient.get<{ items: GenApi.CodesItem[]; total: number }>(
    '/admin/gen/list',
    { params },
  );
}

export async function editGenCodesApi(data: GenApi.EditParams) {
  return requestClient.post('/admin/gen/edit', data);
}

export async function deleteGenCodesApi(ids: number[]) {
  return requestClient.post('/admin/gen/delete', { ids });
}

export async function previewGenCodeApi(params: {
  comment?: string;
  module: string;
  schema?: string;
  tableName: string;
}) {
  return requestClient.get<{ files: GenApi.PreviewFile[] }>(
    '/admin/gen/preview',
    { params },
  );
}

export async function executeGenCodeApi(data: {
  comment?: string;
  module: string;
  schema?: string;
  tableName: string;
}) {
  return requestClient.post<{ files: string[] }>('/admin/gen/execute', data);
}
