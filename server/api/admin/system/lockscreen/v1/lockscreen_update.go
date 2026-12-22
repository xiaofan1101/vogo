package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// UpdateReq 保存个人锁屏设置；字段为空表示该项恢复沿用租户设置
type UpdateReq struct {
	g.Meta          `path:"/preferences" method:"post" tags:"锁屏" summary:"修改个人锁屏设置"`
	Settings        *Settings `json:"settings" dc:"个人锁屏背景；管理员没有允许个人设置背景时必须为空"`
	AutoLockMinutes *int      `json:"autoLockMinutes" dc:"个人无操作自动锁屏的分钟数"`
}

// UpdateRes 保存个人锁屏设置响应
type UpdateRes struct{}
