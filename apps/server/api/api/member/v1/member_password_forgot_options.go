package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// PasswordForgotOptionsReq 查询会员可用的找回密码方式，只反映短信、邮件通道是否配置好。
type PasswordForgotOptionsReq struct {
	g.Meta   `path:"/member/password/forgot/options" method:"get" tags:"会员认证" summary:"会员找回密码可用方式"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
}

type PasswordForgotOptionsRes struct {
	Sms   bool `json:"sms"`
	Email bool `json:"email"`
}
