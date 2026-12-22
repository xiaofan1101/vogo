package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type NotificationPreferencesUpdateReq struct {
	g.Meta          `path:"/notification-preferences" method:"post" tags:"用户" summary:"更新通知偏好"`
	OperatorCode    string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码，管理员关闭账户安全提醒时必填"`
	AccountSecurity bool   `json:"accountSecurity"`
	SystemMessage   bool   `json:"systemMessage"`
	TodoTask        bool   `json:"todoTask"`
}

type NotificationPreferencesUpdateRes struct{}
