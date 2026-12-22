// vogo:generated

package model
{{if or .HasGJSON .HasGTime}}
import ({{if .HasGJSON}}
	"github.com/gogf/gf/v2/encoding/gjson"{{end}}{{if .HasGTime}}
	"github.com/gogf/gf/v2/os/gtime"{{end}}
)
{{end}}
type {{.EntityName}}ListInput struct {
	Page int
	PageSize int{{if .IsTree}}
	Pid int64
	NodeId int64
	ExcludeId int64{{end}}{{range .QueryFields}}{{if .Range}}
	{{.FromGoName}} {{.BoundGoType}}
	{{.ToGoName}} {{.BoundGoType}}{{else}}
	{{.GoName}} {{.GoType}}{{end}}{{end}}
	SortBy string
 SortDirection string
 Filters     string
	CreatedFrom string
	CreatedTo   string
}

type {{.EntityName}}ListOutput struct {
	Items []{{.EntityName}}Item
	Total int
}

// {{.EntityName}}Item 是列表项：总带 id 和审计信息，其余字段按列表显示配置。
type {{.EntityName}}Item struct {
	AuditInfo
	Id int64 `json:"id"`{{if .IsTree}}
	HasChildren bool `json:"has_children"`
	TreeParentName string `json:"tree_parent_name"`
	TreePath string `json:"tree_path"`{{end}}{{range .ItemColumns}}
	{{.GoName}} {{.ValueType}} `json:"{{.Name}}"`{{if .IsAttachment}}
    {{.GoName}}Url string `json:"{{.TsName}}Url"`
    {{.GoName}}Name string `json:"{{.TsName}}Name"`{{end}}{{end}}
}

type {{.EntityName}}CreateInput struct {
{{range .EditColumns}}
	{{.GoName}} {{if eq .Name "sort"}}*int{{else}}{{.ValueType}}{{end}}{{end}}
}

type {{.EntityName}}UpdateInput struct {
 Id int64
 {{.EntityName}}CreateInput
}

// {{.EntityName}}DetailOutput 是编辑表单的完整数据：主键和全部可编辑字段。
type {{.EntityName}}DetailOutput struct {
	Id int64 `json:"id"`{{range .EditColumns}}
	{{.GoName}} {{.ValueType}} `json:"{{.Name}}"`{{if .IsAttachment}}
    {{.GoName}}{{.DetailURLSuffix}} {{if .IsArray}}[]{{end}}string `json:"{{.TsName}}{{.DetailURLSuffix}}"`{{end}}{{end}}
}
