// vogo:generated

package {{.ModulePath}}

import (
	"github.com/gogf/gf/v2/frame/g"{{if .HasGJSON}}
	"github.com/gogf/gf/v2/encoding/gjson"{{end}}{{if .HasGTime}}
	"github.com/gogf/gf/v2/os/gtime"{{end}}
)

type {{.EntityName}}ListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"{{.Comment}}" summary:"获取{{.Comment}}列表"`
	Page     int `json:"page" d:"1" v:"min:1"`
	PageSize int `json:"pageSize" d:"10" v:"min:1|max:100"`{{range .QueryColumns}}
	{{.GoName}} {{.GoType}} `json:"{{.TsName}}"{{queryBoundTag .}}`{{end}}
}

type {{.EntityName}}ListRes struct {
	Items []{{.EntityName}}Item `json:"items"`
	Total int `json:"total"`
}

type {{.EntityName}}Item struct { {{range .ListColumns}}
	{{.GoName}} {{.GoType}} `json:"{{.TsName}}{{if eq .GoType "int64"}},string{{end}}"`{{end}}
}

type {{.EntityName}}EditReq struct {
	g.Meta `path:"/edit" method:"post" tags:"{{.Comment}}" summary:"创建或更新{{.Comment}}"`
	Id int64 `json:"id"`{{range .EditColumns}}
	{{.GoName}} {{.GoType}} `json:"{{.TsName}}"{{editBoundTag .}}`{{end}}
}

type {{.EntityName}}EditRes struct{}

type {{.EntityName}}DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"{{.Comment}}" summary:"删除{{.Comment}}"`
	Ids []int64 `json:"ids" v:"required|max-length:100#请选择要删除的数据|单次最多删除100条"`
}

type {{.EntityName}}DeleteRes struct{}
{{if .HasStatus}}
type {{.EntityName}}StatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"{{.Comment}}" summary:"修改{{.Comment}}状态"`
	Id int64 `json:"id" v:"required#ID不能为空"`
	Status int `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

type {{.EntityName}}StatusRes struct{}
{{end}}
