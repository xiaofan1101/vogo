package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ResetMfaReq 重置会员二次验证：会员丢了验证器又没有恢复码时使用，清空后会员的全部会话失效。
type ResetMfaReq struct {
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	g.Meta       `path:"/reset-mfa" method:"post" tags:"会员管理" summary:"重置会员二次验证" transaction:"service"`
	Id           int64 `json:"id" v:"required#member.id_required"`
}

type ResetMfaRes struct{}
