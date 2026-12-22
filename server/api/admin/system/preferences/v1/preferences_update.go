package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// UpdateReq 保存偏好设置；为空表示全部恢复默认值
type UpdateReq struct {
	g.Meta      `path:"/preferences" method:"post" tags:"用户" summary:"修改偏好设置"`
	Preferences map[string]any `json:"preferences" dc:"与默认值不同的项，JSON 不超过 16KB"`
}

type UpdateRes struct{}
