package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// HistoryRemoveReq 删除历史主密钥；password、code 是当前账号的密码和两步验证码。
type HistoryRemoveReq struct {
	g.Meta   `path:"/encryption/history-remove" method:"post" tags:"Server中心" summary:"删除历史主密钥" transaction:"service"`
	Ref      string `json:"ref" v:"required|max-length:1024#encryption.history_not_found|encryption.history_not_found"`
	Password string `json:"password" v:"required|max-length:128#user.current_password_required|auth.password_input_too_long"`
	Code     string `json:"code" v:"max-length:16#auth.mfa_code_format_invalid"`
}

// HistoryRemoveRes 删除历史主密钥响应
type HistoryRemoveRes struct{}
