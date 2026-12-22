package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 创建中和创建失败的租户列表请求：不分页，按提交时间排。
type GetListReq struct {
	g.Meta `path:"/provision/list" method:"get" tags:"租户管理" summary:"获取创建中和创建失败的租户"`
}

// GetListRes 创建中和创建失败的租户列表响应
type GetListRes struct {
	Items []Item `json:"items"`
}
