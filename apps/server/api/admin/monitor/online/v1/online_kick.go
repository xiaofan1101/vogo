package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// KickReq 踢出在线用户请求
type KickReq struct {
	g.Meta  `path:"/kick" method:"post" tags:"在线用户" summary:"踢出在线用户" transaction:"service"`
	UserIds []int64 `json:"userIds" v:"required|max-length:100#common.batch_ids_required|common.batch_limit" dc:"按账号踢出，账号的所有会话一并下线"`
}

// KickRes 踢出在线用户响应
type KickRes struct{}
