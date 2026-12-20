package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MfaStatusReq 查看当前账号的二次验证状态。
type MfaStatusReq struct {
	g.Meta `path:"/mfa" method:"get" tags:"用户" summary:"查看当前账号的二次验证状态" transaction:"service"`
}

// MfaStatusRes 二次验证状态。
type MfaStatusRes struct {
	Enabled                bool   `json:"enabled" dc:"是否已开启"`
	Available              bool   `json:"available" dc:"二次验证服务是否可用"`
	Required               bool   `json:"required" dc:"租户或个人策略是否要求开启"`
	EnabledAt              string `json:"enabledAt" dc:"开启时间（UTC，RFC3339），未开启为空"`
	RecoveryCodesRemaining int    `json:"recoveryCodesRemaining" dc:"剩余可用的恢复码个数"`
}
