// vogo:generated
import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace {{.EntityName}}Api {
  export interface ListParams {
    sortBy?: string;
    sortDirection?: 'asc' | 'desc';
    createdFrom?: string;
    createdTo?: string;
    filters?: string;
    page?: number;
    pageSize?: number;{{if .IsTree}}
    pid?: string;
    nodeId?: string;
    excludeId?: string;{{end}}{{range .QueryFields}}{{if .Range}}
    {{.FromParam}}?: {{.TsType}};
    {{.ToParam}}?: {{.TsType}};{{else}}
    {{.Param}}?: {{.TsType}};{{end}}{{end}}
  }

  export interface Item extends AuditInfo {
    id: string;{{if .IsTree}}
    hasChildren: boolean;
    treePath?: string;
    treeParentName?: string;{{end}}{{range .ItemColumns}}
    {{.TsName}}?: {{.WebType}};{{if .IsAttachment}}
    {{.TsName}}Name?: string;
    {{.TsName}}Url?: string;{{end}}{{end}}
  }

  export interface EditParams {
    id?: string;{{range .EditColumns}}
    {{.TsName}}?: {{.WebType}};{{end}}
  }

{{if .HasEditAttachment}}  export interface Detail extends EditParams { {{- range .EditColumns}}{{if .IsAttachment}}
    {{.TsName}}{{.DetailURLSuffix}}?: string{{if .IsArray}}[]{{end}};{{end}}{{end}}
  }

{{end}}  export interface ListResult {
    items: Item[];
    total: number;
  }
}

export async function get{{.EntityName}}ListApi(params: {{.EntityName}}Api.ListParams) {
  return requestClient.get<{{.EntityName}}Api.ListResult>('/admin/{{.ModulePath}}/{{.ShortTable}}/list', { params });
}

/** 按 id 取编辑表单的完整数据（全部可编辑字段），列表行只有进列表的字段。 */
export async function get{{.EntityName}}DetailApi(id: string) {
  return requestClient.get<{{.EntityName}}Api.{{if .HasEditAttachment}}Detail{{else}}EditParams{{end}}>('/admin/{{.ModulePath}}/{{.ShortTable}}/detail', { params: { id } });
}

export async function create{{.EntityName}}Api(data: Omit<{{.EntityName}}Api.EditParams, 'id'> & { id?: never }) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/create', data);
}

export async function update{{.EntityName}}Api(data: Omit<{{.EntityName}}Api.EditParams, 'id'> & { id: string }) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/update', data);
}

export async function delete{{.EntityName}}Api(ids: string[]) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/delete', { ids });
}
{{if .HasStatus}}
export async function set{{.EntityName}}StatusApi(ids: string[], status: {{.Status.TsType}}) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/status', { ids, status });
}
{{end -}}
