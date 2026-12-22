package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// PasswordResetOptionsReq 查询租户可用的找回密码方式。只反映邮件、短信通道是否配置好，不涉及任何账号。
type PasswordResetOptionsReq struct {
	g.Meta   `path:"/forgot-password/options" method:"get" tags:"认证" summary:"找回密码可用方式"`
	TenantId string `json:"tenantId" d:"default" v:"max-length:32#auth.tenant_id_too_long"`
}

// PasswordResetOptionsRes 找回密码可用方式。
type PasswordResetOptionsRes struct {
	Email bool `json:"email"`
	Sms   bool `json:"sms"`
}
