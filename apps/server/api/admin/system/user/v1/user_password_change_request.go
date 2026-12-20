package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// PasswordChangeRequestReq 手动要求或取消下次登录改密，不重置密码。
type PasswordChangeRequestReq struct {
	g.Meta `path:"/password-change-request" method:"post" tags:"用户管理" summary:"设置或取消下次登录强制改密"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#user.ids_required|common.batch_limit"`
	Action string  `json:"action" v:"required|in:require,cancel#user.password_change_action_required|user.password_change_action_invalid" dc:"require 要求下次登录修改密码，cancel 只取消手动要求"`
}

type PasswordChangeRequestRes struct{}
