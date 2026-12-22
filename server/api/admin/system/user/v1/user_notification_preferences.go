package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type NotificationPreferencesReq struct {
	g.Meta `path:"/notification-preferences" method:"get" tags:"用户" summary:"获取通知偏好"`
}

type NotificationPreferencesRes struct {
	AccountSecurity bool `json:"accountSecurity"`
	SystemMessage   bool `json:"systemMessage"`
	TodoTask        bool `json:"todoTask"`
}
