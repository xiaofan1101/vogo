package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// AccountDeleteReq 会员自助注销，立即生效、不可恢复。余额未结清时拒绝。
type AccountDeleteReq struct {
	g.Meta   `path:"/member/account/delete" method:"post" tags:"会员认证" summary:"注销会员账号" auth:"memberSession"`
	Grant    string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required" dc:"注销账号（delete_account）的再验证许可"`
	Username string `json:"username" v:"required|max-length:100#member.delete_account_username_required|member.account_too_long" dc:"会员输入的本人账号，与当前账号一致才注销"`
}

type AccountDeleteRes = AuthEmptyRes
