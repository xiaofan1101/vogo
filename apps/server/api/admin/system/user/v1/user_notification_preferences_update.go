package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type NotificationPreferencesUpdateReq struct {
	g.Meta          `path:"/notification-preferences" method:"post" tags:"用户" summary:"更新通知偏好"`
	AccountSecurity bool `json:"accountSecurity"`
	SystemMessage   bool `json:"systemMessage"`
	TodoTask        bool `json:"todoTask"`
}

type NotificationPreferencesUpdateRes struct{}
