import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { requestClient } from '#/api/request';

export namespace GenApi {
  // 数据库表
  export interface TableItem {
    tableName: string;
    tableComment: string;
  }

  // 列信息
  export interface ColumnItem {
    refTable?: string;
    name: string;
    type: string;
    sqlType: string;
    length: number;
    goType: string;
    tsType: string;
    comment: string;
    hasDefault?: boolean;
    isNullable: boolean;
    isPrimary: boolean;
    index: string;
  }

  // 配置列表项
  export interface CodesItem {
    id: string;
    genType: number;
    genTemplate: number;
    varName: string;
    dbName: string;
    tableName: string;
    tableComment: string;
    moduleName: string;
    businessName: string;
    genStatus: number;
    createdAt: string;
  }

  // 配置详情
  export interface CodesDetail {
    id: string;
    genType: number;
    genTemplate: number;
    varName: string;
    options: GenOptions;
    dbName: string;
    tableName: string;
    tableComment: string;
    moduleName: string;
    businessName: string;
    schemaName: string;
    masterColumns: MasterColumn[];
    genStatus: number;
    createdAt: string;
  }

  // Options 结构
  export interface GenOptions {
    tree: { pidColumn: string; titleColumn: string };
    autoOps: string[];
    menu: { icon: string; name: string; pid: string };
    presetStep: { formGridCols: number };
    // 设计区只保存列顺序，控件设置与普通配置页共用 masterColumns。
    visualFields?: string[];
  }

  export type FormRole = 'amount' | 'email' | 'idCard' | 'ip' | 'none' | 'num' | 'phone';

  export type ControlProps = Record<string, boolean | number | string>;

  // 字段配置
  export interface MasterColumn {
    id: number;
    name: string;
    dc: string;
    dataType: string;
    sqlType: string;
    length: number;
    isAllowNull: string;
    defaultValue: null | number | string;
    hasDefault?: boolean;
    index: string;
    isPrimary: boolean;
    extra: string;
    goName: string;
    goType: string;
    tsName: string;
    tsType: string;
    isEdit: boolean;
    required: boolean;
    unique: boolean;
    formMode: string;
    formRole: FormRole;
    formGridSpan: number;
    dictType: string;
    props: ControlProps;
    // 引用控件必须指定父表。普通 bigint 候选列用 '-' 明确排除引用。
    refTable: string;
    isList: boolean;
    isExport: boolean;
    isSort: boolean;
    isQuery: boolean;
    queryWhere: string;
    align: string;
    width: number;
  }

  // 编辑参数
  export interface EditParams {
    id?: string;
    genType: number;
    genTemplate?: number;
    dbName?: string;
    tableName: string;
    tableComment?: string;
    moduleName: string;
    businessName: string;
    schemaName?: string;
    options: string;
    masterColumns?: string;
    remark?: string;
  }

  // 选项数据
  export interface SelectOption {
    value: number | string;
    label: string;
  }

  export interface SelectsData {
    genTypes: SelectOption[];
    formModes: SelectOption[];
    formRoles: SelectOption[];
    queryWheres: SelectOption[];
    tableAligns: SelectOption[];
    dictTypes: SelectOption[];
    // 「引用的表」能选的表：支持回收站的租户业务表；本表和「不是引用」由页面加上。
    refTables: (SelectOption & { isTree: boolean })[];
  }

  // 预览文件
  export interface PreviewFile {
    name: string;
    path: string;
    content: string;
  }

  // 列表查询参数
  export interface ListParams extends ListOrder {
    page?: number;
    pageSize?: number;
    genType?: number;
    varName?: string;
    genStatus?: number;
  }

  export interface CreateTableColumn {
    name: string;
    sqlType: string;
    comment?: string;
    isMultiValue?: boolean;
    // 只标识业务主键 id，数据库主键还包含 tenant_id。
    isPrimary: boolean;
    nullable?: boolean;
    defaultValue?: string;
  }

  export interface CreateTableParams {
    tableName: string;
    tableComment?: string;
    columns: CreateTableColumn[];
  }

  export interface CreateTableResult {
    tableName: string;
  }
}

/** 获取未导入的数据库表 */
export async function getGenTableListApi(tableName?: string) {
  return requestClient.get<GenApi.TableItem[]>('/admin/platform/gen/table/list', {
    params: { tableName },
  });
}

/** 获取表列信息 */
export async function getGenColumnListApi(tableName: string, schema = 'shared') {
  return requestClient.get<GenApi.ColumnItem[]>('/admin/platform/gen/column/list', {
    params: { tableName, schema },
  });
}

/** 可视化建表 */
export async function createGenTableApi(data: GenApi.CreateTableParams) {
  return requestClient.post<GenApi.CreateTableResult>('/admin/platform/gen/create-table', data);
}

/** 获取配置列表 */
export async function getGenCodesListApi(params: GenApi.ListParams) {
  return requestClient.get<{ items: GenApi.CodesItem[]; total: number }>(
    '/admin/platform/gen/list',
    {
      params,
    },
  );
}

/** 获取配置详情 */
export async function getGenDetailApi(id: string) {
  return requestClient.get<GenApi.CodesDetail>('/admin/platform/gen/detail', {
    params: { id },
  });
}

/** 新增配置 */
export async function createGenCodesApi(data: CreatePayload<GenApi.EditParams>) {
  return requestClient.post<{ id: string }>('/admin/platform/gen/create', data);
}

/** 修改配置 */
export async function updateGenCodesApi(data: UpdatePayload<GenApi.EditParams>) {
  return requestClient.post<{ id: string }>('/admin/platform/gen/update', data);
}

/** 删除配置 */
export async function deleteGenCodesApi(ids: string[]) {
  return requestClient.post('/admin/platform/gen/delete', { ids });
}

/** 同步字段 */
export async function syncGenColumnsApi(id: string, reset = false) {
  return requestClient.post('/admin/platform/gen/sync-columns', { id, reset });
}

/** 预览代码 */
export async function previewGenCodeApi(id: string) {
  return requestClient.get<{ files: GenApi.PreviewFile[] }>('/admin/platform/gen/preview', {
    params: { id },
  });
}

/** 执行生成 */
export async function executeGenCodeApi(id: string) {
  return requestClient.post<{ files: string[] }>('/admin/platform/gen/execute', { id });
}

/** 获取选项数据 */
export async function getGenSelectsApi() {
  return requestClient.get<GenApi.SelectsData>('/admin/platform/gen/selects');
}
