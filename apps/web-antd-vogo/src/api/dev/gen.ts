import { requestClient } from "#/api/request";

export namespace GenApi {
  // 数据库表
  export interface TableItem {
    tableName: string;
    tableComment: string;
  }

  export interface SchemaItem {
    schemaName: string;
  }

  // 列信息
  export interface ColumnItem {
    name: string;
    type: string;
    sqlType: string;
    length: number;
    goType: string;
    tsType: string;
    comment: string;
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
    tree?: { styleType?: number; titleColumn?: string };
    headOps?: string[];
    columnOps?: string[];
    autoOps?: string[];
    menu?: { icon?: string; name?: string; pid?: string; sort?: number };
    presetStep?: { formGridCols?: number };
  }

  // 字段配置
  export interface MasterColumn {
    id: number;
    name: string;
    dc: string;
    dataType: string;
    sqlType: string;
    length: number;
    isAllowNull: string;
    defaultValue: any;
    index: string;
    extra: string;
    goName: string;
    goType: string;
    tsName: string;
    tsType: string;
    isEdit: boolean;
    required: boolean;
    unique: boolean;
    formMode: string;
    formRole: string;
    formGridSpan: number;
    dictType: any;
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
    varName: string;
    dbName?: string;
    tableName: string;
    tableComment?: string;
    moduleName: string;
    businessName: string;
    schemaName?: string;
    options?: string;
    masterColumns?: string;
    remark?: string;
  }

  // 选项数据
  export interface SelectOption {
    value: any;
    label: string;
  }

  export interface SelectsData {
    genTypes: SelectOption[];
    formModes: SelectOption[];
    formRoles: SelectOption[];
    queryWheres: SelectOption[];
    tableAligns: SelectOption[];
    dictTypes: SelectOption[];
  }

  // 预览文件
  export interface PreviewFile {
    name: string;
    path: string;
    content: string;
  }

  // 列表查询参数
  export interface ListParams {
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
    isPrimary?: boolean;
    nullable?: boolean;
    defaultValue?: string;
  }

  export interface CreateTableParams {
    schemaName?: string;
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
  return requestClient.get<GenApi.TableItem[]>("/admin/platform/gen/table/list", {
    params: { tableName },
  });
}

/** 获取数据库 Schema 列表 */
export async function getGenSchemaListApi() {
  return requestClient.get<GenApi.SchemaItem[]>("/admin/platform/gen/schema/list");
}

/** 获取表列信息 */
export async function getGenColumnListApi(tableName: string, schema = "shared") {
  return requestClient.get<GenApi.ColumnItem[]>("/admin/platform/gen/column/list", {
    params: { tableName, schema },
  });
}

/** 可视化建表 */
export async function createGenTableApi(data: GenApi.CreateTableParams) {
  return requestClient.post<GenApi.CreateTableResult>("/admin/platform/gen/create-table", data);
}

/** 获取配置列表 */
export async function getGenCodesListApi(params: GenApi.ListParams) {
  return requestClient.get<{ items: GenApi.CodesItem[]; total: number }>(
    "/admin/platform/gen/list",
    {
      params,
    },
  );
}

/** 获取配置详情 */
export async function getGenDetailApi(id: string) {
  return requestClient.get<GenApi.CodesDetail>("/admin/platform/gen/detail", {
    params: { id },
  });
}

/** 保存配置 */
export async function editGenCodesApi(data: GenApi.EditParams) {
  return requestClient.post<{ id: string }>("/admin/platform/gen/edit", data);
}

/** 删除配置 */
export async function deleteGenCodesApi(ids: string[]) {
  return requestClient.post("/admin/platform/gen/delete", { ids });
}

/** 同步字段 */
export async function syncGenColumnsApi(id: string, reset = false) {
  return requestClient.post("/admin/platform/gen/sync-columns", { id, reset });
}

/** 预览代码 */
export async function previewGenCodeApi(id: string) {
  return requestClient.get<{ files: GenApi.PreviewFile[] }>("/admin/platform/gen/preview", {
    params: { id },
  });
}

/** 执行生成 */
export async function executeGenCodeApi(id: string) {
  return requestClient.post<{ files: string[] }>("/admin/platform/gen/execute", { id });
}

/** 获取选项数据 */
export async function getGenSelectsApi() {
  return requestClient.get<GenApi.SelectsData>("/admin/platform/gen/selects");
}
