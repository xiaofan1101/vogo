package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthCompleteReq struct {
	g.Meta `path:"/member/oauth/complete" method:"post" tags:"会员认证" summary:"完成本浏览器的会员授权"`
	AuthCompleteBody
}

type AuthCompleteRes struct {
	Status      string `json:"status"`
	AccessToken string `json:"accessToken,omitempty"`
	TenantID    string `json:"tenantId,omitempty"`
	MemberID    int64  `json:"memberId,string,omitempty"`
	Username    string `json:"username,omitempty"`
	Nickname    string `json:"nickname,omitempty"`
	Grant       string `json:"grant,omitempty"`
	FlowID      int64  `json:"flowId,string,omitempty"`
	Restored    bool   `json:"restored,omitempty" dc:"这次登录恢复了本人注销的账号"`
	MfaTicket   string `json:"mfaTicket,omitempty" dc:"status 为 mfa_required 时返回：会员开启了二次验证，凭它和动态码调用 /member/mfa/verify 完成登录"`
}
