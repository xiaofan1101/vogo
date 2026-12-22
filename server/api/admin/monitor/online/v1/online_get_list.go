package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 在线用户列表请求
type GetListReq struct {
	g.Meta `path:"/list" method:"get" tags:"在线用户" summary:"获取在线用户列表" transaction:"service"`
}

// GetListRes 在线用户列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
