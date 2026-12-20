package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// PreferencesReq 个人锁屏设置
type PreferencesReq struct {
	g.Meta `path:"/preferences" method:"get" tags:"锁屏" summary:"获取个人锁屏设置"`
}

// PreferencesRes 个人锁屏设置；user 为空表示锁屏背景沿用租户设置
type PreferencesRes struct {
	AllowUserOverride bool      `json:"allowUserOverride" dc:"是否允许个人设置锁屏背景"`
	Tenant            Settings  `json:"tenant"`
	User              *Settings `json:"user"`
	AutoLock          AutoLock  `json:"autoLock"`
}
