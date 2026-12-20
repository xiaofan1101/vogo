// vogo:generated

package v1

import (
"github.com/gogf/gf/v2/frame/g"

)

type GetListReq struct {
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

type GetListRes struct {
	Items []Item `json:"items"`
	Total int `json:"total"`
}
