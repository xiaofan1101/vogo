package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetOneReq 当前用户的偏好设置（外观、布局、语言等）
type GetOneReq struct {
	g.Meta `path:"/preferences" method:"get" tags:"用户" summary:"获取偏好设置"`
}

// GetOneRes 偏好设置只含与默认值不同的项，内容由前端定义；为空表示全部使用默认值
type GetOneRes struct {
	Preferences map[string]any `json:"preferences"`
}
