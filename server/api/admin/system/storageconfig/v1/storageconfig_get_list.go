package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 存储配置列表
type GetListReq struct {
	g.Meta `path:"/list" method:"get" tags:"存储配置" summary:"获取存储配置列表"`
}

// GetListRes 存储配置列表响应
type GetListRes struct {
	Items []Item `json:"items"`
}
