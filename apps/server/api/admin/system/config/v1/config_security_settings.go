package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// SecuritySettingsReq 读取当前租户在安全配置页可维护的配置
type SecuritySettingsReq struct {
	g.Meta  `path:"/security/settings" method:"get" tags:"安全中心" summary:"获取安全配置"`
	Section string `json:"section" v:"required|in:login-policy,ip-allowlist,ip-blocklist,network#access.forbidden|access.forbidden" dc:"登录策略、后台白名单、全局黑名单或平台网络设置"`
}

// SecuritySettingsRes 安全配置
type SecuritySettingsRes struct {
	Items    []Setting `json:"items"`
	ClientIP string    `json:"clientIp,omitempty" dc:"IP 访问控制页使用服务端识别的客户端地址"`
}
