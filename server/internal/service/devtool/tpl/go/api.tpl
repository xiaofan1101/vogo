// vogo:generated

package v1

import (
{{if .HasGJSON}}"github.com/gogf/gf/v2/encoding/gjson"{{end}}{{if .EditTime}}
"github.com/gogf/gf/v2/os/gtime"{{end}}

commonApi "vogo/api/admin/common"
)

// Item 是列表项：总带 id（编辑、删除、状态开关按它调接口）和审计信息（创建人、修改人、时间），
// 其余字段按列表显示配置。
type Item struct {
	commonApi.AuditInfo
	Id int64 `json:"id,string"`{{if .IsTree}}
	HasChildren bool `json:"hasChildren"`
	TreeParentName string `json:"treeParentName"`
	TreePath string `json:"treePath,omitempty"`{{end}}{{range .ItemColumns}}
	{{.GoName}} {{.ResponseType}} `json:"{{.TsName}}{{if eq .GoType "int64"}},string{{end}}"`{{if .IsAttachment}}
    {{.GoName}}Url string `json:"{{.TsName}}Url"`
    {{.GoName}}Name string `json:"{{.TsName}}Name"`{{end}}{{end}}
}

type Fields struct {
{{range .EditColumns}}
	{{.GoName}} {{if eq .Name "sort"}}*int{{else}}{{.ValueType}}{{end}} `json:"{{.TsName}}"{{editBoundTag $ .}}`{{end}}
}
