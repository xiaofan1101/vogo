package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaResetReq 管理员重置其他账号的二次验证。
type MfaResetReq struct {
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	g.Meta       `path:"/mfa/reset" method:"post" tags:"用户管理" summary:"重置用户的二次验证" transaction:"service"`
	Id           int64 `json:"id" v:"required|min:1#user.id_required|user.id_required"`
}

// MfaResetRes 重置二次验证响应。
type MfaResetRes struct{}
