// vogo:generated

package {{.ModulePath}}

import (
	"github.com/gogf/gf/v2/frame/g"{{if .HasGJSON}}
	"github.com/gogf/gf/v2/encoding/gjson"{{end}}{{if .HasGTime}}
	"github.com/gogf/gf/v2/os/gtime"{{end}}

	commonApi "vogo/api/admin/common"
)

type {{.EntityName}}ListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"{{.Comment}}" summary:"获取{{.Comment}}列表"`
	Page     int `json:"page" d:"1" v:"min:1#{{.Keys.PageInvalid}}"`
	PageSize int `json:"pageSize" d:"10" v:"min:1|max:100#{{.Keys.PageSizeTooSmall}}|{{.Keys.PageSizeTooLarge}}"`{{range .QueryColumns}}
	{{.GoName}} {{.GoType}} `json:"{{.TsName}}"{{queryBoundTag $ .}}`{{end}}
}

type {{.EntityName}}ListRes struct {
	Items []{{.EntityName}}Item `json:"items"`
	Total int `json:"total"`
}

// {{.EntityName}}Item 是列表项：总带 id（编辑、删除、状态开关按它调接口）和审计信息（创建人、修改人、时间），
// 其余字段按列表显示配置。
type {{.EntityName}}Item struct {
	commonApi.AuditInfo
	Id int64 `json:"id,string"`{{range .ItemColumns}}
	{{.GoName}} {{.GoType}} `json:"{{.TsName}}{{if eq .GoType "int64"}},string{{end}}"`{{end}}
}

type {{.EntityName}}EditReq struct {
	g.Meta `path:"/edit" method:"post" tags:"{{.Comment}}" summary:"创建或更新{{.Comment}}"`
	Id int64 `json:"id"`{{range .EditColumns}}
	{{.GoName}} {{.GoType}} `json:"{{.TsName}}"{{editBoundTag $ .}}`{{end}}
}

type {{.EntityName}}EditRes struct{}

type {{.EntityName}}DetailReq struct {
	g.Meta `path:"/detail" method:"get" tags:"{{.Comment}}" summary:"获取{{.Comment}}详情（编辑表单的完整数据）"`
	Id int64 `json:"id" v:"required#{{.Keys.IdRequired}}"`
}

type {{.EntityName}}DetailRes struct {
	Id int64 `json:"id,string"`{{range .EditColumns}}
	{{.GoName}} {{.GoType}} `json:"{{.TsName}}{{if eq .GoType "int64"}},string{{end}}"`{{end}}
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
