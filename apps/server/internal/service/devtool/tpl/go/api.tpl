// vogo:generated

package {{.ModulePath}}

import (
	"github.com/gogf/gf/v2/frame/g"{{if .HasGJSON}}
	"github.com/gogf/gf/v2/encoding/gjson"{{end}}{{if .EditTime}}
	"github.com/gogf/gf/v2/os/gtime"{{end}}

	commonApi "vogo/api/admin/common"
)

type {{.EntityName}}ListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"{{.Comment}}" summary:"获取{{.Comment}}列表"`
	Page     int `json:"page" d:"1" v:"min:1#{{.Keys.PageInvalid}}"`
	PageSize int `json:"pageSize" d:"10" v:"min:1|max:100#{{.Keys.PageSizeTooSmall}}|{{.Keys.PageSizeTooLarge}}"`{{if .IsTree}}
	Pid int64 `json:"pid" dc:"父级，默认加载根节点"`
	NodeId int64 `json:"nodeId" dc:"按节点编号回显"`
	ExcludeId int64 `json:"excludeId" dc:"选择父级时排除当前节点及其后代"`{{end}}{{range .QueryFields}}{{if .Range}}
	{{.FromGoName}} {{.BoundGoType}} `json:"{{.FromParam}}"{{.BoundTag}}`
	{{.ToGoName}} {{.BoundGoType}} `json:"{{.ToParam}}"{{.BoundTag}}`{{else}}
	{{.GoName}} {{.GoType}} `json:"{{.Param}}"{{.Tag}}`{{end}}{{end}}
	SortBy string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
 SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
 Filters     string `json:"filters" v:"max-length:8192#{{.Keys.FiltersTooLong}}" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40#{{.Keys.CreatedFromInvalid}}"`
	CreatedTo   string `json:"createdTo" v:"max-length:40#{{.Keys.CreatedToInvalid}}"`
}

type {{.EntityName}}ListRes struct {
	Items []{{.EntityName}}Item `json:"items"`
	Total int `json:"total"`
}

// {{.EntityName}}Item 是列表项：总带 id（编辑、删除、状态开关按它调接口）和审计信息（创建人、修改人、时间），
// 其余字段按列表显示配置。
type {{.EntityName}}Item struct {
	commonApi.AuditInfo
	Id int64 `json:"id,string"`{{if .IsTree}}
	HasChildren bool `json:"hasChildren"`
	TreeParentName string `json:"treeParentName"`
	TreePath string `json:"treePath,omitempty"`{{end}}{{range .ItemColumns}}
	{{.GoName}} {{.ResponseType}} `json:"{{.TsName}}{{if eq .GoType "int64"}},string{{end}}"`{{if .IsAttachment}}
    {{.GoName}}Url string `json:"{{.TsName}}Url"`
    {{.GoName}}Name string `json:"{{.TsName}}Name"`{{end}}{{end}}
}

type {{.EntityName}}EditReq struct {
	g.Meta `path:"/edit" method:"post" tags:"{{.Comment}}" summary:"创建或更新{{.Comment}}"`
	Id int64 `json:"id"`{{range .EditColumns}}
	{{.GoName}} {{if eq .Name "sort"}}*int{{else}}{{.ValueType}}{{end}} `json:"{{.TsName}}"{{editBoundTag $ .}}`{{end}}
}

type {{.EntityName}}EditRes struct{}

type {{.EntityName}}DetailReq struct {
	g.Meta `path:"/detail" method:"get" tags:"{{.Comment}}" summary:"获取{{.Comment}}详情（编辑表单的完整数据）"`
	Id int64 `json:"id" v:"required#{{.Keys.IdRequired}}"`
}

type {{.EntityName}}DetailRes struct {
	Id int64 `json:"id,string"`{{range .EditColumns}}
	{{.GoName}} {{.ResponseType}} `json:"{{.TsName}}{{if eq .GoType "int64"}},string{{end}}"`{{if .IsAttachment}}
    {{.GoName}}{{.DetailURLSuffix}} {{if .IsArray}}[]{{end}}string `json:"{{.TsName}}{{.DetailURLSuffix}}"`{{end}}{{end}}
}

type {{.EntityName}}DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"{{.Comment}}" summary:"删除{{.Comment}}"`
	Ids []int64 `json:"ids" v:"required|max-length:100#{{.Keys.DeleteIdsRequired}}|{{.Keys.BatchLimit}}"`
}

type {{.EntityName}}DeleteRes struct{}
{{if .HasStatus}}
type {{.EntityName}}StatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"{{.Comment}}" summary:"修改{{.Comment}}状态"`
	Ids []int64 `json:"ids" v:"required|max-length:100#{{.Keys.StatusIdsRequired}}|{{.Keys.BatchLimit}}"`
	Status {{.Status.GoType}} `json:"status" v:"{{.Status.Rule}}"`
}

type {{.EntityName}}StatusRes struct{}
{{end}}
