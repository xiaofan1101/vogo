// vogo:generated
import { requestClient } from '#/api/request';

export namespace {{.EntityName}}Api {
  export interface ListParams {
    page?: number;
    pageSize?: number;{{range .QueryColumns}}
    {{.TsName}}?: {{if eq .GoType "int64"}}string{{else}}{{.TsType}}{{end}};{{end}}
  }

  export interface Item { {{range .ListColumns}}
    {{.TsName}}?: {{if eq .GoType "int64"}}string{{else}}{{.TsType}}{{end}};{{end}}
  }

  export interface EditParams {
    id?: string;{{range .EditColumns}}
    {{.TsName}}?: {{if eq .GoType "int64"}}string{{else}}{{.TsType}}{{end}};{{end}}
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

export async function delete{{.EntityName}}Api(ids: string[]) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/delete', { ids });
}
{{if .HasStatus}}
export async function set{{.EntityName}}StatusApi(id: string, status: number) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/status', { id, status });
}
{{end}}
