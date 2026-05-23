package {{.ModulePath}}

import "github.com/gogf/gf/v2/frame/g"

// {{.EntityName}}ListReq {{.Comment}}列表请求
type {{.EntityName}}ListReq struct {
	g.Meta   `path:"/admin/{{.ModulePath}}/{{.ShortTable}}/list" method:"get" tags:"{{.Comment}}" summary:"{{.Comment}}列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`{{range .QueryColumns}}
	{{.GoName}} {{.GoType}} `json:"{{.TsName}}"` // {{.Dc}}{{end}}
}

// {{.EntityName}}ListRes {{.Comment}}列表响应
type {{.EntityName}}ListRes struct {
	Items []{{.EntityName}}Item `json:"items"`
	Total int                   `json:"total"`
}

// {{.EntityName}}Item {{.Comment}}列表项
type {{.EntityName}}Item struct { {{range .ListColumns}}
	{{.GoName}} {{.GoType}} `json:"{{.TsName}}"` // {{.Dc}}{{end}}
}

// {{.EntityName}}EditReq {{.Comment}}新增/编辑请求
type {{.EntityName}}EditReq struct {
	g.Meta `path:"/admin/{{.ModulePath}}/{{.ShortTable}}/edit" method:"post" tags:"{{.Comment}}" summary:"{{.Comment}}新增/编辑"`
	Id     int64 `json:"id"`{{range .EditColumns}}
	{{.GoName}} {{.GoType}} `json:"{{.TsName}}"{{if .Required}} v:"required#{{.Dc}}不能为空"{{end}}` // {{.Dc}}{{end}}
}

// {{.EntityName}}EditRes {{.Comment}}新增/编辑响应
type {{.EntityName}}EditRes struct{}

// {{.EntityName}}DeleteReq {{.Comment}}删除请求
type {{.EntityName}}DeleteReq struct {
	g.Meta `path:"/admin/{{.ModulePath}}/{{.ShortTable}}/delete" method:"post" tags:"{{.Comment}}" summary:"{{.Comment}}删除"`
	Ids    []int64 `json:"ids" v:"required"`
}

// {{.EntityName}}DeleteRes {{.Comment}}删除响应
type {{.EntityName}}DeleteRes struct{}
{{if .HasStatus}}
// {{.EntityName}}StatusReq {{.Comment}}状态变更请求
type {{.EntityName}}StatusReq struct {
	g.Meta `path:"/admin/{{.ModulePath}}/{{.ShortTable}}/status" method:"post" tags:"{{.Comment}}" summary:"{{.Comment}}状态变更"`
	Id     int64 `json:"id" v:"required"`
	Status int   `json:"status" v:"required|in:1,2"`
}

// {{.EntityName}}StatusRes {{.Comment}}状态变更响应
type {{.EntityName}}StatusRes struct{}
{{end}}
