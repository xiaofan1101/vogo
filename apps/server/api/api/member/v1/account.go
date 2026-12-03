package v1

import "github.com/gogf/gf/v2/frame/g"

// EmailCodeReq 更换邮箱第一步：先用 change_email 再验证拿到许可，再向新邮箱发送验证码。发送只核对许可，不消费。
type EmailCodeReq struct {
	g.Meta `path:"/member/email/code" method:"post" tags:"会员认证" summary:"向新邮箱发送验证码"`
	Grant  string `json:"grant" v:"required|length:43,43" dc:"更换邮箱（change_email）的再验证许可"`
	Email  string `json:"email" v:"required|email|max-length:160#请输入邮箱|邮箱格式不正确|邮箱不能超过160个字符"`
}
type EmailCodeRes struct {
	RetryAfter int `json:"retryAfter" dc:"多少秒后可以重新获取"`
	ExpiresIn  int `json:"expiresIn" dc:"验证码多少秒内有效"`
}

// EmailChangeReq 更换邮箱第二步：验证码正确时保存新邮箱并记为已验证，同时消费许可。
type EmailChangeReq struct {
	g.Meta `path:"/member/email/change" method:"post" tags:"会员认证" summary:"验证新邮箱并更换"`
	Grant  string `json:"grant" v:"required|length:43,43" dc:"更换邮箱（change_email）的再验证许可"`
	Email  string `json:"email" v:"required|email|max-length:160#请输入邮箱|邮箱格式不正确|邮箱不能超过160个字符"`
	Code   string `json:"code" v:"required|length:6,6#请输入验证码|验证码为6位数字"`
}

// EmailUnbindReq 解除邮箱：清空邮箱和验证状态，消费许可。
type EmailUnbindReq struct {
	g.Meta `path:"/member/email/unbind" method:"post" tags:"会员认证" summary:"解除邮箱"`
	Grant  string `json:"grant" v:"required|length:43,43" dc:"解除邮箱（unbind_email）的再验证许可"`
}

// AccountDeleteReq 会员自助注销，立即生效、不可恢复。余额未结清时拒绝。
type AccountDeleteReq struct {
	g.Meta   `path:"/member/account/delete" method:"post" tags:"会员认证" summary:"注销会员账号"`
	Grant    string `json:"grant" v:"required|length:43,43" dc:"注销账号（delete_account）的再验证许可"`
	Username string `json:"username" v:"required|max-length:100#请输入当前账号确认注销|账号不能超过100个字符" dc:"会员输入的本人账号，与当前账号一致才注销"`
}
