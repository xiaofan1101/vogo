import { requestClient } from '#/api/request';

export namespace {{.EntityName}}Api {
  export interface ListParams {
    page?: number;
    pageSize?: number;{{range .QueryColumns}}
    {{.TsName}}?: {{.TsType}};{{end}}
  }

  export interface Item { {{range .ListColumns}}
    {{.TsName}}?: {{.TsType}};{{end}}
  }

  export interface EditParams {
    id?: number;{{range .EditColumns}}
    {{.TsName}}?: {{.TsType}};{{end}}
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
{{if .HasStatus}}
export async function set{{.EntityName}}StatusApi(id: number, status: number) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/status', { id, status });
}
{{end}}