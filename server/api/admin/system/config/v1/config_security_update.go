package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// SecurityUpdateReq 在一个事务里保存整页配置，任一项无效时全部不写入
type SecurityUpdateReq struct {
	g.Meta  `path:"/security/settings" method:"post" tags:"安全中心" summary:"修改安全配置" transaction:"service"`
	Section string `json:"section" v:"required|in:login-policy,ip-allowlist,ip-blocklist,network#access.forbidden|access.forbidden" dc:"登录策略、后台白名单、全局黑名单或平台网络设置"`
	// Values 是要保存的配置值；Reset 是要恢复继承或默认值的配置。
	Values map[string]string `json:"values" v:"max-length:100#config.save_too_many"`
	Reset  []string          `json:"reset" v:"max-length:100|foreach|max-length:128#config.reset_too_many||config.reset_key_too_long"`
}

// SecurityUpdateRes 保存安全配置响应
type SecurityUpdateRes struct{}
