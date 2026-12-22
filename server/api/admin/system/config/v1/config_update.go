package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// UpdateReq 在一个事务里保存整页配置，任一项无效时全部不写入
type UpdateReq struct {
	g.Meta `path:"/settings" method:"post" tags:"系统配置管理" summary:"修改系统配置" transaction:"service"`
	// Values 是要保存的配置值；Reset 是要恢复继承或默认值的配置。
	Values map[string]string `json:"values" v:"max-length:100#config.save_too_many"`
	Reset  []string          `json:"reset" v:"max-length:100|foreach|max-length:128#config.reset_too_many||config.reset_key_too_long"`
}

// UpdateRes 保存系统配置响应
type UpdateRes struct{}
