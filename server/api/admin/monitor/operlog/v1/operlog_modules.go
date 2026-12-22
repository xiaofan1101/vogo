package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ModulesReq 操作日志模块列表请求：供列表页按模块筛选。
type ModulesReq struct {
	g.Meta `path:"/modules" method:"get" tags:"操作日志管理" summary:"获取操作日志模块列表"`
}

// ModulesRes 操作日志模块列表响应，按后台菜单顺序排列。
type ModulesRes struct {
	Items []ModuleItem `json:"items"`
}
