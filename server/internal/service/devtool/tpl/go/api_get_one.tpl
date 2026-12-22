// vogo:generated

package v1

import (
"github.com/gogf/gf/v2/frame/g"
{{if .EditJSON}}"github.com/gogf/gf/v2/encoding/gjson"{{end}}
)

type GetOneReq struct {
	g.Meta `path:"/detail" method:"get" tags:"{{.Comment}}" summary:"获取{{.Comment}}详情（编辑表单的完整数据）"`
	Id int64 `json:"id" v:"required#{{.Keys.IdRequired}}"`
}

type GetOneRes struct {
	Id int64 `json:"id,string"`{{range .EditColumns}}
	{{.GoName}} {{.ResponseType}} `json:"{{.TsName}}{{if eq .GoType "int64"}},string{{end}}"`{{if .IsAttachment}}
    {{.GoName}}{{.DetailURLSuffix}} {{if .IsArray}}[]{{end}}string `json:"{{.TsName}}{{.DetailURLSuffix}}"`{{end}}{{end}}
}
