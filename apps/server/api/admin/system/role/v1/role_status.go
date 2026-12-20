package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 角色状态修改请求
type StatusReq struct {
	g.Meta       `path:"/status" method:"post" tags:"角色管理" summary:"修改角色状态"`
	OperatorCode string  `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Ids          []int64 `json:"ids" v:"required|max-length:100#role.role_required|common.batch_limit"`
	Status       int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// StatusRes 角色状态修改响应
type StatusRes struct{}
