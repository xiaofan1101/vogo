package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 部门列表请求
type GetListReq struct {
	g.Meta `path:"/list" method:"get" tags:"部门管理" summary:"获取部门树"`
}

// GetListRes 部门列表响应（树结构）
type GetListRes []Item
