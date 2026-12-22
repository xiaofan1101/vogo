// Package preference 读个人中心「新消息提醒」的三个开关（admin_user.notification_preferences）。
// 开关只管发给本人的站外消息：邮件、短信和机器人私信；站内信始终保留，写站内信的地方不读这里。
package preference

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

// Of 解析账号上存的开关；没有设置过的按开启处理。
func Of(stored *gjson.Json) model.NotificationPreferences {
	return model.NotificationPreferences{
		AccountSecurity: enabled(stored, "accountSecurity"),
		SystemMessage:   enabled(stored, "systemMessage"),
		TodoTask:        enabled(stored, "todoTask"),
	}
}

func enabled(stored *gjson.Json, key string) bool {
	if stored == nil {
		return true
	}
	value := stored.Get(key)
	return value == nil || value.IsNil() || value.Bool()
}

// UserTx 读一个后台账号的开关。
func UserTx(ctx context.Context, tx gdb.TX, tenant string, user int64) (model.NotificationPreferences, error) {
	var row struct {
		Preferences *gjson.Json `json:"notification_preferences"`
	}
	err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("notification_preferences").
		Where(do.AdminUser{TenantId: tenant, Id: user}).Scan(&row)
	if err != nil && !pgmodel.IsNoRows(err) {
		return model.NotificationPreferences{}, err
	}
	return Of(row.Preferences), nil
}
