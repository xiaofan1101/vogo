package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

type ManageSecurityReq struct {
	g.Meta       `path:"/security" method:"post" tags:"用户管理" summary:"管理用户账号安全" transaction:"service"`
	Ids          []int64     `json:"ids" v:"required|max-length:100#user.ids_required|common.batch_limit"`
	Action       string      `json:"action" v:"required|max-length:32#user.security_unavailable|user.security_unavailable"`
	Device       string      `json:"device" v:"max-length:64#user.security_unavailable"`
	From         *gtime.Time `json:"from"`
	Until        *gtime.Time `json:"until"`
	OperatorCode string      `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
}

type ManageSecurityRes struct{}
