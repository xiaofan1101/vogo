package system

import "github.com/gogf/gf/v2/frame/g"

type FieldAccessReq struct {
	g.Meta `path:"/field-access" method:"get" tags:"登录鉴权" summary:"当前账号实际生效的字段模式和表单绑定，无业务字段值"`
}
type FieldAccessRoute struct {
	Resource string            `json:"resource"`
	Inputs   map[string]string `json:"inputs"`
	Queries  map[string]string `json:"queries"`
}
type FieldAccessRes struct {
	Modes  map[string]map[string]string `json:"modes"`
	Routes map[string]FieldAccessRoute  `json:"routes"`
}
