import { requestClient } from '#/api/request';

export namespace {{.EntityName}}Api {
  export interface ListParams {
    page?: number;
    pageSize?: number;
    status?: number;
  }

  export interface Item { {{range .Columns}}
    {{toCamel .Name}}?: {{.TsType}};{{end}}
  }

  export interface EditParams {
    id?: number;{{range .BizColumns}}
    {{toCamel .Name}}?: {{.TsType}};{{end}}
    status?: number;
    remark?: string;
  }

  export interface ListResult {
    items: Item[];
    total: number;
  }
}

export async function get{{.EntityName}}ListApi(params: {{.EntityName}}Api.ListParams) {
  return requestClient.get<{{.EntityName}}Api.ListResult>('/admin/{{.ModulePath}}/{{.ShortTable}}/list', { params });
}

export async function edit{{.EntityName}}Api(data: {{.EntityName}}Api.EditParams) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/edit', data);
}

export async function delete{{.EntityName}}Api(ids: number[]) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/delete', { ids });
}

export async function set{{.EntityName}}StatusApi(id: number, status: number) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/status', { id, status });
}
