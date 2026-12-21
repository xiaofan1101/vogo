package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaStatusReq 查询本人的二次验证状态。
type MfaStatusReq struct {
	g.Meta `path:"/member/mfa" method:"get" tags:"会员认证" summary:"本人二次验证状态" auth:"memberSession"`
}

type MfaStatusRes struct {
	Required          bool `json:"required" dc:"账号或租户要求保留二次验证"`
	Enabled           bool `json:"enabled" dc:"已开启二次验证"`
	RecoveryCodesLeft int  `json:"recoveryCodesLeft" dc:"剩余可用的恢复码个数"`
}
